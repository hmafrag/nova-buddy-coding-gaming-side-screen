package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode"
)

// A provider adapter emits only public assistant messages and coarse lifecycle state.
// Never retain prompts, raw tool arguments, tool results or reasoning text.
type agentEvent struct {
	Source, State, Text string
	At                  time.Time
	Begin               bool // v1.1: a new user prompt started this turn
	Ask                 bool // v1.1: a question / user-input tool is waiting for you
	Note                statsResult
}
type agentRecord struct {
	Type        string          `json:"type"`
	Timestamp   string          `json:"timestamp"`
	Payload     json.RawMessage `json:"payload"`
	Message     json.RawMessage `json:"message"`
	IsSidechain bool            `json:"isSidechain"`
	IsMeta      bool            `json:"isMeta"`
	IsAPIError  bool            `json:"isApiErrorMessage"`
	Error       json.RawMessage `json:"error"`
}
type agentBlock struct {
	Type, Text, Name string
	Input            json.RawMessage `json:"input"`
}
type agentPayload struct {
	Type, Role, Phase, Name string
	Content                 []agentBlock
	Arguments               json.RawMessage `json:"arguments"`
	LastAgentMessage        string          `json:"last_agent_message"`
	RateLimits              json.RawMessage `json:"rate_limits"`
	StopReason              string          `json:"stop_reason"`
	Message                 json.RawMessage `json:"message"`
	Error                   json.RawMessage `json:"error"`
	Text                    string          `json:"text"`
	Status                  string          `json:"status"`
}

// Narration is conservative by design: skip fenced code and likely secret-bearing
// messages rather than reading them aloud. This is not a comprehensive DLP filter.
var sensitiveNarration = regexp.MustCompile(`(?i)(api[ _-]?key|access[ _-]?token|refresh[ _-]?token|authorization|bearer\s+|password|passwd|secret|credential|private[ _-]?key|\bsk-[a-z0-9_-]{10,}|\bgh[pousr]_[a-z0-9]{10,}|\beyJ[a-z0-9_-]{10,}\.|https?://|\b[A-Za-z0-9+/=_-]{36,}\b)`)

var (
	mdFence     = regexp.MustCompile("(?s)(```|~~~).*?(```|~~~|$)")
	mdImage     = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`)
	mdLink      = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)
	mdURL       = regexp.MustCompile(`(?i)\b(?:https?://|www\.)\S+`)
	mdHeader    = regexp.MustCompile(`^#{1,6}\s+`)
	mdList      = regexp.MustCompile(`^(?:[-*+•]|\d{1,3}[.)])\s+`)
	mdRule      = regexp.MustCompile(`^(?:[-*_]\s*){3,}$`)
	mdTableSep  = regexp.MustCompile(`^\|?\s*:?-{2,}`)
	mdUnderOpen = regexp.MustCompile(`(^|[\s(])_+`)
	mdUnderEnd  = regexp.MustCompile(`_+([\s).,!?:;]|$)`)
)

// speakableMarkdown turns an agent's Markdown into plain sentences for speech:
// code blocks, tables, images and URLs are removed (never spoken), link text is
// kept, emphasis markers vanish, and each heading or list item becomes its own
// sentence so the voice pauses naturally instead of reading symbols.
func speakableMarkdown(s string) string {
	s = mdFence.ReplaceAllString(s, "\n")
	s = mdImage.ReplaceAllString(s, "")
	s = mdLink.ReplaceAllString(s, "$1")
	s = mdURL.ReplaceAllString(s, "")
	var lines []string
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || mdRule.MatchString(l) || strings.HasPrefix(l, "|") || mdTableSep.MatchString(l) {
			continue
		}
		l = strings.TrimSpace(strings.TrimLeft(l, "> "))
		l = mdHeader.ReplaceAllString(l, "")
		l = mdList.ReplaceAllString(l, "")
		l = strings.NewReplacer("**", "", "__", "", "~~", "", "*", "", "→", ",", "->", ",", "=>", ",", "←", ",").Replace(l)
		l = mdUnderOpen.ReplaceAllString(l, "$1")
		l = mdUnderEnd.ReplaceAllString(l, "$1")
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		if !strings.ContainsAny(l[len(l)-1:], ".!?:;,") {
			l += "."
		}
		lines = append(lines, l)
	}
	return strings.Join(lines, " ")
}

func agentNarration(s string) string {
	s = speakableMarkdown(s)
	if sensitiveNarration.MatchString(s) {
		return ""
	}
	// Drop inline code instead of speaking identifiers or command strings.
	parts := strings.Split(s, "`")
	for i := range parts {
		if i%2 == 1 {
			parts[i] = ""
		}
	}
	s = strings.Join(parts, " ")
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	// Tidy what removed code leaves behind: "( )", " ." and doubled punctuation.
	s = mdEmptyParen.ReplaceAllString(s, "")
	s = mdSpacePunct.ReplaceAllString(s, "$1")
	s = mdDoublePunct.ReplaceAllString(s, "$1")
	s = strings.TrimLeft(s, ".,;: ")
	return strings.TrimSpace(strings.Join(strings.Fields(s), " "))
}

var (
	mdEmptyParen  = regexp.MustCompile(`\(\s*[,.]?\s*\)`)
	mdSpacePunct  = regexp.MustCompile(`\s+([.,!?;:])`)
	mdDoublePunct = regexp.MustCompile(`([.,!?;:])[.,;:]+`)
)

// Limit the utterance to a short excerpt compatible with the eight-second display clip.
func agentExcerpt(s string) string {
	s = agentNarration(s)
	r := []rune(s)
	if len(r) <= 100 {
		return s
	}
	r = r[:97]
	if i := strings.LastIndex(string(r), " "); i > 45 {
		return strings.TrimSpace(string(r)[:i]) + "..."
	}
	return string(r) + "..."
}

// Retain a bounded, sanitized public narration; split into short firmware clips later.
func agentLongText(s string) string {
	s = agentNarration(s)
	return cutAtSentence(s, agentNarrationLimit)
}

// v0.9.6: long messages end on a complete sentence instead of a cut-off fragment.
const agentNarrationLimit = 900

func cutAtSentence(s string, limit int) string {
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	for i := limit - 1; i >= limit/2; i-- {
		if strings.ContainsRune(".!?", r[i]) && (i+1 == len(r) || r[i+1] == ' ') {
			return string(r[:i+1])
		}
	}
	for i := limit - 1; i >= limit/2; i-- {
		if r[i] == ' ' {
			return strings.TrimRight(string(r[:i]), ",;: ") + "."
		}
	}
	return string(r[:limit])
}

// About 8 seconds of speech; prepareSplit halves a chunk that still runs longer.
const narrationChunkMax = 110

func narrationChunks(s string) []string {
	s = agentLongText(s)
	var out []string
	for len([]rune(s)) > 0 {
		r := []rune(s)
		n := len(r)
		if n > narrationChunkMax {
			n = narrationChunkMax
			// v0.9.6: prefer a sentence end; split at ";:" and only then at a comma,
			// because every chunk is synthesized as its own utterance and a comma
			// split is heard as a long pause mid-sentence.
			boundary := 0
			for _, marks := range []string{".!?", ";:", ","} {
				for i := n - 1; i >= 25; i-- {
					if strings.ContainsRune(marks, r[i]) && r[i+1] == ' ' {
						boundary = i + 1
						break
					}
				}
				if boundary > 0 {
					break
				}
			}
			if boundary > 0 {
				n = boundary
			} else {
				for i := n - 1; i >= 40; i-- {
					if r[i] == ' ' {
						n = i
						break
					}
				}
			}
		}
		out = append(out, strings.TrimSpace(string(r[:n])))
		s = strings.TrimSpace(string(r[n:]))
	}
	return out
}
func visibleAgentText(p agentPayload) string {
	var out []string
	for _, b := range p.Content {
		if b.Type == "output_text" || b.Type == "text" {
			out = append(out, b.Text)
		}
	}
	return strings.Join(out, " ")
}
func agentMessage(source, text, state string, at time.Time) agentEvent {
	clean := agentNarration(text)
	if strings.HasSuffix(clean, "?") {
		state = "waiting"
	}
	return agentEvent{Source: source, State: state, Text: agentLongText(clean), At: at}
}

// Only extract the explicit question field of a known user-input tool, never
// generic tool arguments, options or tool outputs.
func agentQuestion(raw json.RawMessage) string {
	var encoded string
	if json.Unmarshal(raw, &encoded) == nil {
		raw = json.RawMessage(encoded)
	}
	var q struct {
		Questions []struct {
			Question string `json:"question"`
		} `json:"questions"`
	}
	if json.Unmarshal(raw, &q) != nil || len(q.Questions) == 0 {
		return ""
	}
	return agentExcerpt(q.Questions[0].Question)
}

// Only inspect public assistant/error text, never user prompts, tools or reasoning.
func agentFailure(source, text string, at time.Time) agentEvent {
	low := strings.ToLower(strings.ReplaceAll(text, "’", "'"))
	for _, phrase := range []string{"hit your usage limit", "usage limit reached", "usage limit has been reached", "usage_limit_reached", "usage_limit_exceeded", "rate_limit_exceeded", "rate limit exceeded", "rate limit reached", "out of credits", "insufficient_quota", "exceeded your current quota", "you've hit your limit", "you have reached your limit", "usage limit exceeded", "rate_limit_error"} {
		if strings.Contains(low, phrase) {
			name := "Codex"
			if source == "claude" {
				name = "Claude"
			}
			return agentEvent{Source: source, State: "warning", Text: name + " has reached its usage limit.", At: at}
		}
	}
	return agentEvent{}
}

// A stop notification is not proof of success. Keep failure sticky for the turn.
// This also prevents a duplicate final/stop pair from speaking success twice.
type agentTurn struct{ failed, finished, finalSeen, question bool }

func (t *agentTurn) accept(e agentEvent) agentEvent {
	switch e.State {
	case "start":
		*t = agentTurn{}
		e.State = "thinking"
		e.Begin = true
	case "warning", "error":
		if t.failed {
			return agentEvent{}
		}
		t.failed = true
	case "final":
		if t.failed || t.finished {
			return agentEvent{}
		}
		t.finalSeen = e.Text != ""
		e.State = "coding"
		if strings.HasSuffix(e.Text, "?") {
			t.question = true
			e.State = "waiting"
		}
	case "complete":
		if t.failed || t.finished {
			return agentEvent{}
		}
		t.finished = true
		if t.question || strings.HasSuffix(e.Text, "?") {
			if t.question {
				return agentEvent{}
			}
			e.State = "waiting"
		} else if e.Text == "" && !t.finalSeen {
			e.State = "idle"
		} else {
			e.State = "success"
		}
	case "idle":
		if t.failed {
			return agentEvent{}
		}
		t.finished = true
	case "thinking", "running", "coding", "waiting":
		if t.failed || t.finished {
			return agentEvent{}
		}
	}
	return e
}

func decodeAgentRecord(source string, line []byte, now time.Time) (agentEvent, map[string]quotaReading) {
	var r agentRecord
	if json.Unmarshal(line, &r) != nil {
		return agentEvent{}, nil
	}
	at, err := time.Parse(time.RFC3339Nano, r.Timestamp)
	// Only new, timestamped records; no narration from history or clock-skewed records.
	if err != nil || at.Before(now.Add(-90*time.Second)) || at.After(now.Add(15*time.Second)) {
		return agentEvent{}, nil
	}
	ev := func(state string) agentEvent { return agentEvent{Source: source, State: state, At: at} }
	if source == "codex" {
		var p agentPayload
		if json.Unmarshal(r.Payload, &p) != nil {
			return agentEvent{}, nil
		}
		switch r.Type {
		case "event_msg":
			switch p.Type {
			case "task_started", "turn_started":
				return agentEvent{Source: source, State: "start", At: at}, nil
			case "task_complete", "turn_complete":
				if fail := agentFailure(source, p.LastAgentMessage+" "+string(p.Message)+" "+string(p.Error)+" "+p.Text, at); fail.State != "" {
					return fail, nil
				}
				if p.Status == "failed" || p.Status == "error" || p.Status == "cancelled" || p.Status == "interrupted" {
					return ev("error"), nil
				}
				return agentEvent{Source: source, State: "complete", Text: agentLongText(p.LastAgentMessage), At: at}, nil
			case "turn_aborted", "task_aborted", "turn_cancelled", "task_cancelled":
				return ev("idle"), nil
			case "error", "task_failed", "turn_failed":
				if fail := agentFailure(source, string(p.Message)+" "+string(p.Error)+" "+p.Text, at); fail.State != "" {
					return fail, nil
				}
				return ev("error"), nil
			case "token_count":
				return agentEvent{}, sessionQuota(p.RateLimits, at, now)
			}
		case "response_item":
			switch p.Type {
			case "reasoning":
				return ev("thinking"), nil
			case "function_call", "custom_tool_call":
				if strings.EqualFold(p.Name, "request_user_input") {
					e := ev("waiting")
					e.Ask = true
					e.Text = agentQuestion(p.Arguments)
					return e, nil
				}
				return ev("running"), nil
			case "message":
				if p.Role == "assistant" && (p.Phase == "commentary" || p.Phase == "final_answer" || p.Phase == "final") {
					text := visibleAgentText(p)
					if fail := agentFailure(source, text, at); fail.State != "" {
						return fail, nil
					}
					if p.Phase != "commentary" {
						return agentEvent{Source: source, State: "final", Text: agentLongText(text), At: at}, nil
					}
					return agentMessage(source, text, "coding", at), nil
				}
			}
		}
	} else if source == "claude" && !r.IsSidechain && !r.IsMeta {
		if r.Type == "assistant" {
			var p agentPayload
			if json.Unmarshal(r.Message, &p) != nil || p.Role != "assistant" {
				return agentEvent{}, nil
			}
			if r.IsAPIError {
				if f := agentFailure(source, visibleAgentText(p)+" "+string(r.Error), at); f.State != "" {
					return f, nil
				}
				return ev("error"), nil
			}
			for _, b := range p.Content {
				if b.Type == "tool_use" && b.Name == "AskUserQuestion" {
					e := ev("waiting")
					e.Ask = true
					e.Text = agentQuestion(b.Input)
					return e, nil
				}
			}
			state := "coding"
			if p.StopReason == "end_turn" {
				state = "complete"
			}
			if text := visibleAgentText(p); text != "" {
				if fail := agentFailure(source, text, at); fail.State != "" {
					return fail, nil
				}
				return agentMessage(source, text, state, at), nil
			}
			for _, b := range p.Content {
				switch b.Type {
				case "tool_use":
					return ev("running"), nil
				case "thinking":
					return ev("thinking"), nil
				}
			}
		} else if r.Type == "user" {
			// A tool result is not a user prompt. Inspect the content shape, never its text.
			var p struct {
				Role    string
				Content json.RawMessage
			}
			if json.Unmarshal(r.Message, &p) == nil && p.Role == "user" {
				var s string
				if json.Unmarshal(p.Content, &s) == nil {
					return agentEvent{Source: source, State: "start", At: at}, nil
				}
				var b []agentBlock
				if json.Unmarshal(p.Content, &b) == nil {
					for _, x := range b {
						if x.Type == "tool_result" {
							return agentEvent{}, nil
						}
					}
					for _, x := range b {
						if x.Type == "text" {
							return agentEvent{Source: source, State: "start", At: at}, nil
						}
					}
				}
			}
		}
	}
	return agentEvent{}, nil
}

// Known Codex session quota schema, distinct from app-server camelCase RPC.
func sessionQuota(raw json.RawMessage, at, now time.Time) map[string]quotaReading {
	type w struct {
		Used    *float64 `json:"used_percent"`
		Minutes *int     `json:"window_minutes"`
		Reset   *int64   `json:"resets_at"`
	}
	var v struct {
		ID                 string `json:"limit_id"`
		Primary, Secondary *w
	}
	if json.Unmarshal(raw, &v) != nil || (v.ID != "" && v.ID != "codex") {
		return nil
	}
	out := map[string]quotaReading{}
	for _, x := range []*w{v.Primary, v.Secondary} {
		if x == nil || x.Minutes == nil || !usableReset(x.Reset, now) {
			continue
		}
		n, ok := remaining(x.Used)
		if !ok {
			continue
		}
		key := ""
		switch *x.Minutes {
		case 300:
			key = "5h"
		case 10080:
			key = "week"
		}
		if key == "" {
			continue
		}
		expiry := at.Add(15 * time.Minute)
		var reset time.Time
		if x.Reset != nil {
			reset = time.Unix(*x.Reset, 0)
			if reset.Before(expiry) {
				expiry = reset
			}
		}
		if now.Before(expiry) {
			out[key] = quotaReading{Value: n, Expires: expiry, Reset: reset}
		}
	}
	return out
}

// Incremental bounded tailer. Incomplete lines are never consumed; huge lines
// are discarded until newline, keeping memory bounded (including tool outputs).
type agentCursor struct {
	offset  int64
	discard bool
	turn    agentTurn
}

func (c *agentCursor) read(path string, emit func([]byte)) error {
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return e
	}
	if st.Size() < c.offset {
		c.offset = 0
		c.discard = false
	}
	if _, e = f.Seek(c.offset, io.SeekStart); e != nil {
		return e
	}
	b := bufio.NewReaderSize(io.LimitReader(f, 2*1024*1024), 256*1024)
	for {
		p, e := b.ReadSlice('\n')
		if e == bufio.ErrBufferFull {
			c.offset += int64(len(p))
			c.discard = true
			continue
		}
		if e == io.EOF {
			return nil
		}
		if e != nil {
			return e
		}
		c.offset += int64(len(p))
		if !c.discard {
			emit(bytes.TrimSpace(p))
		}
		c.discard = false
	}
}
