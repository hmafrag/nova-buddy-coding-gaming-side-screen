//go:build windows

package main

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"time"
)

var gameTracker = newGameStats(time.Now())
var gpuTempNow atomic.Int32 // latest GPU temperature in C, -1 unknown
var gameStatsSavedAt time.Time

func gameStatsPath() string { return filepath.Join(root, "gaming-stats.json") }

func initGameStats() {
	gpuTempNow.Store(-1)
	if b, e := os.ReadFile(gameStatsPath()); e == nil {
		gameTracker.load(b, time.Now())
	}
}

// gameSession returns the running game's name and when its session started.
func gameSession() (string, time.Time) {
	activeGame()
	gameSessionMu.Lock()
	defer gameSessionMu.Unlock()
	return gameSessionName, gameSessionStart
}

// observeGame feeds the tracker (about once a second) and saves today's play time.
func observeGame(now time.Time) {
	name, start := gameSession()
	gameTracker.observe(name, start, gameFPS(), int(gpuTempNow.Load()), now)
	if now.Sub(gameStatsSavedAt) >= 30*time.Second {
		gameStatsSavedAt = now
		if b, ok := gameTracker.save(); ok {
			tmp := gameStatsPath() + ".tmp"
			if os.WriteFile(tmp, b, 0600) == nil {
				_ = os.Rename(tmp, gameStatsPath())
			}
		}
	}
}
