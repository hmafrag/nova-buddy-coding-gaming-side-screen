package main

import (
	"strings"
	"sync"
	"testing"
	"time"
)

func TestPersonalityDefaults(t *testing.T) {
	c, e := parsePersonality([]byte("{}"))
	if e != nil || c != (personalityConfig{100, 100, 100, 100, 100}) {
		t.Fatal(c, e)
	}
}
func TestPersonalityValidation(t *testing.T) {
	for _, s := range []string{`{"energy":101}`, `{"humor":-1}`, `{"sarcasm":"100"}`, `null`, `[]`, `{`} {
		if _, e := parsePersonality([]byte(s)); e == nil {
			t.Fatal(s)
		}
	}
	c, e := parsePersonality(encodeSettings(personalityConfig{0, 20, 40, 60, 80}))
	if e != nil || c != (personalityConfig{0, 20, 40, 60, 80}) {
		t.Fatal(c, e)
	}
}
func TestMoodInteraction(t *testing.T) {
	p := newPersonality(personalityDefaults())
	now := time.Now()
	for _, tc := range []struct{ k, m string }{{"win", "excited"}, {"joke", "playful"}, {"comfort", "sad"}, {"stress", "concerned"}, {"coding", "focused"}, {"sleep", "tired"}, {"wake", "happy"}} {
		p.interact(now, tc.k)
		_, m, _ := p.snapshot(now)
		if m != tc.m {
			t.Fatal(tc, m)
		}
	}
	p.interact(now, "win")
	_, m, _ := p.snapshot(now.Add(91 * time.Second))
	if m != "happy" {
		t.Fatal(m)
	}
}
func TestMoodActivity(t *testing.T) {
	p := newPersonality(personalityDefaults())
	now := time.Now()
	p.observe(now, "gaming", 0, true)
	_, m, _ := p.snapshot(now)
	if m != "excited" {
		t.Fatal(m)
	}
	p.observe(now.Add(time.Second), "coding", 0, true)
	_, m, _ = p.snapshot(now.Add(time.Second))
	if m != "focused" {
		t.Fatal(m)
	}
	p.observe(now.Add(3*time.Minute), "desktop", 3*time.Minute, true)
	_, m, _ = p.snapshot(now.Add(3 * time.Minute))
	if m != "bored" {
		t.Fatal(m)
	}
	p.observe(now.Add(5*time.Minute), "desktop", 5*time.Minute, true)
	_, m, _ = p.snapshot(now.Add(5 * time.Minute))
	if m != "tired" {
		t.Fatal(m)
	}
	p.interact(now.Add(5*time.Minute), "tired")
	_, m, _ = p.snapshot(now.Add(5 * time.Minute))
	if m != "tired" {
		t.Fatal(m)
	}
}
func TestMoodEvents(t *testing.T) {
	p := newPersonality(personalityDefaults())
	now := time.Now()
	for _, tc := range []struct{ source, state, m string }{{"codex", "error", "annoyed"}, {"codex", "success", "excited"}, {"local", "warning", "concerned"}, {"local", "sleep", "tired"}, {"local", "wake", "happy"}} {
		p.event(now, tc.source, tc.state)
		_, m, _ := p.snapshot(now)
		if m != tc.m {
			t.Fatal(tc, m)
		}
	}
}
func TestPersonalityReplyStyle(t *testing.T) {
	zero := personalityConfig{}
	base := "I'm doing fine."
	if s := personalityStyle(zero, "happy", "hello", base); s != base {
		t.Fatal(s)
	}
	for i := 0; i < 200; i++ {
		if s := personalityStyle(personalityDefaults(), "happy", "comfort", base); s != base {
			t.Fatal(s)
		}
		s := personalityStyle(personalityDefaults(), "happy", "hello", base)
		if s == base || !strings.HasSuffix(s, "!") {
			t.Fatal(s)
		}
	}
}
func TestPersonalityAllReplies(t *testing.T) {
	for m := range moodLines {
		var r replySelector
		for _, e := range extendedEntries {
			for range e.replies {
				s := r.personalityNext(personalityDefaults(), m, e.key)
				if _, err := validateSpeech(s); err != nil || len(strings.Fields(s)) > 20 {
					t.Fatal(m, e.key, s, err)
				}
			}
		}
	}
}
func TestPersonalityConcurrent(t *testing.T) {
	p := newPersonality(personalityDefaults())
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				now := time.Now()
				p.observe(now, "gaming", 0, true)
				p.interact(now, "joke")
				p.snapshot(now)
				p.event(now, "codex", "success")
			}
		}()
	}
	wg.Wait()
}
