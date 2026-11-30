package main

import (
	"testing"
	"time"
)

var epoch = time.Unix(1000, 0)

func sample() reactionSample { return reactionSample{CPU: 40, GPU: 50, FPS: -1, IdleKnown: true} }
func expect(t *testing.T, r *reactionEngine, seconds int, s reactionSample, want string) {
	t.Helper()
	got, why := r.step(epoch.Add(time.Duration(seconds)*time.Second), s)
	if got != want {
		t.Fatalf("at %d: got %q (%s), want %q", seconds, got, why, want)
	}
}
func TestGamingReactions(t *testing.T) {
	r := newReactions(defaults())
	s := sample()
	expect(t, r, 0, s, "")
	s.Game = "CS 1.6"
	s.FPS = 100
	expect(t, r, 3, s, "success")
	expect(t, r, 6, s, "")
	expect(t, r, 9, s, "running")
	s.Game = ""
	s.FPS = -1
	expect(t, r, 12, s, "")
	expect(t, r, 21, s, "")
	expect(t, r, 27, s, "success")
	expect(t, r, 33, s, "idle")
}
func TestHeatDelayHysteresisCooldown(t *testing.T) {
	r := newReactions(defaults())
	s := sample()
	s.CPU = 90
	expect(t, r, 0, s, "")
	expect(t, r, 9, s, "")
	expect(t, r, 12, s, "warning")
	expect(t, r, 15, s, "")
	expect(t, r, 18, s, "idle")
	s.CPU = 88
	for i := 21; i < 132; i += 3 {
		expect(t, r, i, s, "")
	}
	expect(t, r, 132, s, "warning")
	s.CPU = 85
	expect(t, r, 138, s, "idle")
}
func TestMissingAndShortHeat(t *testing.T) {
	r := newReactions(defaults())
	s := sample()
	s.GPU = 90
	expect(t, r, 0, s, "")
	s.GPU = -1
	expect(t, r, 9, s, "")
	s.GPU = 90
	expect(t, r, 12, s, "")
	expect(t, r, 21, s, "")
	expect(t, r, 24, s, "warning")
}
func TestLowFPS(t *testing.T) {
	r := newReactions(defaults())
	s := sample()
	s.Game = "game"
	s.FPS = 30
	expect(t, r, 0, s, "success")
	expect(t, r, 6, s, "running")
	expect(t, r, 12, s, "")
	expect(t, r, 15, s, "warning")
	expect(t, r, 21, s, "running")
	s.FPS = 55
	expect(t, r, 24, s, "")
}
func TestAIPriority(t *testing.T) {
	r := newReactions(defaults())
	s := sample()
	s.Game = "game"
	s.FPS = 100
	r.external(epoch, "codex", "thinking")
	r.external(epoch, "claude", "coding")
	expect(t, r, 15, s, "")
	r.external(epoch.Add(18*time.Second), "codex", "success")
	expect(t, r, 30, s, "")
	r.external(epoch.Add(33*time.Second), "claude", "success")
	expect(t, r, 42, s, "")
	expect(t, r, 45, s, "running")
}
func TestSleepWake(t *testing.T) {
	r := newReactions(defaults())
	s := sample()
	s.Idle = 5 * time.Minute
	expect(t, r, 0, s, "sleep")
	expect(t, r, 3, s, "")
	s.Idle = 0
	expect(t, r, 6, s, "wake")
	expect(t, r, 12, s, "idle")
}
func TestConfig(t *testing.T) {
	c, e := parseReactionConfig([]byte(`{"enabled":false,"low_fps":60}`))
	if e != nil || c.Enabled || c.LowFPS != 60 || c.CPUWarning != 90 {
		t.Fatal(c, e)
	}
	if _, e := parseReactionConfig([]byte(`{"cpu_warning_c":0}`)); e == nil {
		t.Fatal("bad config accepted")
	}
	r := newReactions(c)
	s := sample()
	s.Game = "game"
	expect(t, r, 0, s, "")
}
func TestStaleSampling(t *testing.T) {
	r := newReactions(defaults())
	s := sample()
	s.CPU = 95
	expect(t, r, 0, s, "")
	expect(t, r, 60, s, "")
	expect(t, r, 72, s, "warning")
}
