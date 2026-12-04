package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// v1.2 token meter: how many tokens Claude and Codex used per prompt, per
// session, today (by hour) and over the last 7 days. Read from the usage
// numbers in the local transcripts; prompts and agent text are never parsed.
//
// "Tokens" = everything the API billed for a call: input + cache writes +
// cache reads + output (Claude), or total_tokens (Codex, cached input
// included). The same definition as common usage tools.
type tokenLedger struct {
	mu       sync.Mutex
	day      string
	hourly   [24]int64
	days     map[string]int64 // finished days (history), "2006-01-02" -> tokens
	files    map[string]*tokFile
	sessions map[string]*tokSession
	seen     map[string]tokSeen // Claude message id -> tokens counted (a message is logged once per content block)
	active   string             // session with the most recent usage
	dirty    bool
}

type tokFile struct {
	off        int64
	partial    []byte
	read       bool // first read done (history before today is not counted again)
	codexTotal int64
}

type tokSession struct {
	src           string
	total, prompt int64
	last          time.Time
}

type tokSeen struct {
	tokens int64
	day    string
}

func newTokenLedger(now time.Time) *tokenLedger {
	return &tokenLedger{day: now.Format("2006-01-02"), days: map[string]int64{}, files: map[string]*tokFile{},
		sessions: map[string]*tokSession{}, seen: map[string]tokSeen{}}
}

func (l *tokenLedger) rollover(now time.Time) {
	d := now.Format("2006-01-02")
	if d == l.day {
		return
	}
	var sum int64
	for _, v := range l.hourly {
		sum += v
	}
	if sum > 0 {
		l.days[l.day] += sum
	}
	l.day, l.hourly, l.dirty = d, [24]int64{}, true
	cut := now.AddDate(0, 0, -40).Format("2006-01-02")
	for k := range l.days {
		if k < cut {
			delete(l.days, k)
		}
	}
	y := now.AddDate(0, 0, -1).Format("2006-01-02")
	for k, v := range l.seen {
		if v.day != d && v.day != y {
			delete(l.seen, k)
		}
	}
}

// tokenSessionKey: Claude main transcripts are <session>.jsonl, sub-agents live in
// <session>/subagents/agent-*.jsonl and count toward their parent session.
func tokenSessionKey(src, path string) (key string, main bool) {
	p := strings.ReplaceAll(path, "\\", "/")
	if src == "claude" {
		if i := strings.Index(strings.ToLower(p), "/subagents/"); i > 0 {
			parent := p[:i]
			return "claude:" + parent[strings.LastIndex(parent, "/")+1:], false
		}
		name := p[strings.LastIndex(p, "/")+1:]
		return "claude:" + strings.TrimSuffix(name, ".jsonl"), true
	}
	return "codex:" + p, true
}

// feed hands the ledger the bytes appended to one transcript since the last call.
func (l *tokenLedger) feed(src, path string, data []byte, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.rollover(now)
	f := l.files[path]
	if f == nil {
		f = &tokFile{}
		l.files[path] = f
	}
	first := !f.read
	buf := append(f.partial, data...)
	for {
		i := bytes.IndexByte(buf, '\n')
		if i < 0 {
			break
		}
		l.line(src, path, f, buf[:i], first, now)
		buf = buf[i+1:]
	}
	if len(buf) > 1<<20 { // a broken file without newlines: drop, never grow forever
		buf = nil
	}
	f.partial = append([]byte(nil), buf...)
	f.off += int64(len(data))
	f.read = true
}

func (l *tokenLedger) line(src, path string, f *tokFile, b []byte, first bool, now time.Time) {
	key, main := tokenSessionKey(src, path)
	var delta int64
	var at time.Time
	prompt := false
	if src == "claude" {
		if !bytes.Contains(b, []byte(`"usage"`)) && !(main && bytes.Contains(b, []byte(`"type":"user"`))) {
			return
		}
		var r struct {
			Type      string `json:"type"`
			Timestamp string `json:"timestamp"`
			IsMeta    bool   `json:"isMeta"`
			Sidechain bool   `json:"isSidechain"`
			RequestID string `json:"requestId"`
			Message   struct {
				ID      string          `json:"id"`
				Role    string          `json:"role"`
				Content json.RawMessage `json:"content"`
				Usage   *struct {
					In     int64 `json:"input_tokens"`
					CacheW int64 `json:"cache_creation_input_tokens"`
					CacheR int64 `json:"cache_read_input_tokens"`
					Out    int64 `json:"output_tokens"`
				} `json:"usage"`
			} `json:"message"`
		}
		if json.Unmarshal(b, &r) != nil {
			return
		}
		at, _ = time.Parse(time.RFC3339Nano, r.Timestamp)
		if r.Type == "assistant" && r.Message.Usage != nil {
			u := r.Message.Usage
			total := u.In + u.CacheW + u.CacheR + u.Out
			id := r.Message.ID + "/" + r.RequestID
			if r.Message.ID == "" {
				id = ""
			}
			if id != "" {
				old := l.seen[id]
				if total <= old.tokens {
					return
				}
				delta = total - old.tokens
				l.seen[id] = tokSeen{total, at.Local().Format("2006-01-02")}
			} else {
				delta = total
			}
		} else if r.Type == "user" && main && !r.IsMeta && !r.Sidechain && r.Message.Role == "user" {
			prompt = isPromptContent(r.Message.Content)
		}
	} else {
		if !bytes.Contains(b, []byte(`"token_count"`)) && !bytes.Contains(b, []byte(`_started"`)) {
			return
		}
		var r struct {
			Timestamp string `json:"timestamp"`
			Type      string `json:"type"`
			Payload   struct {
				Type string `json:"type"`
				Info *struct {
					Total struct {
						Total int64 `json:"total_tokens"`
					} `json:"total_token_usage"`
					Last struct {
						Total int64 `json:"total_tokens"`
					} `json:"last_token_usage"`
				} `json:"info"`
			} `json:"payload"`
		}
		if json.Unmarshal(b, &r) != nil || r.Type != "event_msg" {
			return
		}
		at, _ = time.Parse(time.RFC3339Nano, r.Timestamp)
		switch r.Payload.Type {
		case "task_started", "turn_started":
			prompt = true
		case "token_count":
			if r.Payload.Info == nil {
				return
			}
			t := r.Payload.Info.Total.Total
			if t >= f.codexTotal {
				delta = t - f.codexTotal
			} else {
				delta = r.Payload.Info.Last.Total // counter restarted (new conversation in the same file)
			}
			f.codexTotal = t
		}
	}
	if at.IsZero() {
		return
	}
	s := l.sessions[key]
	if s == nil {
		s = &tokSession{src: src}
		l.sessions[key] = s
	}
	if prompt {
		s.prompt = 0
		return
	}
	if delta <= 0 {
		return
	}
	s.total += delta
	s.prompt += delta
	if !at.Before(s.last) {
		s.last = at
	}
	if a := l.sessions[l.active]; a == nil || !s.last.Before(a.last) {
		l.active = key
	}
	loc := at.Local()
	d := loc.Format("2006-01-02")
	switch {
	case d == l.day:
		l.hourly[loc.Hour()] += delta
	case first:
		// History already in the ledger (or older than the ledger): not counted twice.
	case d < l.day:
		l.days[d] += delta // a late record from just before midnight
		l.dirty = true
	}
}

// isPromptContent: a user prompt is text, not a tool result. Only the shape is read.
func isPromptContent(raw json.RawMessage) bool {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return true
	}
	var blocks []struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(raw, &blocks) != nil {
		return false
	}
	text := false
	for _, b := range blocks {
		if b.Type == "tool_result" {
			return false
		}
		text = text || b.Type == "text"
	}
	return text
}

// offset returns how far a transcript was read (0 for a new one).
func (l *tokenLedger) offset(path string) int64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	if f := l.files[path]; f != nil {
		return f.off
	}
	return 0
}

// forget drops a file that shrank or vanished (its tokens stay counted).
func (l *tokenLedger) forget(path string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if f := l.files[path]; f != nil {
		l.files[path] = &tokFile{read: true}
	}
}

type tokenSnapshot struct {
	Agent                  int // 0 none, 1 Codex, 2 Claude
	Hour                   int
	Prompt, Session, Today int64
	Week                   int64 // today + the 6 days before
	Hourly                 [24]int64
}

func (l *tokenLedger) snapshot(now time.Time) tokenSnapshot {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.rollover(now)
	var s tokenSnapshot
	s.Hour = now.Hour()
	s.Hourly = l.hourly
	for _, v := range l.hourly {
		s.Today += v
	}
	s.Week = s.Today
	for i := 1; i < 7; i++ {
		s.Week += l.days[now.AddDate(0, 0, -i).Format("2006-01-02")]
	}
	if a := l.sessions[l.active]; a != nil {
		s.Prompt, s.Session = a.prompt, a.total
		s.Agent = map[string]int{"codex": 1, "claude": 2}[a.src]
	}
	return s
}

// kTok rounds tokens to thousands for the wire.
func kTok(v int64) int64 {
	if v <= 0 {
		return 0
	}
	k := (v + 500) / 1000
	if k > 999999999 {
		k = 999999999
	}
	return k
}

// tokenWire is "home visual tokens G,H,P,S,D,W,h0..h23", all counts in thousands.
func tokenWire(s tokenSnapshot) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d,%d,%d,%d,%d,%d", s.Agent, s.Hour, kTok(s.Prompt), kTok(s.Session), kTok(s.Today), kTok(s.Week))
	for _, v := range s.Hourly {
		fmt.Fprintf(&b, ",%d", kTok(v))
	}
	return b.String()
}

// humanTokens: 840, 12.4k, 3.1M, 1.2B (for logs and the tray).
func humanTokens(v int64) string {
	switch {
	case v < 1000:
		return fmt.Sprint(v)
	case v < 1000000:
		return fmt.Sprintf("%.1fk", float64(v)/1e3)
	case v < 1000000000:
		return fmt.Sprintf("%.1fM", float64(v)/1e6)
	}
	return fmt.Sprintf("%.2fB", float64(v)/1e9)
}

// History file: one total per day (today included, but today is rebuilt from
// the transcripts at start, so its saved value is ignored on load).
func (l *tokenLedger) saveHistory() ([]byte, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.dirty {
		return nil, false
	}
	l.dirty = false
	out := map[string]int64{}
	for k, v := range l.days {
		out[k] = v
	}
	var sum int64
	for _, v := range l.hourly {
		sum += v
	}
	out[l.day] = sum
	b, _ := json.Marshal(struct {
		Days map[string]int64 `json:"days"`
	}{out})
	return b, true
}

func (l *tokenLedger) loadHistory(b []byte, now time.Time) {
	var v struct {
		Days map[string]int64 `json:"days"`
	}
	if len(b) > 1<<16 || json.Unmarshal(b, &v) != nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	today := now.Format("2006-01-02")
	keys := make([]string, 0, len(v.Days))
	for k := range v.Days {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if _, e := time.Parse("2006-01-02", k); e == nil && k < today && v.Days[k] >= 0 {
			l.days[k] = v.Days[k]
		}
	}
}

// markDirty asks for the history to be written (today's total changed).
func (l *tokenLedger) markDirty() {
	l.mu.Lock()
	l.dirty = true
	l.mu.Unlock()
}
