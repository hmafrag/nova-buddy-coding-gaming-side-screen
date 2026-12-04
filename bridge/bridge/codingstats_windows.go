//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

var codingTracker = newCodingStats(time.Now())
var codingStatsSavedAt time.Time

func codingStatsPath() string { return filepath.Join(root, "coding-stats.json") }

// initCodingStats restores today's counters after a Bridge restart.
func initCodingStats() {
	if b, e := os.ReadFile(codingStatsPath()); e == nil {
		codingTracker.load(b, time.Now())
	}
}

// saveCodingStats writes the day's counters at most every 10 seconds.
func saveCodingStats() {
	if time.Since(codingStatsSavedAt) < 10*time.Second {
		return
	}
	codingStatsSavedAt = time.Now()
	if b, ok := codingTracker.save(); ok {
		tmp := codingStatsPath() + ".tmp"
		if os.WriteFile(tmp, b, 0600) == nil {
			_ = os.Rename(tmp, codingStatsPath())
		}
	}
}

// codeStatsKey is the wire value without the timer field (NOVA counts that itself).
func codeStatsKey(w string) string {
	f := strings.Split(w, ",")
	if len(f) == 8 {
		f[5] = ""
	}
	return strings.Join(f, ",")
}

// announceOutsideCoding: when you are not on the coding screen (but not gaming),
// NOVA still tells you that an agent needs you or finished. In coding mode the
// main loop announces it together with the face change.
func announceOutsideCoding(e agentEvent) {
	if e.Note == (statsResult{}) {
		return
	}
	agentMu.Lock()
	mode := currentMode
	agentMu.Unlock()
	if mode == "Coding" || mode == "Gaming" {
		return
	}
	_ = submitVoice(codingVoice(currentVoiceConfig(), e.Source, e.State, e.Note))
}
