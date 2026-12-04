package main

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func claudeUsage(ts time.Time, id string, in, cw, cr, out int) string {
	return fmt.Sprintf(`{"type":"assistant","timestamp":%q,"requestId":"req_%s","message":{"id":%q,"role":"assistant","content":[{"type":"text","text":"x"}],"usage":{"input_tokens":%d,"cache_creation_input_tokens":%d,"cache_read_input_tokens":%d,"output_tokens":%d}}}`+"\n",
		ts.UTC().Format(time.RFC3339Nano), id, id, in, cw, cr, out)
}

func claudePrompt(ts time.Time) string {
	return fmt.Sprintf(`{"type":"user","timestamp":%q,"message":{"role":"user","content":"secret prompt"}}`+"\n", ts.UTC().Format(time.RFC3339Nano))
}

func claudeToolResult(ts time.Time) string {
	return fmt.Sprintf(`{"type":"user","timestamp":%q,"message":{"role":"user","content":[{"type":"tool_result","content":"x"}]}}`+"\n", ts.UTC().Format(time.RFC3339Nano))
}

func TestTokensClaudeSessionPromptAndDedupe(t *testing.T) {
	now := time.Date(2026, 12, 3, 15, 30, 0, 0, time.Local)
	l := newTokenLedger(now)
	main := `C:\Users\x\.claude\projects\p\abc.jsonl`
	sub := `C:\Users\x\.claude\projects\p\abc\subagents\agent-1.jsonl`
	data := claudePrompt(now.Add(-10*time.Minute)) +
		claudeUsage(now.Add(-9*time.Minute), "m1", 10, 1000, 0, 90) + // 1100
		claudeUsage(now.Add(-9*time.Minute), "m1", 10, 1000, 0, 90) + // same message, second content block
		claudeToolResult(now.Add(-8*time.Minute)) + // not a prompt
		claudeUsage(now.Add(-7*time.Minute), "m2", 5, 0, 1100, 95) // 1200
	// Split mid-line: the partial line must wait for the rest.
	cut := len(data) - 40
	l.feed("claude", main, []byte(data[:cut]), now)
	l.feed("claude", main, []byte(data[cut:]), now)
	s := l.snapshot(now)
	if s.Session != 2300 || s.Prompt != 2300 || s.Today != 2300 || s.Agent != 2 {
		t.Fatalf("first prompt: %+v", s)
	}
	// New prompt; a sub-agent's tokens count toward the parent session and prompt.
	l.feed("claude", main, []byte(claudePrompt(now.Add(-5*time.Minute))+claudeUsage(now.Add(-4*time.Minute), "m3", 0, 0, 0, 500)), now)
	l.feed("claude", sub, []byte(claudeUsage(now.Add(-3*time.Minute), "s1", 0, 0, 0, 250)), now)
	s = l.snapshot(now)
	if s.Prompt != 750 || s.Session != 3050 || s.Today != 3050 {
		t.Fatalf("second prompt: %+v", s)
	}
	if s.Hourly[15] != 3050 || s.Hour != 15 {
		t.Fatalf("hourly: %+v", s.Hourly)
	}
	// A resumed copy of the same messages in a new file is not counted again.
	l.feed("claude", `C:\Users\x\.claude\projects\p\def.jsonl`, []byte(claudeUsage(now.Add(-9*time.Minute), "m1", 10, 1000, 0, 90)), now)
	if got := l.snapshot(now).Today; got != 3050 {
		t.Fatalf("resumed copy counted: %d", got)
	}
}

func TestTokensCodexDeltasAndPrompt(t *testing.T) {
	now := time.Date(2026, 12, 3, 9, 1, 0, 0, time.Local)
	l := newTokenLedger(now)
	ts := func(m int) string { return now.Add(time.Duration(m) * time.Minute).UTC().Format(time.RFC3339Nano) }
	tc := func(m int, total, last int) string {
		return fmt.Sprintf(`{"timestamp":%q,"type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"total_tokens":%d},"last_token_usage":{"total_tokens":%d}}}}`+"\n", ts(m), total, last)
	}
	start := func(m int) string {
		return fmt.Sprintf(`{"timestamp":%q,"type":"event_msg","payload":{"type":"task_started"}}`+"\n", ts(m))
	}
	path := `C:\Users\x\.codex\sessions\2026\12\03\rollout-a.jsonl`
	l.feed("codex", path, []byte(start(-4)+tc(-3, 8000, 8000)+tc(-3, 8000, 8000)+tc(-2, 9500, 1500)+start(-1)+tc(0, 12000, 2500)), now)
	s := l.snapshot(now)
	if s.Session != 12000 || s.Prompt != 2500 || s.Agent != 1 || s.Today != 12000 {
		t.Fatalf("codex: %+v", s)
	}
	if s.Hourly[9] != 2500 || s.Hourly[8] != 9500 {
		t.Fatalf("codex hourly: %v", s.Hourly)
	}
	if w := tokenWire(s); !strings.HasPrefix(w, "1,9,3,12,12,12,0,0,0,0,0,0,0,0,10,3,0") || strings.Count(w, ",") != 29 {
		t.Fatalf("wire %s", w)
	}
}

func TestTokensHistoryAndRollover(t *testing.T) {
	day1 := time.Date(2026, 12, 3, 23, 50, 0, 0, time.Local)
	l := newTokenLedger(day1)
	path := `C:\Users\x\.claude\projects\p\abc.jsonl`
	// First read at start: yesterday's records are history, not counted again.
	old := claudeUsage(day1.AddDate(0, 0, -1), "old", 0, 0, 0, 999)
	l.feed("claude", path, []byte(old+claudeUsage(day1.Add(-time.Minute), "a", 0, 0, 0, 1000)), day1)
	if s := l.snapshot(day1); s.Today != 1000 || s.Session != 1999 {
		t.Fatalf("start scan: %+v", s)
	}
	// After midnight: a late record from 23:59 goes to yesterday, new ones to today.
	day2 := day1.Add(20 * time.Minute)
	l.feed("claude", path, []byte(claudeUsage(day1.Add(9*time.Minute), "late", 0, 0, 0, 500)+claudeUsage(day2, "b", 0, 0, 0, 300)), day2)
	s := l.snapshot(day2)
	if s.Today != 300 || s.Week != 1800 {
		t.Fatalf("rollover: %+v", s)
	}
	b, ok := l.saveHistory()
	if !ok {
		t.Fatal("history not dirty after rollover")
	}
	r := newTokenLedger(day2)
	r.loadHistory(b, day2)
	if r.days["2026-12-03"] != 1500 || r.days["2026-12-04"] != 0 {
		t.Fatalf("history load: %v (%s)", r.days, b)
	}
}

func TestTokenHelpers(t *testing.T) {
	if k, m := tokenSessionKey("claude", `C:\a\.claude\projects\p\abc\subagents\agent-1.jsonl`); k != "claude:abc" || m {
		t.Fatalf("sub key %s %v", k, m)
	}
	if k, m := tokenSessionKey("claude", `C:\a\.claude\projects\p\abc.jsonl`); k != "claude:abc" || !m {
		t.Fatalf("main key %s %v", k, m)
	}
	for v, want := range map[int64]string{0: "0", 999: "999", 12400: "12.4k", 3100000: "3.1M", 1250000000: "1.25B"} {
		if got := humanTokens(v); got != want {
			t.Fatalf("humanTokens(%d)=%s", v, got)
		}
	}
	if kTok(499) != 0 || kTok(500) != 1 || kTok(1e15) != 999999999 {
		t.Fatal("kTok")
	}
}
