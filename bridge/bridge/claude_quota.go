package main

import (
	"encoding/json"
	"time"
)

type claudeWindow struct {
	Used  *float64 `json:"used_percentage"`
	Reset *int64   `json:"resets_at"`
}
type claudeRateLimits struct {
	Five *claudeWindow `json:"five_hour"`
	Week *claudeWindow `json:"seven_day"`
}
type claudeQuotaReport struct {
	Updated time.Time        `json:"updated_at"`
	Rate    claudeRateLimits `json:"rate_limits"`
}

func parseClaudeQuota(data []byte, now time.Time) map[string]quotaReading {
	var r claudeQuotaReport
	out := map[string]quotaReading{}
	// A reading stays valid until its own window resets (as in Claude's usage bar),
	// bounded by the 7-day window length. Usage reported by the extension only grows
	// within a window, so the last reading is the best available, never a guess.
	if len(data) > 16384 || json.Unmarshal(data, &r) != nil || r.Updated.IsZero() || r.Updated.After(now.Add(15*time.Second)) || !now.Before(r.Updated.Add(7*24*time.Hour+time.Hour)) {
		return out
	}
	for key, w := range map[string]*claudeWindow{"5h": r.Rate.Five, "week": r.Rate.Week} {
		if w == nil || w.Reset == nil {
			continue
		}
		reset := time.Unix(*w.Reset, 0)
		if !reset.After(now) || reset.After(now.Add(7*24*time.Hour+time.Minute)) {
			continue
		}
		v, ok := remaining(w.Used)
		if !ok {
			continue
		}
		out[key] = quotaReading{Value: v, Expires: reset, Reset: reset}
	}
	return out
}
func dualQuotaWithClaude(rpc, session *quotaState, c map[string]quotaReading, now time.Time) string {
	a, at := quotaSnapshot(rpc, now)
	b, bt := quotaSnapshot(session, now)
	if !bt.Before(at) {
		for k, v := range b {
			a[k] = v
		}
	}
	return formatQuotaPack(a, c, now)
}

func claudeCallbackStatus(data []byte, now time.Time) string {
	var v struct {
		Updated     time.Time `json:"updated_at"`
		FivePresent bool      `json:"five_hour_present"`
		WeekPresent bool      `json:"seven_day_present"`
		FiveValid   bool      `json:"five_hour_valid"`
		WeekValid   bool      `json:"seven_day_valid"`
		WriteOK     *bool     `json:"quota_write_ok"`
	}
	if len(data) == 0 {
		return "no statusline callback recorded"
	}
	if len(data) > 16384 || json.Unmarshal(data, &v) != nil || v.Updated.IsZero() {
		return "invalid callback status"
	}
	if v.Updated.After(now.Add(15*time.Second)) || now.Sub(v.Updated) > 15*time.Minute {
		return "callback stale"
	}
	if v.WriteOK != nil && !*v.WriteOK {
		return "quota file write failed"
	}
	if !v.FivePresent && !v.WeekPresent {
		return "callback ran; no 5H/Week fields supplied"
	}
	if !v.FiveValid && !v.WeekValid {
		return "callback ran; quota fields invalid or expired"
	}
	if v.FiveValid && v.WeekValid {
		return "callback ran; both windows valid"
	}
	if v.FiveValid {
		return "callback ran; only 5H valid"
	}
	return "callback ran; only Week valid"
}
