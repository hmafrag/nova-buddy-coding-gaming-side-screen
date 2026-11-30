//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var personalityPath = filepath.Join(root, "personality.json")
var personality = newPersonality(personalityDefaults())
var personalityLoadInfo = "Defaults"
var personalityInfoMu sync.Mutex

func initPersonality() {
	b, e := os.ReadFile(personalityPath)
	if os.IsNotExist(e) {
		return
	}
	if e == nil {
		var c personalityConfig
		c, e = parsePersonality(b)
		if e == nil {
			personality = newPersonality(c)
			personalityLoadInfo = "Settings loaded"
			return
		}
	}
	personalityLoadInfo = "Invalid personality settings retained: " + e.Error()
}
func applyPersonalityConfig(c personalityConfig) {
	personality.applyConfig(c)
	personalityInfoMu.Lock()
	personalityLoadInfo = "Settings applied"
	personalityInfoMu.Unlock()
}
func personalityStatus() string {
	personalityInfoMu.Lock()
	info := personalityLoadInfo
	personalityInfoMu.Unlock()
	c, m, r := personality.snapshot(time.Now())
	return fmt.Sprintf("Mood: %s (%s)\nPersonality: talk %d, humor %d, sarcasm %d, energy %d, initiative %d\n%s\nAutonomous speech: %s\nDisplay emotion: %s", m, r, c.Talk, c.Humor, c.Sarcasm, c.Energy, c.Initiative, info, autonomousStatus(), getEmotionInfo())
}
