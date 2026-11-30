package main

import (
	"strings"
	"testing"
	"time"
)

// Every Danish NOVA reply must be valid speech. Its language is passed explicitly
// (ownLang), so short phrases are never misread as English by word detection.
func TestDanishRepliesSpokenAsDanish(t *testing.T) {
	check := func(where, s string) {
		t.Helper()
		if _, err := validateSpeech(s); err != nil || len(strings.Fields(s)) > 20 {
			t.Errorf("%s: invalid speech %q: %v", where, s, err)
		}
	}
	for _, e := range extendedEntries {
		if len(e.replies) > 0 && len(extendedRepliesDA[e.key]) == 0 {
			t.Errorf("no Danish replies for %q", e.key)
		}
	}
	for k, rs := range extendedRepliesDA {
		for _, r := range rs {
			check(k, r)
		}
	}
	for m, rs := range moodLinesDA {
		if len(moodLines[m]) == 0 {
			t.Errorf("unknown mood %q", m)
		}
		for _, r := range rs {
			check("mood "+m, r)
		}
	}
	for en, da := range novaFixedDA {
		check(en, da)
		if novaText("da", en) != da || novaText("en", en) != en {
			t.Errorf("novaText %q", en)
		}
	}
	for m := range moodLines {
		var r replySelector
		for _, e := range extendedEntries {
			for range extendedRepliesDA[e.key] {
				check("styled "+m+" "+e.key, r.personalityNextLang(personalityDefaults(), m, e.key, "da"))
			}
		}
	}
	now := time.Date(2026, 11, 29, 17, 5, 0, 0, time.Local)
	if s := localTimeReplyLang("time", now, "da"); s != "Klokken er 17:05." {
		t.Error(s)
	}
	if s := localTimeReplyLang("date", now, "da"); s != "I dag er det søndag den 29. november 2026." {
		t.Error(s)
	}
	s := hardwareVoiceSample{51, 70, 60, 144, now}
	for _, x := range []string{hardwareSpeechLang(s, now, "da"), voiceMetricLang("cpu", s, now, "da"), voiceMetricLang("fps", s, now, "da"), codexSpeechLang(40, 12, "da"), localTimeReplyLang("date", now, "da")} {
		check("fact", x)
	}
	if ownLang("da") != "da" || ownLang("en") != "" {
		t.Error("ownLang")
	}
	// English stays unchanged.
	if hardwareSpeechLang(s, now, "en") != hardwareSpeech(s, now) || codexSpeechLang(1, 2, "en") != codexSpeech(1, 2) {
		t.Error("English changed")
	}
	// Agent-written English text is never translated.
	if novaText("da", "I fixed the build and all tests pass.") != "I fixed the build and all tests pass." {
		t.Error("agent text translated")
	}
}
