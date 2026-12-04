package main

import (
	"strings"
	"testing"
	"time"
)

func TestCodingStatsJobLifecycle(t *testing.T) {
	t0 := time.Date(2026, 12, 3, 10, 0, 0, 0, time.Local)
	s := newCodingStats(t0)
	if r := s.observe("claude", "thinking", true, false, false, t0, t0); r != (statsResult{}) {
		t.Fatalf("working must be silent: %+v", r)
	}
	if got := s.wire(t0.Add(30 * time.Second)); got != "0,0,0,0,1,30,2,0" {
		t.Fatalf("working wire %s", got)
	}
	// Permission prompt (hook), then the agent goes on: one approval, NOVA spoke once.
	w := t0.Add(40 * time.Second)
	if r := s.observe("claude", "waiting", false, false, true, time.Time{}, w); !r.needsYou {
		t.Fatal("first waiting must ask for you")
	}
	if r := s.observe("claude", "waiting", false, false, false, w.Add(time.Second), w.Add(time.Second)); r.needsYou {
		t.Fatal("the same waiting episode must not speak twice")
	}
	if got := s.wire(w.Add(5 * time.Second)); !strings.HasPrefix(got, "0,0,1,0,2,5,2,") {
		t.Fatalf("waiting wire %s", got)
	}
	// A transcript record written before the prompt does not count as approval.
	s.observe("claude", "running", false, false, false, w.Add(-2*time.Second), w.Add(3*time.Second))
	if s.Approved != 0 {
		t.Fatal("stale record counted as approval")
	}
	s.observe("claude", "running", false, false, true, time.Time{}, w.Add(10*time.Second))
	if s.Approved != 1 {
		t.Fatalf("approved %d", s.Approved)
	}
	done := t0.Add(2 * time.Minute)
	if r := s.observe("claude", "success", false, false, false, done, done); !r.done {
		t.Fatal("success must announce")
	}
	if r := s.observe("claude", "success", false, false, false, done.Add(2*time.Second), done.Add(2*time.Second)); r.done {
		t.Fatal("duplicate success")
	}
	if got := s.wire(done.Add(10 * time.Second)); got != "1,1,0,0,3,120,2,2" {
		t.Fatalf("done wire %s", got)
	}
	if got := s.wire(done.Add(2 * time.Minute)); got != "1,1,0,0,0,0,0,2" {
		t.Fatalf("ready wire %s", got)
	}
}

func TestCodingStatsQuestionAnsweredByPromptIsNotApproval(t *testing.T) {
	t0 := time.Date(2026, 12, 3, 10, 0, 0, 0, time.Local)
	s := newCodingStats(t0)
	s.observe("codex", "thinking", true, false, false, t0, t0)
	s.observe("codex", "waiting", false, false, false, t0.Add(time.Minute), t0.Add(time.Minute)) // ends with "?"
	s.observe("codex", "thinking", true, false, false, t0.Add(2*time.Minute), t0.Add(2*time.Minute))
	if s.Approved != 0 {
		t.Fatal("a new prompt is not an approval")
	}
	// A question tool answered: approval.
	s.observe("codex", "waiting", false, true, false, t0.Add(3*time.Minute), t0.Add(3*time.Minute))
	s.observe("codex", "running", false, false, false, t0.Add(4*time.Minute), t0.Add(4*time.Minute))
	if s.Approved != 1 {
		t.Fatalf("approved %d", s.Approved)
	}
}

func TestCodingStatsErrorsAndPriority(t *testing.T) {
	t0 := time.Date(2026, 12, 3, 10, 0, 0, 0, time.Local)
	s := newCodingStats(t0)
	s.observe("codex", "running", false, false, false, t0, t0)
	s.observe("claude", "thinking", true, false, false, t0, t0)
	s.observe("claude", "waiting", false, false, true, time.Time{}, t0.Add(time.Second))
	// Waiting for you wins over another agent working.
	if got := s.wire(t0.Add(2 * time.Second)); !strings.HasPrefix(got, "0,0,1,0,2,1,2,") {
		t.Fatalf("priority wire %s", got)
	}
	if r := s.observe("codex", "error", false, false, false, t0.Add(3*time.Second), t0.Add(3*time.Second)); !r.failed {
		t.Fatal("error must announce")
	}
	if r := s.observe("codex", "warning", false, false, false, t0.Add(4*time.Second), t0.Add(4*time.Second)); r.failed || s.Errors != 1 {
		t.Fatal("one failure per job")
	}
}

func TestCodingStatsDayRolloverAndPersistence(t *testing.T) {
	t0 := time.Date(2026, 12, 3, 23, 59, 0, 0, time.Local)
	s := newCodingStats(t0)
	s.observe("claude", "success", false, false, false, t0, t0)
	b, ok := s.save()
	if !ok {
		t.Fatal("dirty stats must be saved")
	}
	if _, again := s.save(); again {
		t.Fatal("saved twice")
	}
	r := newCodingStats(t0)
	r.load(b, t0)
	if r.Done != 1 {
		t.Fatalf("load: %+v", r)
	}
	next := t0.Add(2 * time.Minute)
	if got := r.wire(next); !strings.HasPrefix(got, "0,0,0,0,") {
		t.Fatalf("new day must start at zero: %s", got)
	}
	r2 := newCodingStats(next)
	r2.load(b, next)
	if r2.Done != 0 {
		t.Fatal("yesterday's stats must not load")
	}
}

func TestCodingStatsStaleWorkEnds(t *testing.T) {
	t0 := time.Date(2026, 12, 3, 10, 0, 0, 0, time.Local)
	s := newCodingStats(t0)
	s.observe("claude", "running", false, false, false, t0, t0)
	if got := s.wire(t0.Add(25 * time.Minute)); !strings.HasPrefix(got, "0,0,0,0,0,") {
		t.Fatalf("silent agent still working: %s", got)
	}
}

func TestCodingVoiceOnlyWhenNeeded(t *testing.T) {
	c := VoiceConfig{SpeakAI: true, Language: "en"}
	if u := codingVoice(c, "claude", "running", statsResult{}); u.key != "" {
		t.Fatalf("working must be silent: %+v", u)
	}
	if u := codingVoice(c, "claude", "waiting", statsResult{needsYou: true}); u.key != "claude:waiting" {
		t.Fatalf("waiting: %+v", u)
	}
	if u := codingVoice(c, "codex", "success", statsResult{done: true}); u.key != "codex:success" {
		t.Fatalf("done: %+v", u)
	}
	if u := codingVoice(c, "codex", "error", statsResult{failed: true}); u.key != "codex:error" {
		t.Fatalf("error: %+v", u)
	}
}
