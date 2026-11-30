package main

import (
	"testing"
	"time"
)

func TestDualQuotaPack(t *testing.T) {
	now := time.Unix(100000, 0)
	var rpc, session quotaState
	rpc.update(map[string]quotaReading{"5h": {Value: 50, Expires: now.Add(time.Minute), Reset: now.Add(65 * time.Second)}, "week": {Value: 40, Expires: now.Add(time.Minute), Reset: now.Add(3 * 24 * time.Hour)}}, now, "rpc")
	if got := dualQuotaPack(&rpc, &session, now); got != "2,4320,-1,-1" {
		t.Fatal(got)
	}
	session.update(map[string]quotaReading{"5h": {Value: 0, Expires: now.Add(time.Minute), Reset: now.Add(3 * time.Hour)}}, now.Add(time.Second), "session")
	if got := dualQuotaPack(&rpc, &session, now); got != "180,4320,-1,-1" {
		t.Fatal(got)
	}
	if got := dualQuotaPack(&rpc, &session, now.Add(time.Minute)); got != "-1,-1,-1,-1" {
		t.Fatal(got)
	}
}
func TestResetMinutesUnknown(t *testing.T) {
	now := time.Now()
	for _, r := range []time.Time{time.Time{}, now, now.Add(-time.Hour), now.Add(8 * 24 * time.Hour)} {
		if resetMinutes(quotaReading{Value: 0, Expires: now.Add(time.Hour), Reset: r}, now) != -1 {
			t.Fatal(r)
		}
	}
}
