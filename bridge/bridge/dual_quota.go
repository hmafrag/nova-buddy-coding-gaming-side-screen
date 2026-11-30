package main

import (
	"fmt"
	"time"
)

// Countdown from the same validated reading used for percentage; no guessed resets.
func resetMinutes(v quotaReading, now time.Time) int {
	if v.Value < 0 || !now.Before(v.Expires) || !now.Before(v.Reset) {
		return -1
	}
	d := v.Reset.Sub(now)
	if d > 7*24*time.Hour {
		return -1
	}
	return int((d + time.Minute - 1) / time.Minute)
}
func quotaSnapshot(s *quotaState, now time.Time) (map[string]quotaReading, time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]quotaReading)
	for _, key := range []string{"5h", "week"} {
		if v, ok := s.values[key]; ok && now.Before(v.Expires) {
			out[key] = v
		}
	}
	return out, s.last
}
func dualQuotaPack(rpc, session *quotaState, now time.Time) string {
	a, at := quotaSnapshot(rpc, now)
	b, bt := quotaSnapshot(session, now)
	if !bt.Before(at) {
		for k, v := range b {
			a[k] = v
		}
	}
	// Missing readings have zero Expires; Claude reset integration is not yet available.
	return formatQuotaPack(a, nil, now)
}
func formatQuotaPack(a, c map[string]quotaReading, now time.Time) string {
	return fmt.Sprintf("%d,%d,%d,%d", resetMinutes(a["5h"], now), resetMinutes(a["week"], now), resetMinutes(c["5h"], now), resetMinutes(c["week"], now))
}
