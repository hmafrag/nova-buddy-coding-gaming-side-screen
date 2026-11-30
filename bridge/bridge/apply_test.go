package main

import (
	"sync"
	"testing"
	"time"
)

func TestApplyPersonalityKeepsMood(t *testing.T) {
	p := newPersonality(personalityDefaults())
	now := time.Now()
	p.mu.Lock()
	p.set(now, "excited", "test", time.Minute)
	p.mu.Unlock()
	c := personalityDefaults()
	c.Humor = 12
	p.applyConfig(c)
	got, mood, reason := p.snapshot(now)
	if got != c || mood != "excited" || reason != "test" {
		t.Fatalf("apply reset mood: %v %s %s", got, mood, reason)
	}
}
func TestApplyPersonalityConcurrent(t *testing.T) {
	p := newPersonality(personalityDefaults())
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				c := personalityDefaults()
				c.Energy = j
				p.applyConfig(c)
				p.snapshot(time.Now())
			}
		}()
	}
	wg.Wait()
}
func TestApplyReactionsPreservesAIAndCooldown(t *testing.T) {
	r := newReactions(defaults())
	now := time.Now()
	r.external(now, "codex", "coding")
	r.lastWarning = now
	r.cpu = sustained{since: now, active: true}
	r.gpu = sustained{since: now, active: true}
	c := r.cfg
	c.CPUWarning = 95
	if !r.applyConfig(c) || r.cfg != c || r.cpu.active || !r.gpu.active || r.ai["codex"].IsZero() || r.lastWarning != now {
		t.Fatal("incorrect reaction reload")
	}
	if r.applyConfig(c) {
		t.Fatal("unchanged settings were reapplied")
	}
}
func TestApplyMicrophoneConfigEquality(t *testing.T) {
	a, b := listenDefaults(), listenDefaults()
	x, y := 42, 42
	a.Device = &x
	b.Device = &y
	a.DeviceName = "Buds"
	b.DeviceName = "Buds"
	a.DeviceAPI = "WDM-KS"
	b.DeviceAPI = "WDM-KS"
	if !sameListenConfig(a, b) {
		t.Fatal("identical selections must not restart microphone")
	}
	b.Confidence = .8
	if sameListenConfig(a, b) {
		t.Fatal("confidence change was missed")
	}
	b = a
	b.Device = nil
	if sameListenConfig(a, b) {
		t.Fatal("device removal was missed")
	}
	b = a
	y = 43
	b.Device = &y
	if sameListenConfig(a, b) {
		t.Fatal("device change was missed")
	}
}
