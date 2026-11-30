package main

import (
	"testing"
	"time"
)

func TestMoodWire(t *testing.T) {
	for _, m := range []string{"happy", "excited", "playful", "sad", "tired", "bored", "annoyed", "focused", "concerned"} {
		w, ok := moodCommand(m)
		if !ok || w.text != "home mood "+m || w.ack != "NOVA MOOD: "+m {
			t.Fatal(m, w)
		}
	}
	if _, ok := moodCommand("happy\nother"); ok {
		t.Fatal("invalid mood")
	}
}
func TestMoodRefresh(t *testing.T) {
	now := time.Unix(100, 0)
	s := moodSync{}
	if _, ok := s.due(now, "happy"); !ok {
		t.Fatal("initial")
	}
	s.result(now, "happy", true)
	if _, ok := s.due(now.Add(time.Second), "happy"); ok {
		t.Fatal("duplicate")
	}
	if _, ok := s.due(now.Add(time.Second), "sad"); !ok {
		t.Fatal("change")
	}
	if _, ok := s.due(now.Add(15*time.Second), "happy"); !ok {
		t.Fatal("refresh")
	}
	s.result(now, "sad", false)
	if _, ok := s.due(now.Add(time.Second), "sad"); ok {
		t.Fatal("retry flood")
	}
	if _, ok := s.due(now.Add(10*time.Second), "sad"); !ok {
		t.Fatal("retry")
	}
}
