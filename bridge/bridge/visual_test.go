package main

import (
	"strings"
	"testing"
	"time"
)

func TestVisualDefaultsAndWire(t *testing.T) {
	c, e := parseVisual([]byte(`{}`))
	if e != nil || c != visualDefaults() {
		t.Fatal(c, e)
	}
	if c.wire(time.Now()) != "0,100,100,0,1,1,100,1,100,100,0" {
		t.Fatal(c.wire(time.Now()))
	}
	c.Theme = 8
	c.Night = 1
	c.Backlight = true
	if c.wire(time.Now()) != "8,100,100,1,1,1,100,1,100,100,1" {
		t.Fatal(c.wire(time.Now()))
	}
	if w := visualCommand("config", c.wire(time.Now())); !strings.HasPrefix(w.text, "home visual config ") || !strings.HasPrefix(w.ack, "NOVA VISUAL config: ") {
		t.Fatal(w)
	}
}
func TestVisualValidation(t *testing.T) {
	for _, s := range []string{`null`, `[]`, `{"theme":9}`, `{"motion":101}`, `{"light":19}`, `{"night":3}`, `{"blink":-1}`, `{"speech":-1}`, `{"effects":101}`, `{"idle":-1}`, `{"birthday_mm_dd":"02-30"}`, `{"birthday_mm_dd":"2-9"}`, `{"night_backlight":1}`} {
		if _, e := parseVisual([]byte(s)); e == nil {
			t.Errorf("accepted %s", s)
		}
	}
	if c, e := parseVisual([]byte(`{"birthday_mm_dd":"02-29","theme":8}`)); e != nil || c.Theme != 8 {
		t.Fatal(c, e)
	}
}
func TestVisualNightBoundaries(t *testing.T) {
	c := visualDefaults()
	c.Night = 2
	for _, p := range []struct {
		h    int
		want bool
	}{{0, true}, {6, true}, {7, false}, {21, false}, {22, true}, {23, true}} {
		if c.night(time.Date(2026, 1, 1, p.h, 0, 0, 0, time.Local)) != p.want {
			t.Fatal(p)
		}
	}
}
func TestVisualPresets(t *testing.T) {
	for i := 0; i < 4; i++ {
		c := visualPreset(i)
		if e := c.validate(); e != nil {
			t.Fatal(i, e)
		}
	}
	if visualPreset(0).Overlay || visualPreset(0).Effects != 0 || visualPreset(3).Blink != 2 {
		t.Fatal("bad preset")
	}
}
func TestVisualCommandsWakeGate(t *testing.T) {
	for _, p := range []struct{ s, w string }{{"show me a surprise", "visual_secret"}, {"show me confetti", "visual_celebrate"}, {"music mode", "visual_music"}, {"desktop mode", "visual_desktop"}, {"automatic visual mode", "visual_auto"}, {"show me a heart", "visual_heart"}} {
		if a, _ := commandIntent(p.s, false); a != "" {
			t.Fatal(a)
		}
		if a, w := commandIntent("hey nova "+p.s, false); a != p.w || !w {
			t.Fatal(a, w)
		}
		if a, _ := commandIntent("hey nova do not "+p.s, false); a != "" {
			t.Fatal(a)
		}
	}
}
func TestVisualAchievements(t *testing.T) {
	for _, p := range []struct {
		old, new int64
		want     bool
	}{{99, 100, true}, {100, 100, false}, {100, 1, false}, {98, 99, false}, {199, 201, true}} {
		if crossedVisualMilestone(p.old, p.new, 100) != p.want {
			t.Fatal(p)
		}
	}
	if crossedVisualMilestone(1, 2, 0) {
		t.Fatal("zero threshold")
	}
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.Local)
	days := map[string]*memoryDay{}
	for i := 0; i < 3; i++ {
		days[now.AddDate(0, 0, -i).Format("2006-01-02")] = &memoryDay{Connected: 60}
	}
	if observedStreak(days, now) != 3 {
		t.Fatal("streak")
	}
	days["2026-11-26"].Connected = 59
	if observedStreak(days, now) != 1 {
		t.Fatal("streak gap")
	}
}
func TestVisualHoliday(t *testing.T) {
	for _, p := range []struct {
		m    time.Month
		d    int
		want bool
	}{{12, 24, true}, {12, 25, true}, {12, 31, true}, {1, 1, true}, {12, 23, false}, {11, 27, false}} {
		if visualHoliday(time.Date(2026, p.m, p.d, 0, 0, 0, 0, time.Local)) != p.want {
			t.Fatal(p)
		}
	}
}
func TestVisualAlertAndSeason(t *testing.T) {
	for _, p := range []struct {
		s string
		k int
	}{{"High CPU temperature", 1}, {"High GPU temperature", 2}, {"High CPU temperature + GPU", 3}, {"Sustained low FPS", 4}, {"unknown", 0}} {
		if visualAlertKind(p.s) != p.k {
			t.Fatal(p)
		}
	}
	if visualSeasonEffect(time.Date(2026, 12, 25, 0, 0, 0, 0, time.Local)) != 10 || visualSeasonEffect(time.Date(2027, 1, 1, 0, 0, 0, 0, time.Local)) != 12 {
		t.Fatal("season")
	}
}

func TestListeningVisualExpiresDuringArmedConversation(t *testing.T) {
	now := time.Unix(100, 0)
	var h listenVisualHints
	var l voiceVisualLease
	var c conversationWindow
	c.renew(now, 30*time.Second)
	apply := func(event string, at time.Time) {
		if s, d, ok := h.event(event, c.active(at)); ok {
			l.set(at, s, d)
		}
	}
	apply("ready", now)
	if l.at(now) != 1 {
		t.Fatal("missing wake hint")
	}
	for i := 1; i <= 200; i++ {
		apply("tick", now.Add(time.Duration(i)*50*time.Millisecond))
	}
	if l.at(now.Add(4*time.Second)) != 0 || !c.active(now.Add(4*time.Second)) {
		t.Fatal("visual tied to armed mic")
	}
	apply("activity", now.Add(5*time.Second))
	if l.at(now.Add(5*time.Second)) != 1 {
		t.Fatal("missing speech hint")
	}
	for i := 1; i <= 40; i++ {
		apply("activity", now.Add(5*time.Second+time.Duration(i)*250*time.Millisecond))
	}
	if l.at(now.Add(9*time.Second)) != 0 {
		t.Fatal("repeated partial speech kept listening visible")
	}
	apply("final", now.Add(16*time.Second))
	apply("activity", now.Add(17*time.Second))
	if l.at(now.Add(17*time.Second)) != 1 {
		t.Fatal("new utterance did not get hint")
	}
	apply("clear", now.Add(18*time.Second))
	if l.at(now.Add(18*time.Second)) != 0 {
		t.Fatal("clear failed")
	}
}
func TestVoiceVisualLeaseClearAndExpiry(t *testing.T) {
	now := time.Unix(100, 0)
	var v voiceVisualLease
	v.set(now, 2, 4*time.Second)
	if v.at(now.Add(3*time.Second)) != 2 || v.at(now.Add(4*time.Second)) != 0 {
		t.Fatal("thinking expiry")
	}
	v.set(now, 1, 3*time.Second)
	v.set(now, 0, 0)
	if v.at(now) != 0 {
		t.Fatal("cancelled voice hint")
	}
	var h listenVisualHints
	if _, _, ok := h.event("activity", false); ok {
		t.Fatal("unarmed ambient speech")
	}
}
