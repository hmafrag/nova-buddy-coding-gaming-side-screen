package main

import "time"

// Only the serial worker owns this state. Refresh before firmware's 45s expiry.
type moodSync struct {
	last  string
	sent  time.Time
	retry time.Time
}

func moodCommand(mood string) (wireCommand, bool) {
	switch mood {
	case "happy", "excited", "playful", "sad", "tired", "bored", "annoyed", "focused", "concerned":
		return wireCommand{"home mood " + mood, "NOVA MOOD: " + mood}, true
	}
	return wireCommand{}, false
}
func (s *moodSync) due(now time.Time, mood string) (wireCommand, bool) {
	if now.Before(s.retry) || (s.last == mood && now.Sub(s.sent) < 15*time.Second) {
		return wireCommand{}, false
	}
	return moodCommand(mood)
}
func (s *moodSync) result(now time.Time, mood string, ok bool) {
	if ok {
		s.last = mood
		s.sent = now
		s.retry = time.Time{}
	} else {
		s.retry = now.Add(10 * time.Second)
	}
}
