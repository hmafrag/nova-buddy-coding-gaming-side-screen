package main

import (
	"strings"
	"testing"
	"time"
)

var autoNow = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func autoObserve(a *autonomousEngine, t time.Time, s autonomousSample) { a.observe(t, s) }
func autoKey(a *autonomousEngine, t time.Time, s autonomousSample) string {
	a.observe(t, s)
	return a.candidate(t, s, personalityDefaults(), voiceDefaults())
}
func autoAdvance(a *autonomousEngine, from, to time.Time, s autonomousSample) {
	for n := from; n.Before(to); n = n.Add(5 * time.Second) {
		a.observe(n, s)
	}
	a.observe(to, s)
}
func TestAutonomousGamingStartAndCooldown(t *testing.T) {
	a := newAutonomous()
	s := autonomousSample{mode: "gaming", game: "hl.exe", fps: 150, idleKnown: true}
	a.observe(autoNow, s)
	if k := autoKey(a, autoNow.Add(20*time.Second), s); k != "" {
		t.Fatal(k)
	}
	n := autoNow.Add(30 * time.Second)
	if k := autoKey(a, n, s); k != "gaming_start" {
		t.Fatal(k)
	}
	a.commit(n, "gaming_start")
	autoAdvance(a, n, n.Add(85*time.Second), s)
	if k := a.candidate(n.Add(85*time.Second), s, personalityDefaults(), voiceDefaults()); k != "" {
		t.Fatal(k)
	}
	if k := autoKey(a, n.Add(90*time.Second), s); k != "fps_high" {
		t.Fatal(k)
	}
	a.commit(n.Add(90*time.Second), "fps_high")
	autoAdvance(a, n.Add(90*time.Second), autoNow.Add(46*time.Minute), s)
	if k := a.candidate(autoNow.Add(46*time.Minute), s, personalityDefaults(), voiceDefaults()); k != "gaming_long" {
		t.Fatal(k)
	}
}
func TestAutonomousFPSNeedsContinuousFreshSamples(t *testing.T) {
	a := newAutonomous()
	s := autonomousSample{mode: "gaming", game: "game", fps: 130, idleKnown: true}
	a.observe(autoNow, s)
	a.started = true
	for i := 1; i <= 5; i++ {
		if i == 3 {
			s.fps = -1
		} else {
			s.fps = 130
		}
		a.observe(autoNow.Add(time.Duration(i*5)*time.Second), s)
	}
	if k := a.candidate(autoNow.Add(25*time.Second), s, personalityDefaults(), voiceDefaults()); k != "" {
		t.Fatal(k)
	}
	a.observe(autoNow.Add(90*time.Second), s)
	if a.highSince != autoNow.Add(90*time.Second) {
		t.Fatal("stale FPS")
	}
}
func TestAutonomousIdleReturnSleep(t *testing.T) {
	a := newAutonomous()
	s := autonomousSample{mode: "desktop", idleKnown: true}
	a.observe(autoNow, s)
	n := autoNow.Add(2 * time.Minute)
	autoAdvance(a, autoNow, n, s)
	s.idle = 2 * time.Minute
	if k := autoKey(a, n, s); k != "quiet" {
		t.Fatal(k)
	}
	a.commit(n, "quiet")
	s.idle = 5 * time.Minute
	s.sleep = true
	autoAdvance(a, n, n.Add(3*time.Minute), s)
	if k := a.candidate(n.Add(3*time.Minute), s, personalityDefaults(), voiceDefaults()); k != "" {
		t.Fatal(k)
	}
	s.idle = 0
	s.sleep = false
	if k := autoKey(a, n.Add(3*time.Minute+5*time.Second), s); k != "return" {
		t.Fatal(k)
	}
	a.event(n, "local", "sleep")
	if k := a.candidate(n.Add(4*time.Minute), s, personalityDefaults(), voiceDefaults()); k != "" {
		t.Fatal(k)
	}
	a.event(n, "local", "wake")
	if a.asleep {
		t.Fatal("wake did not clear")
	}
}
func TestAutonomousCodingAndCompletion(t *testing.T) {
	a := newAutonomous()
	s := autonomousSample{mode: "coding", idleKnown: true}
	a.observe(autoNow, s)
	n := autoNow.Add(30 * time.Second)
	autoAdvance(a, autoNow, n, s)
	if k := a.candidate(n, s, personalityDefaults(), voiceDefaults()); k != "coding_start" {
		t.Fatal(k)
	}
	a.commit(n, "coding_start")
	n = autoNow.Add(5 * time.Minute)
	autoAdvance(a, autoNow.Add(30*time.Second), n, s)
	if k := a.candidate(n, s, personalityDefaults(), voiceDefaults()); k != "coding_long" {
		t.Fatal(k)
	}
	a.event(n, "codex", "success")
	s.mode = "desktop"
	autoAdvance(a, n, n.Add(34*time.Second), s)
	if k := a.candidate(n.Add(34*time.Second), s, personalityDefaults(), voiceDefaults()); k != "" {
		t.Fatal(k)
	}
	if k := autoKey(a, n.Add(35*time.Second), s); k != "coding_done" {
		t.Fatal(k)
	}
	a.event(n.Add(36*time.Second), "codex", "coding")
	if !a.completion.IsZero() {
		t.Fatal("stale completion")
	}
}
func TestAutonomousSettingsAndWarningGate(t *testing.T) {
	a := newAutonomous()
	s := autonomousSample{mode: "desktop", idleKnown: true}
	n := autoNow.Add(5 * time.Minute)
	autoAdvance(a, autoNow, n, s)
	c, v := personalityDefaults(), voiceDefaults()
	if k := a.candidate(n, s, c, v); k != "desktop" {
		t.Fatal(k)
	}
	c.Initiative = 0
	if k := a.candidate(n, s, c, v); k != "" {
		t.Fatal(k)
	}
	c = personalityDefaults()
	c.Talk = 0
	if k := a.candidate(n, s, c, v); k != "" {
		t.Fatal(k)
	}
	c = personalityDefaults()
	s.warning = true
	if k := a.candidate(n, s, c, v); k != "" {
		t.Fatal(k)
	}
	s.warning = false
	s.idleKnown = false
	if k := a.candidate(n, s, c, v); k != "" {
		t.Fatal(k)
	}
	s.idleKnown = true
	v.Enabled = false
	if k := a.candidate(n, s, c, v); k != "" {
		t.Fatal(k)
	}
	v = voiceDefaults()
	v.Volume = 0
	if k := a.candidate(n, s, c, v); k != "" {
		t.Fatal(k)
	}
	if spontaneousInterval(c) != 90*time.Second {
		t.Fatal("max interval")
	}
	c.Initiative = 50
	if spontaneousInterval(c) <= 90*time.Second {
		t.Fatal("slider")
	}
}
func TestAutonomousVoiceCategorySettings(t *testing.T) {
	a := newAutonomous()
	s := autonomousSample{mode: "gaming", game: "game", fps: 160, idleKnown: true}
	n := autoNow.Add(30 * time.Second)
	autoAdvance(a, autoNow, n, s)
	v := voiceDefaults()
	v.SpeakGaming = false
	if k := a.candidate(n, s, personalityDefaults(), v); k != "" {
		t.Fatal(k)
	}
	s.mode = "coding"
	s.game = ""
	autoAdvance(a, n, n.Add(30*time.Second), s)
	v.SpeakAI = false
	if k := a.candidate(n.Add(30*time.Second), s, personalityDefaults(), v); k != "" {
		t.Fatal(k)
	}
}
func TestAutonomousGatePriority(t *testing.T) {
	g := autonomousGate{enabled: true, ready: true, volume: 65}
	if !g.allows(autoNow) {
		t.Fatal("expected admission")
	}
	for name, change := range map[string]func(*autonomousGate){"muted": func(g *autonomousGate) { g.muted = true }, "disabled": func(g *autonomousGate) { g.enabled = false }, "zero volume": func(g *autonomousGate) { g.volume = 0 }, "not ready": func(g *autonomousGate) { g.ready = false }, "conversation": func(g *autonomousGate) { g.blocked = true }, "normal queued": func(g *autonomousGate) { g.pending = 1 }, "partial speech": func(g *autonomousGate) { g.listenUntil = autoNow.Add(time.Second) }, "warning": func(g *autonomousGate) { g.deferUntil = autoNow.Add(time.Second) }, "speech guard": func(g *autonomousGate) { g.guardUntil = autoNow.Add(time.Second) }} {
		x := g
		change(&x)
		if x.allows(autoNow) {
			t.Fatal(name)
		}
	}
}
func TestAutonomousContentVariants(t *testing.T) {
	c := personalityDefaults()
	unique := map[string]bool{}
	bases := map[string]bool{}
	for key, bank := range autonomousLines {
		for _, line := range bank {
			bases[line] = true
			for _, p := range autoPrefixBank(c, "happy", key) {
				s := p + line
				if _, e := validateSpeech(s); e != nil || len(strings.Fields(s)) > 17 {
					t.Fatalf("invalid: %s (%v)", s, e)
				}
				unique[s] = true
			}
		}
	}
	if len(unique) < 300 || len(bases) < 145 { // v0.9.6 added mode personalities
		t.Fatalf("%d variants, %d bases", len(unique), len(bases))
	}
	t.Logf("%d unique maximum-personality variants from %d bases", len(unique), len(bases))
}
func TestAutonomousNoRepeatAndSupportStyle(t *testing.T) {
	a := newAutonomous()
	seen := map[string]bool{}
	for range autonomousLines["desktop"] {
		s := a.replies.pick("auto:desktop", autonomousLines["desktop"])
		if seen[s] {
			t.Fatal("repeat")
		}
		seen[s] = true
	}
	for _, p := range autoPrefixBank(personalityDefaults(), "concerned", "desktop") {
		if strings.Contains(p, "shocking") || strings.Contains(p, "vital") {
			t.Fatal(p)
		}
	}
	c := personalityConfig{}
	for _, p := range autoPrefixBank(c, "happy", "desktop") {
		if p != "" && p != "Hey, boss. " && p != "Quick thought. " {
			t.Fatal(p)
		}
	}
}

func TestFix1FirstDesktopComment(t *testing.T) {
	a := newAutonomous()
	s := autonomousSample{mode: "desktop", idleKnown: true}
	c, v := personalityDefaults(), voiceDefaults()
	autoAdvance(a, autoNow, autoNow.Add(44*time.Second), s)
	if k := a.candidate(autoNow.Add(44*time.Second), s, c, v); k != "" {
		t.Fatal(k)
	}
	n := autoNow.Add(45 * time.Second)
	a.observe(n, s)
	if k := a.candidate(n, s, c, v); k != "desktop" {
		t.Fatal(k)
	}
	a.commit(n, "desktop")
	autoAdvance(a, n, n.Add(90*time.Second), s)
	if k := a.candidate(n.Add(90*time.Second), s, c, v); k != "" {
		t.Fatal("repeat", k)
	}
}
func TestFix1BlockDiagnostics(t *testing.T) {
	a := newAutonomous()
	s := autonomousSample{mode: "desktop", idleKnown: true}
	c, v := personalityDefaults(), voiceDefaults()
	if a.sampleBlock(s, c, v) != "" {
		t.Fatal("unexpected block")
	}
	s.sleep = true
	if a.sampleBlock(s, c, v) != "Sleep mode" {
		t.Fatal("sleep")
	}
	s.sleep = false
	s.warning = true
	if a.sampleBlock(s, c, v) != "Hardware warning has priority" {
		t.Fatal("warning")
	}
	s.warning = false
	c.Initiative = 0
	if a.sampleBlock(s, c, v) == "" {
		t.Fatal("disabled")
	}
	g := autonomousGate{enabled: true, ready: true, volume: 65, blocked: true}
	if g.reason(autoNow) == "" || g.allows(autoNow) {
		t.Fatal("active conversation")
	}
	g.blocked = false
	g.listenUntil = autoNow.Add(time.Second)
	if g.reason(autoNow) != "Microphone speech activity detected" {
		t.Fatal(g.reason(autoNow))
	}
	if !g.allows(autoNow.Add(time.Second)) {
		t.Fatal("expired gate")
	}
}

func TestFix2RoutineEventsDoNotExtendCooldown(t *testing.T) {
	a := newAutonomous()
	r := newReactions(defaults())
	s := autonomousSample{mode: "desktop", idleKnown: true}
	v := voiceDefaults()
	g := autonomousGate{enabled: true, ready: true, volume: 65, deferUntil: autoNow.Add(25 * time.Second)}
	// A routine idle event arrives on every hardware tick, while the original
	// animation engine still holds visual priority. The voice gate must expire.
	for i := 0; i <= 60; i += 3 {
		n := autoNow.Add(time.Duration(i) * time.Second)
		r.external(n, "local", "idle")
		if d := autonomousEventPause("local", "idle", voiceAI(v, "local", "idle")); d != 0 {
			t.Fatal(d)
		}
		state, reason := r.step(n, reactionSample{CPU: 40, GPU: 40, FPS: -1, IdleKnown: true})
		if d := autonomousReactionPause(state, voiceReaction(v, state, reason)); d != 0 {
			t.Fatal(d)
		}
		a.observe(n, s)
		if i >= 45 && (!g.allows(n) || a.candidate(n, s, personalityDefaults(), v) != "desktop") {
			t.Fatal("desktop starved by routine events", i)
		}
	}
}
func TestFix2VisualVersusPriorityEvents(t *testing.T) {
	v := voiceDefaults()
	for _, source := range []string{"codex", "local", "claude"} {
		for _, state := range []string{"idle", "running", "thinking", "coding", "testing"} {
			if d := autonomousEventPause(source, state, voiceAI(v, source, state)); d != 0 {
				t.Fatalf("routine event %s/%s: %v", source, state, d)
			}
		}
		for _, state := range []string{"warning", "error"} {
			if d := autonomousEventPause(source, state, voiceAI(v, source, state)); d <= 0 {
				t.Fatal("missing priority", source, state)
			}
		}
	}
	for _, state := range []string{"idle", "running", "wake"} {
		if d := autonomousReactionPause(state, voiceReaction(v, state, "")); d != 0 {
			t.Fatal(state, d)
		}
	}
	for _, event := range []struct{ state, reason string }{{"warning", "High CPU temperature"}, {"sleep", "Windows input inactive"}, {"success", "Gaming started: hl.exe"}} {
		if d := autonomousReactionPause(event.state, voiceReaction(v, event.state, event.reason)); d <= 0 {
			t.Fatal(event)
		}
	}
	if autonomousEventPause("codex", "success", voiceAI(v, "codex", "success")) <= 0 {
		t.Fatal("spoken completion must have priority")
	}
	if autonomousEventPause("local", "listening", utterance{}) <= 0 {
		t.Fatal("listening must have priority")
	}
}
