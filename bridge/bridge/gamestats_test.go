package main

import (
	"testing"
	"time"
)

func TestGameStatsSession(t *testing.T) {
	t0 := time.Date(2026, 12, 4, 20, 0, 0, 0, time.Local)
	g := newGameStats(t0)
	if _, ok := g.wire(t0); ok {
		t.Fatal("no game: nothing to send")
	}
	start := t0.Add(-10 * time.Second)
	for i := 0; i <= 60; i++ {
		fps, temp := 100+i%3, 60+i/10
		g.observe("ARC Raiders", start, fps, temp, t0.Add(time.Duration(i)*time.Second))
	}
	w, ok := g.wire(t0.Add(60 * time.Second))
	if !ok || w != "70,1,101,66,ARC_Raiders" {
		t.Fatalf("wire %q", w)
	}
	// A pause longer than 15 s (PC asleep) is not play time.
	g.observe("ARC Raiders", start, -1, -1, t0.Add(10*time.Minute))
	if w, _ := g.wire(t0.Add(10 * time.Minute)); w != "610,1,101,66,ARC_Raiders" {
		t.Fatalf("after gap %q", w)
	}
	// New session: averages reset, today's time keeps adding up.
	s2 := t0.Add(20 * time.Minute)
	for i := 0; i <= 120; i++ {
		g.observe("Counter-Strike 2", s2, 300, -1, s2.Add(time.Duration(i)*time.Second))
	}
	if w, _ := g.wire(s2.Add(120 * time.Second)); w != "120,3,300,-1,Counter-Strike_2" {
		t.Fatalf("second session %q", w)
	}
	g.observe("", time.Time{}, -1, -1, s2.Add(3*time.Minute))
	if _, ok := g.wire(s2.Add(3 * time.Minute)); ok {
		t.Fatal("game ended")
	}
	b, ok := g.save()
	if !ok {
		t.Fatal("not saved")
	}
	r := newGameStats(s2)
	r.load(b, s2)
	if r.played != 3*time.Minute {
		t.Fatalf("load %v", r.played)
	}
	r2 := newGameStats(s2.AddDate(0, 0, 1))
	r2.load(b, s2.AddDate(0, 0, 1))
	if r2.played != 0 {
		t.Fatal("yesterday loaded")
	}
}

func TestGameWireName(t *testing.T) {
	for in, want := range map[string]string{
		"ARC Raiders":                     "ARC_Raiders",
		"Tom Clancy's Rainbow Six® Siege": "Tom_Clancys_Rainbow_Six_Sieg",
		"Rock & Stone":                    "Rock_+_Stone",
		"  Hær  og  Flåde ":               "Haer_og_Flaade",
		"$(rm -rf);":                      "rm_-rf",
		"":                                "",
	} {
		if got := gameWireName(in); got != want {
			t.Fatalf("%q -> %q want %q", in, got, want)
		}
	}
}

func TestDaySumWire(t *testing.T) {
	if got := daySumWire("5,3,0,0,1,134,2,80", 31_700_000, 160); got != "5,80,31700,160" {
		t.Fatalf("daysum %s", got)
	}
	if got := daySumWire("", 0, 5000); got != "0,0,0,1440" {
		t.Fatalf("daysum fallback %s", got)
	}
}
