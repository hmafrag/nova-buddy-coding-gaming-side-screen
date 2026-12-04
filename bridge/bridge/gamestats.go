package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
)

// v1.2.1 gaming screen: session timer, time played today, session average FPS
// and the highest GPU temperature of the session, plus the game's name.
type gameStats struct {
	mu      sync.Mutex
	day     string
	played  time.Duration // today, all sessions
	name    string
	start   time.Time
	seen    time.Time
	fpsSum  int
	fpsN    int
	maxGPU  int
	changed bool
}

func newGameStats(now time.Time) *gameStats {
	return &gameStats{day: now.Format("2006-01-02"), maxGPU: -1}
}

// observe is called about once a second with the current game session (name ""
// when no game runs), the latest FPS and GPU temperature (-1 unknown).
func (g *gameStats) observe(name string, start time.Time, fps, gpuTemp int, now time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if d := now.Format("2006-01-02"); d != g.day {
		g.day, g.played, g.changed = d, 0, true
	}
	if name == "" || start.IsZero() {
		g.name, g.start, g.seen = "", time.Time{}, time.Time{}
		return
	}
	if !start.Equal(g.start) {
		g.name, g.start, g.seen = name, start, time.Time{}
		g.fpsSum, g.fpsN, g.maxGPU = 0, 0, -1
	}
	if !g.seen.IsZero() {
		// Only short gaps count (a sleeping PC is not playing).
		if d := now.Sub(g.seen); d > 0 && d <= 15*time.Second {
			g.played += d
			g.changed = true
		}
	}
	g.seen = now
	if fps > 0 && fps < 1000 {
		g.fpsSum += fps
		g.fpsN++
	}
	if gpuTemp > 0 && gpuTemp <= 150 && gpuTemp > g.maxGPU {
		g.maxGPU = gpuTemp
	}
}

// gameWireName keeps the characters NOVA's shell and font take safely:
// letters, digits and . : + - ; spaces become '_', Danish letters are spelled out.
func gameWireName(name string) string {
	r := strings.NewReplacer("æ", "ae", "ø", "oe", "å", "aa", "Æ", "Ae", "Ø", "Oe", "Å", "Aa", "&", "+")
	var b strings.Builder
	space := false
	for _, c := range r.Replace(name) {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '.', c == ':', c == '+', c == '-':
			if space && b.Len() > 0 {
				b.WriteByte('_')
			}
			space = false
			b.WriteRune(c)
		case c == ' ', c == '_', c == '\t':
			space = true
		}
		if b.Len() >= 28 {
			break
		}
	}
	s := b.String()
	if len(s) > 28 {
		s = s[:28]
	}
	return strings.TrimRight(s, "_")
}

// wire is "home visual gameinfo S,T,A,M,NAME"; ok is false when no game runs.
func (g *gameStats) wire(now time.Time) (string, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.start.IsZero() {
		return "", false
	}
	avg := -1
	if g.fpsN > 0 {
		avg = clampInt((g.fpsSum+g.fpsN/2)/g.fpsN, 0, 999)
	}
	return fmt.Sprintf("%d,%d,%d,%d,%s", clampInt(int(now.Sub(g.start)/time.Second), 0, 359999),
		clampInt(int(g.played/time.Minute), 0, 1440), avg, clampInt(g.maxGPU, -1, 150), gameWireName(g.name)), true
}

func (g *gameStats) save() ([]byte, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.changed {
		return nil, false
	}
	g.changed = false
	b, _ := json.Marshal(struct {
		Day     string `json:"day"`
		PlaySec int    `json:"play_sec"`
	}{g.day, int(g.played / time.Second)})
	return b, true
}

// load restores today's play time after a Bridge restart.
func (g *gameStats) load(b []byte, now time.Time) {
	var v struct {
		Day     string `json:"day"`
		PlaySec int    `json:"play_sec"`
	}
	if len(b) > 1024 || json.Unmarshal(b, &v) != nil || v.Day != now.Format("2006-01-02") {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.played = time.Duration(clampInt(v.PlaySec, 0, 86400)) * time.Second
}

// playedMinutes is today's play time over all sessions.
func (g *gameStats) playedMinutes(now time.Time) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	if now.Format("2006-01-02") != g.day {
		return 0
	}
	return clampInt(int(g.played/time.Minute), 0, 1440)
}

// daySumWire is "home visual daysum D,W,K,G" for the idle screen: coding jobs
// done and minutes coded (from the coding wire D,A,P,E,S,T,G,W), tokens today in
// thousands and minutes played today.
func daySumWire(codingWire string, tokensToday int64, playMin int) string {
	f := strings.Split(codingWire, ",")
	done, work := "0", "0"
	if len(f) == 8 {
		done, work = f[0], f[7]
	}
	return fmt.Sprintf("%s,%s,%d,%d", done, work, kTok(tokensToday), clampInt(playMin, 0, 1440))
}
