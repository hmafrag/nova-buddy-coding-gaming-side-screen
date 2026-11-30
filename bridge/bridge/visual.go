package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

var visualThemes = []string{"Classic NOVA", "Minimal", "Cyber", "Warm Buddy", "Dark Pro", "Matrix", "Ice Blue", "Ember", "Retro Pixel"}
var visualNight = []string{"Off", "On", "Automatic (22:00-07:00)"}
var visualBlink = []string{"Relaxed", "Natural", "Expressive"}
var visualEffects = []string{"Connected", "Disconnected", "Game on", "Coding", "Celebration", "Warning", "Heart", "Achievement", "Surprise", "Christmas", "Birthday", "New Year", "High FPS"}

type visualConfig struct {
	Theme        int    `json:"theme"`
	Motion       int    `json:"motion"`
	Light        int    `json:"light"`
	Night        int    `json:"night"`
	Touch        bool   `json:"touch"`
	Overlay      bool   `json:"overlay"`
	Idle         int    `json:"idle"`
	Blink        int    `json:"blink"`
	Speech       int    `json:"speech"`
	Effects      int    `json:"effects"`
	Music        bool   `json:"music_detection"`
	Achievements bool   `json:"achievements"`
	Holidays     bool   `json:"holidays"`
	Backlight    bool   `json:"night_backlight"`
	Birthday     string `json:"birthday_mm_dd,omitempty"`
}

func visualDefaults() visualConfig {
	return visualConfig{Theme: 0, Motion: 100, Light: 100, Touch: true, Overlay: true, Idle: 100, Blink: 1, Speech: 100, Effects: 100, Music: true, Achievements: true, Holidays: true}
}
func parseVisual(b []byte) (visualConfig, error) {
	c := visualDefaults()
	if !strings.HasPrefix(strings.TrimSpace(string(b)), "{") {
		return c, fmt.Errorf("invalid visual settings object")
	}
	if e := json.Unmarshal(b, &c); e != nil {
		return visualDefaults(), e
	}
	return c, c.validate()
}
func (c visualConfig) validate() error {
	if c.Theme < 0 || c.Theme >= len(visualThemes) || c.Night < 0 || c.Night > 2 || c.Blink < 0 || c.Blink > 2 || c.Light < 20 || c.Light > 100 {
		return fmt.Errorf("invalid theme, night, blink or light (20-100)")
	}
	for _, v := range []int{c.Motion, c.Idle, c.Speech, c.Effects} {
		if v < 0 || v > 100 {
			return fmt.Errorf("visual intensity must be 0-100")
		}
	}
	if c.Birthday != "" {
		if _, e := time.Parse("2006-01-02", "2000-"+c.Birthday); e != nil || len(c.Birthday) != 5 {
			return fmt.Errorf("birthday must be MM-DD or blank")
		}
	}
	return nil
}
func (c visualConfig) night(t time.Time) bool {
	return c.Night == 1 || c.Night == 2 && (t.Hour() >= 22 || t.Hour() < 7)
}
func visualBit(b bool) int {
	if b {
		return 1
	}
	return 0
}
func (c visualConfig) wire(t time.Time) string {
	return fmt.Sprintf("%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d", c.Theme, c.Motion, c.Light, visualBit(c.night(t)), visualBit(c.Touch), visualBit(c.Overlay), c.Idle, c.Blink, c.Speech, c.Effects, visualBit(c.Backlight))
}
func visualCommand(kind, packed string) wireCommand {
	return wireCommand{"home visual " + kind + " " + packed, "NOVA VISUAL " + kind + ": " + packed}
}
func visualPreset(i int) visualConfig {
	c := visualDefaults()
	switch i {
	case 0:
		c.Theme = 1
		c.Motion = 20
		c.Idle = 20
		c.Overlay = false
		c.Effects = 0
		c.Blink = 0
	case 1:
		c.Motion = 60
		c.Idle = 60
		c.Effects = 45
	case 2:
		c.Motion = 85
		c.Idle = 85
		c.Effects = 75
	case 3:
		c.Blink = 2
	}
	return c
}
func visualIntent(s string) string {
	switch s {
	case "show me a surprise", "surprise animation", "do a little dance":
		return "visual_secret"
	case "celebration animation", "show me confetti":
		return "visual_celebrate"
	case "music mode", "dance to the music":
		return "visual_music"
	case "desktop mode", "normal visual mode":
		return "visual_desktop"
	case "automatic visual mode", "auto visual mode":
		return "visual_auto"
	case "show me a heart":
		return "visual_heart"
	}
	return ""
}
func visualHoliday(t time.Time) bool {
	return t.Month() == time.December && (t.Day() == 24 || t.Day() == 25 || t.Day() == 31) || t.Month() == time.January && t.Day() == 1
}

// Fire only on a real increment across a milestone, never on launch or memory reset.
func crossedVisualMilestone(old, new int64, step int64) bool {
	return step > 0 && old >= 0 && new > old && new/step > old/step
}

// A streak is consecutive observed connection days, not a calendar/login guess.
func observedStreak(days map[string]*memoryDay, now time.Time) int {
	n := 0
	for i := 0; i < 30; i++ {
		d := days[now.AddDate(0, 0, -i).Format("2006-01-02")]
		if d == nil || d.Connected < 60 {
			break
		}
		n++
	}
	return n
}

func visualAlertKind(reason string) int {
	switch reason {
	case "High CPU temperature":
		return 1
	case "High GPU temperature":
		return 2
	case "High CPU temperature + GPU":
		return 3
	case "Sustained low FPS":
		return 4
	}
	return 0
}
func visualSeasonEffect(t time.Time) int {
	if t.Month() == time.December && (t.Day() == 24 || t.Day() == 25) {
		return 10
	}
	if t.Month() == time.December && t.Day() == 31 || t.Month() == time.January && t.Day() == 1 {
		return 12
	}
	return 0
}

// A listening hint is a short visual pulse, not the microphone's armed state.
// A repeated partial recognizer result cannot keep the face in LISTENING.
type listenVisualHints struct{ partialShown bool }

func (h *listenVisualHints) event(event string, armed bool) (int, time.Duration, bool) {
	switch event {
	case "clear":
		h.partialShown = false
		return 0, 0, true
	case "ready":
		h.partialShown = false
		if armed {
			return 1, 3 * time.Second, true
		}
	case "activity":
		if armed && !h.partialShown {
			h.partialShown = true
			return 1, 3 * time.Second, true
		}
	case "final":
		h.partialShown = false
	case "thinking":
		return 2, 4 * time.Second, true
	}
	return 0, 0, false
}

type voiceVisualLease struct {
	state int
	until time.Time
}

func (v *voiceVisualLease) set(now time.Time, state int, duration time.Duration) {
	if state == 0 || duration <= 0 {
		*v = voiceVisualLease{}
		return
	}
	v.state, v.until = state, now.Add(duration)
}
func (v voiceVisualLease) at(now time.Time) int {
	if now.Before(v.until) {
		return v.state
	}
	return 0
}
