//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

var reactionMu sync.Mutex
var appliedReactions atomic.Pointer[ReactionConfig]
var reactionInfo = "Starting"
var reactionConfigPath = filepath.Join(root, "reactions.json")

func loadReactions() (ReactionConfig, string) {
	c := defaults()
	b, e := os.ReadFile(reactionConfigPath)
	if os.IsNotExist(e) {
		b, _ = json.MarshalIndent(c, "", "  ")
		if e = os.WriteFile(reactionConfigPath, append(b, '\n'), 0600); e != nil {
			c.Enabled = false
			return c, "Cannot create settings: " + e.Error()
		}
		return c, "Default settings"
	}
	if e != nil {
		c.Enabled = false
		return c, "Cannot read settings: " + e.Error()
	}
	if len(b) > 65536 {
		c.Enabled = false
		return c, "Settings too large; automatic reactions disabled"
	}
	c, e = parseReactionConfig(b)
	if e != nil {
		c.Enabled = false
		return c, "Invalid settings; automatic reactions disabled: " + e.Error()
	}
	return c, "Settings loaded"
}
func setReactionInfo(s string) { reactionMu.Lock(); reactionInfo = s; reactionMu.Unlock() }
func reactionStatus() string {
	reactionMu.Lock()
	defer reactionMu.Unlock()
	return reactionInfo + "\nSettings: " + reactionConfigPath + "\nEdit in NOVA Settings."
}
func windowsIdle() (time.Duration, bool) {
	var v struct{ Size, Tick uint32 }
	v.Size = 8
	ok, _, _ := call(u, "GetLastInputInfo", uintptr(unsafe.Pointer(&v)))
	if ok == 0 {
		return 0, false
	}
	tick, _, _ := call(k, "GetTickCount")
	return time.Duration(uint32(tick)-v.Tick) * time.Millisecond, true
}
func reactionInput(cpu, gpu int) reactionSample {
	_, game := activeGame()
	idle, known := windowsIdle()
	fps := gameFPS()
	// Avoid reusing a previous game's FPS during a foreground switch.
	gamingMu.Lock()
	_, foreground := foregroundGame()
	if foreground != game || game == "" || gamingInfo != fmt.Sprintf("Gaming: %s | %d presented FPS", game, fps) {
		fps = -1
	}
	gamingMu.Unlock()
	return reactionSample{cpu, gpu, fps, game, idle, known}
}
