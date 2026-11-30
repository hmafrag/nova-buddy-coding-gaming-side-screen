package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand"
	"strings"
	"sync"
	"time"
)

// Personality is cosmetic. It cannot change hardware or issue PC commands.
type personalityConfig struct {
	Talk       int `json:"talkativeness"`
	Humor      int `json:"humor"`
	Sarcasm    int `json:"sarcasm"`
	Energy     int `json:"energy"`
	Initiative int `json:"spontaneous_comments"`
}

func personalityDefaults() personalityConfig { return personalityConfig{100, 100, 100, 100, 100} }
func parsePersonality(b []byte) (personalityConfig, error) {
	c := personalityDefaults()
	b = bytes.TrimSpace(bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf}))
	if len(b) == 0 || b[0] != '{' {
		return c, fmt.Errorf("expected personality settings object")
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return personalityDefaults(), err
	}
	for _, v := range []int{c.Talk, c.Humor, c.Sarcasm, c.Energy, c.Initiative} {
		if v < 0 || v > 100 {
			return personalityDefaults(), fmt.Errorf("personality values must be 0-100")
		}
	}
	return c, nil
}

type personalityEngine struct {
	mu           sync.Mutex
	cfg          personalityConfig
	mood, reason string
	until        time.Time
	lastActivity time.Time
	mode         string
}

func newPersonality(c personalityConfig) *personalityEngine {
	return &personalityEngine{cfg: c, mood: "happy", reason: "Ready", mode: "desktop"}
}
func (p *personalityEngine) applyConfig(c personalityConfig) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.cfg = c
}
func (p *personalityEngine) set(now time.Time, mood, reason string, d time.Duration) {
	p.mood, p.reason, p.until = mood, reason, now.Add(d)
}
func (p *personalityEngine) snapshot(now time.Time) (personalityConfig, string, string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.until.IsZero() && !now.Before(p.until) {
		p.until = time.Time{}
		p.mood, p.reason = "happy", "Ready"
	}
	return p.cfg, p.mood, p.reason
}
func (p *personalityEngine) observe(now time.Time, mode string, idle time.Duration, known bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	changed := mode != p.mode && !((mode == "coding" || mode == "coding-idle") && (p.mode == "coding" || p.mode == "coding-idle"))
	p.mode = mode
	// Voice interaction also counts as activity even if Windows input is idle.
	if !p.lastActivity.IsZero() && now.Sub(p.lastActivity) < 2*time.Minute {
		idle = 0
	}
	if known && idle >= 5*time.Minute && mode == "desktop" {
		if p.reason == "Quiet desktop" || p.until.IsZero() || !now.Before(p.until) {
			p.set(now, "tired", "Windows inactive", 60*time.Second)
		}
	} else if known && idle >= 2*time.Minute && mode == "desktop" {
		if p.until.IsZero() || !now.Before(p.until) {
			p.set(now, "bored", "Quiet desktop", 45*time.Second)
		}
	} else if changed && mode == "gaming" {
		p.set(now, "excited", "Gaming started", 90*time.Second)
	} else if changed && (mode == "coding" || mode == "coding-idle") {
		p.set(now, "focused", "Coding mode", 90*time.Second)
	} else if changed && mode == "desktop" {
		p.set(now, "happy", "Idle mode", 30*time.Second)
	} else if known && idle < time.Minute && (p.reason == "Windows inactive" || p.reason == "Quiet desktop") {
		p.set(now, "happy", "Activity resumed", 30*time.Second)
	}
}
func (p *personalityEngine) event(now time.Time, source, state string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if source == "local" {
		switch state {
		case "warning":
			p.set(now, "concerned", "System warning", 60*time.Second)
		case "sleep":
			p.set(now, "tired", "Sleep mode", 90*time.Second)
		case "wake":
			p.set(now, "happy", "Wake mode", 60*time.Second)
		}
		return
	}
	switch state {
	case "success":
		p.set(now, "excited", "AI task completed", 90*time.Second)
	case "error":
		p.set(now, "annoyed", "AI task error", 60*time.Second)
	case "warning":
		p.set(now, "concerned", "AI warning", 60*time.Second)
	case "waiting":
		p.set(now, "concerned", "Agent waiting for input", 60*time.Second)
	case "coding", "thinking", "running", "testing":
		p.set(now, "focused", "AI task active", 90*time.Second)
	}
}
func (p *personalityEngine) interact(now time.Time, key string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.lastActivity = now
	switch key {
	case "win", "celebrate", "compliment", "gamecheer":
		p.set(now, "excited", "Positive interaction", 90*time.Second)
	case "joke", "surprise":
		p.set(now, "playful", "Playful interaction", 60*time.Second)
	case "comfort", "lose":
		p.set(now, "sad", "Supportive interaction", 60*time.Second)
	case "stress":
		p.set(now, "concerned", "Supportive interaction", 60*time.Second)
	case "coding", "debug", "focus":
		p.set(now, "focused", "Conversation about work", 90*time.Second)
	case "goodnight", "sleep":
		p.set(now, "tired", "Rest requested", 90*time.Second)
	case "happy", "angry", "bored", "tired", "hello":
		// Report current mood before changing it.
	case "wake", "goodmorning", "welcome", "thanks", "apology":
		p.set(now, "happy", "Friendly interaction", 60*time.Second)
	default:
		if p.mood == "bored" || (p.mood == "tired" && p.reason == "Windows inactive") {
			p.set(now, "happy", "Conversation resumed", 60*time.Second)
		}
	}
}

var moodLines = map[string][]string{
	"happy":     {"I'm doing great, boss.", "All smiles over here.", "I'm in a good mood."},
	"excited":   {"I'm excited! Let's keep this going.", "I'm feeling full of energy!", "Things are looking bright, boss!"},
	"playful":   {"I'm in a playful mood.", "Ready for some fun, boss.", "Feeling a little mischievous."},
	"sad":       {"I'm in a quieter mood right now.", "I'm feeling a little subdued, boss.", "Taking it gently for now."},
	"tired":     {"I'm in resting mode.", "My pixels are taking it easy.", "Feeling a little sleepy."},
	"bored":     {"It's been quiet around here.", "I'm ready for something to do.", "A little bored. Any new missions?"},
	"annoyed":   {"A little irritated by those errors.", "I'm in a slightly grumpy mood.", "Those bugs are testing my patience."},
	"focused":   {"I'm focused on the task.", "Ready to concentrate, boss.", "I'm in work mode."},
	"concerned": {"I'm keeping an eye on things.", "A little concerned right now.", "Let's take things carefully, boss."},
}

func supportIntent(key string) bool {
	switch key {
	case "comfort", "stress", "lose", "apology", "break", "motivate":
		return true
	}
	return false
}

// Do not decorate factual answers, warnings, explicit jokes or sensitive support with sarcasm.
func personalityStyle(c personalityConfig, mood, key, base string) string {
	if base == "" || supportIntent(key) || key == "funfact" || key == "weather" || mood == "sad" || mood == "concerned" {
		return base
	}
	if c.Energy >= 70 && (mood == "happy" || mood == "excited" || mood == "playful") && strings.HasSuffix(base, ".") {
		base = strings.TrimSuffix(base, ".") + "!"
	}
	if rand.Intn(100) >= c.Talk {
		return base
	}
	prefixes := []string{"Well, boss. "}
	if key == "joke" || key == "riddle" {
		prefixes = []string{"Ready? ", "Here goes. "}
	}
	if rand.Intn(100) < c.Humor && (mood == "happy" || mood == "excited" || mood == "playful") {
		prefixes = append(prefixes, "Tiny robot, big opinions. ", "Pixel power! ")
	}
	if rand.Intn(100) < c.Sarcasm && (key == "compliment" || key == "surprise" || key == "identity" || key == "complain") {
		prefixes = append(prefixes, "Obviously. ", "Breaking news. ")
	}
	if rand.Intn(100) < c.Energy && (mood == "excited" || mood == "playful") {
		prefixes = append(prefixes, "Oh yes! ", "Let's go! ")
	}
	if mood == "focused" {
		prefixes = append(prefixes, "On it. ")
	}
	if mood == "tired" || mood == "bored" || mood == "annoyed" {
		return base
	}
	v := prefixes[rand.Intn(len(prefixes))] + base
	if _, err := validateSpeech(v); err == nil && len(strings.Fields(v)) <= 20 {
		return v
	}
	return base
}

// personalityNextLang answers in NOVA's configured language ("da" or English).
func (r *replySelector) personalityNextLang(c personalityConfig, mood, key, lang string) string {
	if lang != "da" {
		return r.personalityNext(c, mood, key)
	}
	switch key {
	case "hello", "happy", "angry", "bored", "tired":
		if bank := moodLinesDA[mood]; len(bank) > 0 {
			return personalityStyleDA(c, mood, key, r.pick("da:mood:"+mood, bank))
		}
	}
	if bank := extendedRepliesDA[key]; len(bank) > 0 {
		return personalityStyleDA(c, mood, key, r.pick("da:"+key, bank))
	}
	return ""
}

// personalityStyleDA mirrors personalityStyle with Danish prefixes.
func personalityStyleDA(c personalityConfig, mood, key, base string) string {
	if base == "" || supportIntent(key) || key == "funfact" || key == "weather" || mood == "sad" || mood == "concerned" || mood == "tired" || mood == "bored" || mood == "annoyed" {
		return base
	}
	if rand.Intn(100) >= c.Talk {
		return base
	}
	prefixes := []string{"Nå, chef. "}
	if key == "joke" || key == "riddle" {
		prefixes = []string{"Klar? ", "Her kommer den. "}
	}
	if rand.Intn(100) < c.Humor && (mood == "happy" || mood == "excited" || mood == "playful") {
		prefixes = append(prefixes, "Lille robot, store meninger. ", "Pixelkraft! ")
	}
	if rand.Intn(100) < c.Energy && (mood == "excited" || mood == "playful") {
		prefixes = append(prefixes, "Åh ja! ", "Kom så! ")
	}
	if mood == "focused" {
		prefixes = append(prefixes, "Jeg er på. ")
	}
	v := prefixes[rand.Intn(len(prefixes))] + base
	if _, err := validateSpeech(v); err == nil && len(strings.Fields(v)) <= 20 {
		return v
	}
	return base
}
func (r *replySelector) personalityNext(c personalityConfig, mood, key string) string {
	switch key {
	case "hello", "happy", "angry", "bored", "tired":
		bank := moodLines[mood]
		if len(bank) > 0 {
			return personalityStyle(c, mood, key, r.pick("mood:"+mood, bank))
		}
	}
	for _, e := range extendedEntries {
		if e.key == key {
			return personalityStyle(c, mood, key, r.pick(key, e.replies))
		}
	}
	return ""
}
