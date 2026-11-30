package main

import "time"

// A fresh mode is sent immediately; failures retry without waiting for voice or effects.
// A periodic heartbeat prevents the firmware's twenty-second activity lease expiring.
type displayModeSync struct {
	accepted, attempted string
	lastOK, lastTry     time.Time
	failed              bool
}

func (s *displayModeSync) due(now time.Time, packed string) bool {
	if packed != s.attempted {
		return true
	}
	if s.failed {
		return now.Sub(s.lastTry) >= 2*time.Second
	}
	return packed != s.accepted || now.Sub(s.lastOK) >= 5*time.Second
}
func (s *displayModeSync) result(now time.Time, packed string, ok bool) {
	s.attempted, s.lastTry, s.failed = packed, now, !ok
	if ok {
		s.accepted, s.lastOK = packed, now
	}
}
