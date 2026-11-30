package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestMemoryPersistAndClear(t *testing.T) {
	p := filepath.Join(t.TempDir(), "memory.json")
	m := openMemory(p)
	now := time.Now()
	if e := m.configure(true, "Counter-Strike"); e != nil {
		t.Fatal(e)
	}
	m.count("command", true)
	m.count("command", false)
	m.count("spontaneous", false)
	m.observe(now, "gaming", "Counter-Strike")
	m.observe(now.Add(10*time.Second), "gaming", "Counter-Strike")
	if e := m.flush(); e != nil {
		t.Fatal(e)
	}
	m = openMemory(p)
	if m.data.Commands != 2 || m.data.Conversations != 1 || m.data.Spontaneous != 1 || m.data.GameSessions != 1 || m.data.Favorite != "Counter-Strike" {
		t.Fatalf("%+v", m.data)
	}
	if e := m.clear(); e != nil {
		t.Fatal(e)
	}
	m = openMemory(p)
	if m.data.Enabled || m.data.Commands != 0 || m.data.Favorite != "" || len(m.data.Days) != 0 {
		t.Fatal(m.data)
	}
}
func TestMemoryCorruptionPreserved(t *testing.T) {
	p := filepath.Join(t.TempDir(), "memory.json")
	bad := []byte(`{"broken":`)
	os.WriteFile(p, bad, 0600)
	m := openMemory(p)
	if m.data.Enabled || m.problem == "" || m.configure(true, "") == nil {
		t.Fatal("corrupt accepted")
	}
	m.count("command", true)
	if m.flush() == nil {
		t.Fatal("expected error")
	}
	b, _ := os.ReadFile(p)
	if string(b) != string(bad) {
		t.Fatal("overwrote corrupt file")
	}
	if e := m.clear(); e != nil {
		t.Fatal(e)
	}
}
func TestMemoryActivityGap(t *testing.T) {
	m := openMemory(filepath.Join(t.TempDir(), "mem.json"))
	n := time.Now().Truncate(time.Second)
	m.observe(n, "gaming", "Game")
	m.observe(n.Add(10*time.Second), "gaming", "Game")
	m.observe(n.Add(time.Hour), "gaming", "Game")
	m.observe(n.Add(time.Hour+10*time.Second), "gaming", "Game")
	m.disconnect()
	m.observe(n.Add(time.Hour+15*time.Second), "gaming", "Game")
	var total int64
	for _, v := range m.data.Days {
		total += v.Games["Game"]
	}
	if total != 20 || m.data.GameSessions != 3 {
		t.Fatalf("time %d sessions %d", total, m.data.GameSessions)
	}
}
func TestMemoryDisabled(t *testing.T) {
	m := openMemory(filepath.Join(t.TempDir(), "mem.json"))
	if e := m.configure(false, ""); e != nil {
		t.Fatal(e)
	}
	m.count("command", true)
	m.observe(time.Now(), "gaming", "Game")
	if m.data.Commands != 0 || m.data.GameSessions != 0 || !strings.Contains(m.answer("memory_stats", time.Now()), "off") {
		t.Fatal(m.data)
	}
}
func TestMemoryMidnightAndYesterday(t *testing.T) {
	m := openMemory(filepath.Join(t.TempDir(), "mem.json"))
	n := time.Date(2026, 11, 26, 23, 59, 55, 0, time.Local)
	m.observe(n, "gaming", "Game")
	m.observe(n.Add(10*time.Second), "gaming", "Game")
	if m.data.Days["2026-11-26"].Games["Game"] != 5 || m.data.Days["2026-11-27"].Games["Game"] != 5 {
		t.Fatal(m.data.Days)
	}
	if !strings.Contains(m.answer("memory_yesterday", n.Add(10*time.Second)), "Game") {
		t.Fatal("yesterday lost")
	}
}
func TestMemoryContext(t *testing.T) {
	cases := []struct {
		s, prev, want string
		armed         bool
	}{{"another one", "joke", "joke", true}, {"one more", "funfact", "funfact", true}, {"and the CPU", "gpu", "cpu", true}, {"what about now", "gpu", "gpu", true}, {"and yesterday", "memory_today", "memory_yesterday", true}, {"and yesterday", "", "", true}, {"another one", "joke", "", false}, {"hey nova what did i play yesterday", "", "memory_yesterday", false}, {"what is my favorite game", "", "memory_favorite", true}, {"delete memory", "", "", true}, {"do not tell me another", "joke", "", true}, {"what did i play yesterday", "", "", false}}
	for _, c := range cases {
		got, _ := contextIntent(c.s, c.armed, c.prev)
		if got != c.want {
			t.Errorf("%q: %q != %q", c.s, got, c.want)
		}
	}
}
func TestMemoryRetention(t *testing.T) {
	m := openMemory(filepath.Join(t.TempDir(), "mem.json"))
	n := time.Now()
	m.data.Days[n.AddDate(0, 0, -30).Format("2006-01-02")] = &memoryDay{Games: map[string]int64{}}
	m.data.Days[n.AddDate(0, 0, -29).Format("2006-01-02")] = &memoryDay{Games: map[string]int64{}}
	m.observe(n, "desktop", "")
	if len(m.data.Days) != 1 {
		t.Fatal(m.data.Days)
	}
}
func TestMemoryConcurrent(t *testing.T) {
	m := openMemory(filepath.Join(t.TempDir(), "mem.json"))
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				m.count("command", true)
				m.status(time.Now())
				m.answer("memory_stats", time.Now())
			}
		}()
	}
	wg.Wait()
	if m.data.Commands != 100 || m.data.Conversations != 100 {
		t.Fatal(m.data)
	}
	if !strings.Contains(m.familiarGreeting(), "100") {
		t.Fatal("greeting missing")
	}
}
