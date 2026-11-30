package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

const recoveryRestartCode = 75

// A bounded retry policy: transient failures never cause a tight restart loop.
func recoveryDelay(failures int) time.Duration {
	if failures < 1 {
		failures = 1
	}
	if failures > 5 {
		failures = 5
	}
	return time.Duration(2<<(failures-1)) * time.Second
}

type restartBudget struct{ failures []time.Time }

func (b *restartBudget) allow(now time.Time) bool {
	keep := b.failures[:0]
	for _, t := range b.failures {
		if now.Sub(t) < 10*time.Minute {
			keep = append(keep, t)
		}
	}
	b.failures = keep
	if len(keep) >= 3 {
		return false
	}
	b.failures = append(b.failures, now)
	return true
}

type recoveryPulse struct {
	UI, Serial, Beat int64
	Intent           string
}
type pulseMonitor struct {
	last                           recoveryPulse
	uiAt, serialAt, seenAt, tickAt time.Time
}

func (m *pulseMonitor) check(now time.Time, p recoveryPulse, valid bool) string {
	// Suspend/resume or a starved watchdog is not evidence that Bridge hung.
	if m.tickAt.IsZero() || now.Sub(m.tickAt) > 20*time.Second {
		m.uiAt = now
		m.serialAt = now
		m.seenAt = now
	}
	m.tickAt = now
	if valid {
		if p.Beat != m.last.Beat {
			m.seenAt = now
		}
		if p.UI != m.last.UI {
			m.uiAt = now
		}
		if p.Serial != m.last.Serial {
			m.serialAt = now
		}
		m.last = p
	}
	if now.Sub(m.seenAt) > 45*time.Second {
		return "heartbeat missing"
	}
	if now.Sub(m.uiAt) > 120*time.Second {
		return "UI heartbeat stalled"
	}
	if now.Sub(m.serialAt) > 180*time.Second {
		return "Display worker stalled"
	}
	return ""
}

var recoveryFiles = []string{"voice.json", "microphone.json", "reactions.json", "games.json", "codex-path.txt", "voice-muted", "personality.json", "visuals.json", "memory-v1.json"}

// All snapshots are bounded and staged. Do not copy logs, speech, credentials or binaries.
func snapshotRecovery(root string, now time.Time, memoryEnabled bool) (string, error) {
	dir := filepath.Join(root, "auto-recovery")
	if e := os.MkdirAll(dir, 0700); e != nil {
		return "", e
	}
	stage, e := os.MkdirTemp(dir, ".pending-")
	if e != nil {
		return "", e
	}
	defer os.RemoveAll(stage)
	for _, n := range recoveryFiles {
		if n == "memory-v1.json" && !memoryEnabled {
			continue
		}
		p := filepath.Join(root, n)
		i, e := os.Stat(p)
		if os.IsNotExist(e) {
			continue
		}
		if e != nil {
			return "", e
		}
		if !i.Mode().IsRegular() || i.Size() > 4*1024*1024 {
			return "", fmt.Errorf("invalid snapshot source %s", n)
		}
		b, e := os.ReadFile(p)
		if e != nil {
			return "", e
		}
		if len(b) > 4*1024*1024 {
			return "", fmt.Errorf("snapshot source too large: %s", n)
		}
		if e = os.WriteFile(filepath.Join(stage, n), b, 0600); e != nil {
			return "", e
		}
	}
	dest := filepath.Join(dir, "snapshot-"+now.UTC().Format("20060102-150405.000000000"))
	if e = os.Rename(stage, dest); e != nil {
		return "", e
	}
	entries, e := filepath.Glob(filepath.Join(dir, "snapshot-*"))
	if e != nil {
		return dest, e
	}
	sort.Strings(entries)
	for len(entries) > 7 {
		if e = os.RemoveAll(entries[0]); e != nil {
			return dest, e
		}
		entries = entries[1:]
	}
	return dest, nil
}
func purgeRecoveryMemory(root string) error {
	entries, e := filepath.Glob(filepath.Join(root, "auto-recovery", "snapshot-*", "memory-v1.json"))
	if e != nil {
		return e
	}
	for _, p := range entries {
		if e = os.Remove(p); e != nil && !os.IsNotExist(e) {
			return e
		}
	}
	return nil
}
func readPulse(path string) (recoveryPulse, bool) {
	var p recoveryPulse
	b, e := os.ReadFile(path)
	return pOrDecode(p, b, e)
}
func pOrDecode(p recoveryPulse, b []byte, e error) (recoveryPulse, bool) {
	if e != nil || len(b) > 1024 {
		return p, false
	}
	e = json.Unmarshal(b, &p)
	return p, e == nil && p.UI > 0 && p.Serial > 0 && p.Beat > 0
}

func recoveryAction(code int, intent string) string {
	if intent == "exit" {
		return "stop"
	}
	if code == recoveryRestartCode || intent == "restart" {
		return "restart"
	}
	if code == 0 {
		return "stop"
	}
	return "recover"
}
