package main

import (
	"strings"
	"testing"
	"time"
)

func TestExtendedAliases(t *testing.T) {
	seen := map[string]string{}
	intents := map[string]bool{}
	for k := range commandPhrases {
		intents[k] = true
	}
	for _, e := range extendedEntries {
		intents[e.key] = true
		for _, a := range e.aliases {
			n := normalizeCommand(a)
			if old := seen[n]; old != "" && old != e.key {
				t.Errorf("duplicate alias %s", a)
			}
			seen[n] = e.key
			if got, w := commandIntent("hey nova "+a, false); got != e.key || !w {
				t.Errorf("%q got %q want %q", a, got, e.key)
			}
			if got, _ := commandIntent(a, false); got != "" {
				t.Errorf("unarmed %q -> %q", a, got)
			}
		}
	}
	if len(intents) < 50 {
		t.Fatal(len(intents))
	}
	t.Logf("%d intents; %d new-bank aliases", len(intents), len(seen))
}
func TestExtendedVariants(t *testing.T) {
	seen := map[string]bool{}
	base := 0
	for _, e := range extendedEntries {
		base += len(e.replies)
	}
	for _, rs := range extendedReplies {
		for _, v := range rs {
			if _, err := validateSpeech(v); err != nil {
				t.Fatal(err)
			}
			if len(strings.Fields(v)) > 20 {
				t.Fatal(v)
			}
			seen[v] = true
		}
	}
	if len(seen) < 500 {
		t.Fatal(len(seen))
	}
	t.Logf("%d base replies; %d unique variations", base, len(seen))
}
func TestExtendedNoRepeat(t *testing.T) {
	for _, e := range extendedEntries {
		var r replySelector
		seen := map[int]bool{}
		for range e.replies {
			if r.next(e.key) == "" {
				t.Fatal(e.key)
			}
			i := r.lastBase[e.key]
			if seen[i] {
				t.Fatal(e.key, i)
			}
			seen[i] = true
		}
		if len(e.replies) > 1 {
			last := r.lastBase[e.key]
			r.next(e.key)
			if r.lastBase[e.key] == last {
				t.Fatal(e.key)
			}
		}
	}
}
func TestExtendedFlexible(t *testing.T) {
	for _, x := range []struct{ s, w string }{{"could you give me a riddle please", "riddle"}, {"i am feeling stressed today", "stress"}, {"hey nova can you tell me a fun fact", "funfact"}, {"hey nova thanks", "thanks"}, {"hey nova don't tell me a joke", ""}, {"delete files and tell me a fact", ""}, {"gpu and give me a riddle", ""}, {"tell me a joke and give me a riddle", ""}, {"please repeat that", "repeat"}, {"what is the date today please", "date"}, {"what is my cpu temperature", "cpu"}} {
		if got, _ := commandIntent(x.s, true); got != x.w {
			t.Errorf("%s got %s want %s", x.s, got, x.w)
		}
	}
}
func TestExtendedTime(t *testing.T) {
	now := time.Date(2026, 11, 27, 13, 5, 0, 0, time.UTC)
	if localTimeReply("time", now) != "It is 1:05 PM." || localTimeReply("date", now) != "Today is Friday, November 27, 2026." {
		t.Fatal(now)
	}
}

func BenchmarkExtendedIntent(b *testing.B) {
	for i := 0; i < b.N; i++ {
		commandIntent("hey nova could you give me a riddle please", false)
	}
}
