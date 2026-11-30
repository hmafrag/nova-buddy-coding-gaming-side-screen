package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type VoiceConfig struct {
	Enabled       bool   `json:"enabled"`
	Language      string `json:"language"`
	VoiceName     string `json:"voice_name"`
	Volume        int    `json:"volume"`
	Rate          int    `json:"rate"`
	SpeakAI       bool   `json:"speak_ai"`
	SpeakGaming   bool   `json:"speak_gaming"`
	SpeakWarnings bool   `json:"speak_warnings"`
	SpeakWake     bool   `json:"speak_wake"`
}

func voiceDefaults() VoiceConfig { return VoiceConfig{true, "en", "", 65, 0, true, true, true, false} }
func parseVoiceConfig(b []byte) (VoiceConfig, error) {
	c := voiceDefaults()
	if err := json.Unmarshal(bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf}), &c); err != nil {
		return voiceDefaults(), err
	}
	if (c.Language != "en" && c.Language != "da") || c.Volume < 0 || c.Volume > 100 || c.Rate < -5 || c.Rate > 5 || len(c.VoiceName) > 200 || strings.ContainsRune(c.VoiceName, 0) {
		return voiceDefaults(), fmt.Errorf("invalid language, voice name, volume or rate")
	}
	return c, nil
}

type utterance struct {
	key, text string
	manual    bool
}

func phrase(c VoiceConfig, key, en, da string) utterance {
	if c.Language == "da" {
		return utterance{key, da, false}
	}
	return utterance{key, en, false}
}
func voiceTest(c VoiceConfig) utterance {
	p := phrase(c, "test", "Hello. I am Nova. My voice engine is ready.", "Hej. Jeg er Nova. Min stemme er klar.")
	p.manual = true
	return p
}
func voiceAI(c VoiceConfig, source, state string) utterance {
	if !c.SpeakAI || (source != "codex" && source != "claude") {
		return utterance{}
	}
	name := "Codex"
	if source == "claude" {
		name = "Claude"
	}
	switch state {
	case "success":
		return phrase(c, source+":success", name+" has finished the task.", name+" er færdig med opgaven.")
	case "waiting":
		return phrase(c, source+":waiting", name+" is waiting for your input.", name+" afventer dit input.")
	case "error":
		return phrase(c, source+":error", name+" reported an error.", name+" har meldt en fejl.")
	case "warning":
		return phrase(c, source+":warning", name+" reported a warning.", name+" har meldt en advarsel.")
	}
	return utterance{}
}
func voiceReaction(c VoiceConfig, state, reason string) utterance {
	if state == "warning" && c.SpeakWarnings {
		switch reason {
		case "High CPU temperature + GPU":
			return phrase(c, "temp:both", "Your CPU and GPU temperatures are high.", "Temperaturen på både CPU og GPU er høj.")
		case "High CPU temperature":
			return phrase(c, "temp:cpu", "Your CPU temperature is high.", "Din CPU-temperatur er høj.")
		case "High GPU temperature":
			return phrase(c, "temp:gpu", "Your GPU temperature is high.", "Din GPU-temperatur er høj.")
		case "Sustained low FPS":
			return phrase(c, "fps", "Your frame rate is unusually low.", "Din billedhastighed er lav.")
		}
	}
	if state == "success" && c.SpeakGaming {
		if strings.HasPrefix(reason, "Gaming started: ") {
			return phrase(c, "gaming:start", "Gaming mode activated. Enjoy your game.", "Gamingtilstand aktiveret. God fornøjelse.")
		}
		if reason == "Gaming finished / focus lost" {
			return phrase(c, "gaming:end", "Gaming mode ended.", "Gamingtilstand afsluttet.")
		}
	}
	if state == "wake" && c.SpeakWake {
		return phrase(c, "wake", "Welcome back.", "Velkommen tilbage.")
	}
	return utterance{}
}

type voiceLimiter struct {
	last time.Time
	per  map[string]time.Time
}

func (v *voiceLimiter) allowed(now time.Time, p utterance) bool {
	if p.text == "" {
		return false
	}
	if p.manual {
		return true
	}
	return (v.last.IsZero() || now.Sub(v.last) >= 8*time.Second) && (v.per[p.key].IsZero() || now.Sub(v.per[p.key]) >= 30*time.Second)
}
func (v *voiceLimiter) record(now time.Time, p utterance) {
	if v.per == nil {
		v.per = map[string]time.Time{}
	}
	v.last = now
	v.per[p.key] = now
}
