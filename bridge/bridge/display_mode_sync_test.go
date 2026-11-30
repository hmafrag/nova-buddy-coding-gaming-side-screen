package main

import (
	"testing"
	"time"
)

func TestDisplayModePriority(t *testing.T) {
	now := time.Unix(100, 0)
	var s displayModeSync
	if !s.due(now, "0,0") {
		t.Fatal("initial idle")
	}
	s.result(now, "0,0", true)
	if s.due(now.Add(time.Second), "0,0") {
		t.Fatal("unnecessary repeat")
	}
	if !s.due(now.Add(time.Second), "2,0") {
		t.Fatal("coding transition delayed")
	}
	s.result(now, "2,0", false)
	if s.due(now.Add(time.Second), "2,0") {
		t.Fatal("retry too soon")
	}
	if !s.due(now.Add(2*time.Second), "2,0") {
		t.Fatal("no retry")
	}
	if !s.due(now, "1,0") {
		t.Fatal("game should supersede failed coding")
	}
	s.result(now, "1,0", true)
	if !s.due(now.Add(5*time.Second), "1,0") {
		t.Fatal("no heartbeat")
	}
	if !s.due(now, "0,0") {
		t.Fatal("idle transition delayed")
	}
}
