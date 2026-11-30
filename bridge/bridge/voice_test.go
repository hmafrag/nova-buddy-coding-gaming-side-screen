package main

import (
	"strings"
	"testing"
	"time"
)

func TestVoiceConfig(t *testing.T) {
	c, e := parseVoiceConfig([]byte(`{"language":"da","volume":50}`))
	if e != nil || c.Language != "da" || !c.SpeakAI || c.Volume != 50 {
		t.Fatal(c, e)
	}
	for _, b := range []string{`{"language":"xx"}`, `{"volume":101}`, `{"rate":6}`, `{"voice_name":"\u0000"}`} {
		if _, e := parseVoiceConfig([]byte(b)); e == nil {
			t.Fatal(b)
		}
	}
}
func TestVoiceAI(t *testing.T) {
	c := voiceDefaults()
	if voiceAI(c, "codex", "success").text == "" || voiceAI(c, "claude", "waiting").text == "" || voiceAI(c, "codex", "thinking").text != "" || voiceAI(c, "local", "success").text != "" {
		t.Fatal("wrong mapping")
	}
	c.SpeakAI = false
	if voiceAI(c, "codex", "success").text != "" {
		t.Fatal("disabled")
	}
}
func TestVoiceReaction(t *testing.T) {
	c := voiceDefaults()
	if voiceReaction(c, "warning", "High CPU temperature + GPU").text == "" || voiceReaction(c, "warning", "Sustained low FPS").text == "" || voiceReaction(c, "running", "Gaming: game").text != "" || voiceReaction(c, "sleep", "Windows input inactive").text != "" {
		t.Fatal("wrong mapping")
	}
	if strings.Contains(voiceReaction(c, "success", "Gaming started: untrusted game name").text, "untrusted") {
		t.Fatal("dynamic text")
	}
	c.SpeakWarnings = false
	if voiceReaction(c, "warning", "High CPU temperature").text != "" {
		t.Fatal("disabled")
	}
}
func TestVoiceDanishAndManual(t *testing.T) {
	c := voiceDefaults()
	c.Language = "da"
	p := voiceTest(c)
	if !p.manual || !strings.HasPrefix(p.text, "Hej") || !strings.Contains(voiceAI(c, "codex", "success").text, "færdig") {
		t.Fatal(p)
	}
}
func TestVoiceLimiter(t *testing.T) {
	c := voiceDefaults()
	v := voiceLimiter{}
	now := time.Now()
	p := voiceAI(c, "codex", "success")
	q := voiceAI(c, "claude", "waiting")
	if !v.allowed(now, p) {
		t.Fatal("first")
	}
	v.record(now, p)
	if v.allowed(now.Add(time.Second), q) || v.allowed(now.Add(20*time.Second), p) || !v.allowed(now.Add(8*time.Second), q) || !v.allowed(now.Add(30*time.Second), p) || !v.allowed(now, voiceTest(c)) || v.allowed(now, utterance{}) {
		t.Fatal("limiter")
	}
}
