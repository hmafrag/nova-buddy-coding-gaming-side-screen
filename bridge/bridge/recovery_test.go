package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRecoveryBackoff(t *testing.T) {
	for i, w := range []time.Duration{2, 4, 8, 16, 32, 32, 32} {
		if got := recoveryDelay(i + 1); got != w*time.Second {
			t.Fatalf("%d: %v", i, got)
		}
	}
}
func TestRecoveryBudget(t *testing.T) {
	var b restartBudget
	now := time.Now()
	for i := 0; i < 3; i++ {
		if !b.allow(now.Add(time.Duration(i) * time.Second)) {
			t.Fatal("too early")
		}
	}
	if b.allow(now.Add(time.Minute)) {
		t.Fatal("restart loop")
	}
	if !b.allow(now.Add(11 * time.Minute)) {
		t.Fatal("budget not reset")
	}
}
func TestRecoveryPulseUI(t *testing.T) {
	var m pulseMonitor
	now := time.Now()
	for i := 0; i <= 26; i++ {
		p := recoveryPulse{UI: 1, Serial: int64(i + 1), Beat: int64(i + 1)}
		r := m.check(now.Add(time.Duration(i)*5*time.Second), p, true)
		if i < 25 && r != "" {
			t.Fatal(r)
		}
		if i >= 25 && r != "UI heartbeat stalled" {
			t.Fatal(r)
		}
	}
}
func TestRecoveryPulseSerial(t *testing.T) {
	var m pulseMonitor
	now := time.Now()
	for i := 0; i <= 38; i++ {
		p := recoveryPulse{UI: int64(i + 1), Serial: 1, Beat: int64(i + 1)}
		r := m.check(now.Add(time.Duration(i)*5*time.Second), p, true)
		if i < 37 && r != "" {
			t.Fatal(r)
		}
		if i >= 37 && r != "Display worker stalled" {
			t.Fatal(r)
		}
	}
}
func TestRecoveryPulseMissingAndSuspend(t *testing.T) {
	var m pulseMonitor
	now := time.Now()
	p := recoveryPulse{UI: 1, Serial: 1, Beat: 1}
	m.check(now, p, true)
	for i := 1; i <= 10; i++ {
		r := m.check(now.Add(time.Duration(i)*5*time.Second), p, true)
		if i == 10 && r != "heartbeat missing" {
			t.Fatal(r)
		}
	}
	if r := m.check(now.Add(time.Hour), p, true); r != "" {
		t.Fatal("resume false positive", r)
	}
}
func TestRecoverySnapshots(t *testing.T) {
	root := t.TempDir()
	for _, n := range []string{"voice.json", "visuals.json", "memory-v1.json", "bridge.log"} {
		if e := os.WriteFile(filepath.Join(root, n), []byte(n), 0600); e != nil {
			t.Fatal(e)
		}
	}
	now := time.Now()
	for i := 0; i < 9; i++ {
		p, e := snapshotRecovery(root, now.Add(time.Duration(i)*time.Second), i != 8)
		if e != nil {
			t.Fatal(e)
		}
		for _, n := range []string{"voice.json", "visuals.json"} {
			if b, e := os.ReadFile(filepath.Join(p, n)); e != nil || string(b) != n {
				t.Fatal(n, e)
			}
		}
		if _, e = os.Stat(filepath.Join(p, "bridge.log")); !os.IsNotExist(e) {
			t.Fatal("logs copied")
		}
		if i == 8 {
			if _, e = os.Stat(filepath.Join(p, "memory-v1.json")); !os.IsNotExist(e) {
				t.Fatal("disabled memory copied")
			}
		}
	}
	matches, _ := filepath.Glob(filepath.Join(root, "auto-recovery", "snapshot-*"))
	if len(matches) != 7 {
		t.Fatal(len(matches))
	}
	if e := purgeRecoveryMemory(root); e != nil {
		t.Fatal(e)
	}
	for _, p := range matches {
		if _, e := os.Stat(filepath.Join(p, "memory-v1.json")); !os.IsNotExist(e) {
			t.Fatal("memory retained")
		}
	}
}
func TestRecoverySnapshotFailure(t *testing.T) {
	root := t.TempDir()
	if e := os.Mkdir(filepath.Join(root, "voice.json"), 0700); e != nil {
		t.Fatal(e)
	}
	if _, e := snapshotRecovery(root, time.Now(), true); e == nil {
		t.Fatal("directory accepted")
	}
	m, _ := filepath.Glob(filepath.Join(root, "auto-recovery", "*"))
	if len(m) != 0 {
		t.Fatal(m)
	}
}
func TestRecoveryPulseDecode(t *testing.T) {
	p := filepath.Join(t.TempDir(), "pulse")
	if _, ok := readPulse(p); ok {
		t.Fatal("missing accepted")
	}
	os.WriteFile(p, []byte(`{"UI":5,"Serial":7,"Beat":9,"Intent":"exit"}`), 0600)
	v, ok := readPulse(p)
	if !ok || v.UI != 5 || v.Serial != 7 || v.Intent != "exit" {
		t.Fatal(v, ok)
	}
}
func TestRecoveryAction(t *testing.T) {
	for _, c := range []struct {
		code         int
		intent, want string
	}{{0, "", "stop"}, {1, "exit", "stop"}, {75, "", "restart"}, {1, "restart", "restart"}, {1, "", "recover"}, {-1, "", "recover"}} {
		if got := recoveryAction(c.code, c.intent); got != c.want {
			t.Fatal(c, got)
		}
	}
}
