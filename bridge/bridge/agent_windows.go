//go:build windows

package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Local, volatile queue. No raw transcripts or spoken content are written to disk.
var agentMu sync.Mutex
var agentQueue []agentEvent
var agentLast = map[string]agentEvent{}
var agentInfo = "Agent listener starting"
var agentCounts = map[string]int{}
var sessionCodexState quotaState

var currentMode = "Idle"

func agentMode(mode string) {
	agentMu.Lock()
	defer agentMu.Unlock()
	switch mode {
	case "gaming":
		currentMode = "Gaming"
	case "coding":
		currentMode = "Coding"
	default:
		currentMode = "Idle"
	}
}
func agentCodingActive() bool {
	agentMu.Lock()
	defer agentMu.Unlock()
	return currentMode == "Coding"
}
func agentStatus() string {
	agentMu.Lock()
	defer agentMu.Unlock()
	return fmt.Sprintf("Mode: %s | Agent Awareness (fix preview) | %s\nCodex events: %d | Claude events: %d | queued: %d", currentMode, agentInfo, agentCounts["codex"], agentCounts["claude"], len(agentQueue))
}
func agentPriority(e agentEvent) int {
	if e.State == "waiting" || e.State == "error" || e.State == "warning" {
		return 3
	}
	if e.State == "success" {
		return 2
	}
	if e.Text != "" {
		return 1
	}
	return 0
}
func pushAgent(e agentEvent) {
	if e.State == "" {
		return
	}
	agentMu.Lock()
	defer agentMu.Unlock()
	last := agentLast[e.Source]
	if e.Text != "" && e.Text == last.Text && e.At.Sub(last.At) < 30*time.Second && e.At.Sub(last.At) > -30*time.Second {
		if e.State == last.State {
			return
		}
		e.Text = ""
	}
	if e.Text == "" && e.State == last.State && e.At.Sub(last.At) < 8*time.Second && e.At.Sub(last.At) > -8*time.Second {
		return
	}
	agentLast[e.Source] = e
	agentCounts[e.Source]++
	agentInfo = e.Source + " / " + e.State + " / " + e.At.Local().Format("15:04:05")
	// Replace pending cosmetic states from the same provider; keep actual messages.
	q := agentQueue[:0]
	for _, x := range agentQueue {
		if x.Source == e.Source && (agentPriority(x) == 0 || e.State == "warning" || e.State == "error") {
			continue
		}
		q = append(q, x)
	}
	agentQueue = q
	if len(agentQueue) >= 24 {
		idx := -1
		for i, x := range agentQueue {
			if agentPriority(x) <= agentPriority(e) && (idx < 0 || agentPriority(x) < agentPriority(agentQueue[idx])) {
				idx = i
			}
		}
		if idx < 0 {
			return
		}
		agentQueue = append(agentQueue[:idx], agentQueue[idx+1:]...)
	}
	agentQueue = append(agentQueue, e)
}
func nextAgent(now time.Time, outsideCoding bool) (agentEvent, bool) {
	agentMu.Lock()
	defer agentMu.Unlock()
	if outsideCoding {
		agentQueue = nil
		return agentEvent{}, false
	}
	q := agentQueue[:0]
	for _, x := range agentQueue {
		if now.Sub(x.At) < 45*time.Second {
			q = append(q, x)
		}
	}
	agentQueue = q
	if len(q) == 0 {
		return agentEvent{}, false
	}
	// Preserve chronological ordering, but let a pending approval interrupt commentary.
	i := 0
	for j, x := range q {
		if agentPriority(x) == 3 {
			i = j
			break
		}
	}
	e := q[i]
	agentQueue = append(q[:i], q[i+1:]...)
	return e, true
}
func agentWorker() {
	defer wg.Done()
	home, e := os.UserHomeDir()
	if e != nil {
		return
	}
	codexHome := os.Getenv("CODEX_HOME")
	if codexHome == "" {
		codexHome = filepath.Join(home, ".codex")
	}
	claudeHome := os.Getenv("CLAUDE_CONFIG_DIR")
	if claudeHome == "" {
		claudeHome = filepath.Join(home, ".claude")
	}
	roots := []struct{ source, path string }{{"codex", filepath.Join(codexHome, "sessions")}, {"claude", filepath.Join(claudeHome, "projects")}}
	cursors := map[string]*agentCursor{}
	known := map[string]bool{}
	started := time.Now()
	first := true
	for {
		now := time.Now()
		for _, r := range roots {
			filepath.WalkDir(r.path, func(path string, d fs.DirEntry, err error) error {
				select {
				case <-stop:
					return fs.SkipAll
				default:
				}
				if err != nil || d.IsDir() || d.Type()&os.ModeSymlink != 0 || !strings.EqualFold(filepath.Ext(path), ".jsonl") {
					return nil
				}
				if r.source == "codex" && !strings.HasPrefix(d.Name(), "rollout-") {
					return nil
				}
				if r.source == "claude" && strings.Contains(strings.ToLower(path), string(os.PathSeparator)+"subagents"+string(os.PathSeparator)) {
					return nil
				}
				info, err := d.Info()
				if err != nil {
					return nil
				}
				if first {
					known[path] = true
					if now.Sub(info.ModTime()) < 10*time.Minute {
						cursors[path] = &agentCursor{offset: info.Size()}
					}
					return nil
				}
				if now.Sub(info.ModTime()) > 10*time.Minute {
					delete(cursors, path)
					return nil
				}
				c := cursors[path]
				if c == nil {
					c = &agentCursor{}
					if known[path] { // an old file resumed; don't replay old records; timestamp checks further restrict
						c.offset = 0
					}
					cursors[path] = c
					known[path] = true
				}
				_ = c.read(path, func(line []byte) {
					ev, q := decodeAgentRecord(r.source, line, time.Now())
					if len(q) > 0 {
						sessionCodexState.update(q, time.Now(), "Live session")
					}
					if !ev.At.Before(started) {
						e := c.turn.accept(ev)
						if e.State != "" {
							// v1.1: statistics see every event, in every mode.
							e.Note = codingTracker.observe(e.Source, e.State, e.Begin, e.Ask, false, e.At, time.Now())
							announceOutsideCoding(e)
						}
						pushAgent(e)
					}
				})
				return nil
			})
		}
		if first {
			agentMu.Lock()
			agentInfo = "Monitoring local Codex and Claude transcripts; waiting for new events"
			agentMu.Unlock()
			first = false
		}
		if !wait(time.Second) {
			return
		}
	}
}

func urgentAgentPending() bool {
	agentMu.Lock()
	defer agentMu.Unlock()
	for _, e := range agentQueue {
		if agentPriority(e) == 3 {
			return true
		}
	}
	return false
}
func submitAgentSpeech(e agentEvent) error {
	if e.Text == "" {
		return nil
	}
	voiceMu.Lock()
	defer voiceMu.Unlock()
	if !voiceCfg.Enabled || !voiceCfg.SpeakAI || voiceMuted || voiceCfg.Volume == 0 || !dynamicReady {
		return fmt.Errorf("disabled, muted or dynamic voice unavailable")
	}
	// Reserve a separate bounded queue for urgent warnings/questions.
	q := voiceJobs
	if agentPriority(e) == 3 {
		q = urgentAgentJobs
	} else if len(q) >= 2 {
		return fmt.Errorf("agent voice backlog")
	}
	// NOVA's own fixed sentences follow the language setting; agent-written text keeps its own language.
	text, lang := novaText(voiceCfg.Language, e.Text), ""
	if text != e.Text {
		lang = "da"
	}
	p := utterance{"agent:" + e.Source, text, false}
	select {
	case q <- voiceJob{p: p, dynamicText: text, lang: lang, epoch: voiceEpoch, queuedAt: time.Now()}:
		return nil
	default:
		return fmt.Errorf("agent voice queue full")
	}
}
func preferredCodex(now time.Time) (int, int, string, time.Time) {
	a, b, info, last := codexState.read(now)
	x, y, _, t := sessionCodexState.read(now)
	if (x >= 0 || y >= 0) && !t.Before(last) {
		if x >= 0 {
			a = x
		}
		if y >= 0 {
			b = y
		}
		return a, b, "Live session / RPC fallback", t
	}
	return a, b, info, last
}
func agentResetText(key string, now time.Time) string {
	var reset, stamp time.Time
	for _, s := range []*quotaState{&codexState, &sessionCodexState} {
		s.mu.Lock()
		v, ok := s.values[key]
		if ok && now.Before(v.Expires) && !s.last.Before(stamp) && !v.Reset.IsZero() {
			reset = v.Reset
			stamp = s.last
		}
		s.mu.Unlock()
	}
	if reset.IsZero() {
		return "--"
	}
	return reset.Local().Format("2006-01-02 15:04:05")
}
