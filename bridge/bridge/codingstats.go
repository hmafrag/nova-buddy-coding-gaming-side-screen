package main

import (
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

// v1.1 coding statistics, inspired by desk buddies for coding agents: NOVA stays
// quiet while an agent works, speaks only when you are needed or a job ends, and
// shows today's numbers on the coding screen.
//
//	done      jobs that finished (one per agent turn)
//	approved  permission prompts / questions you answered so the agent went on
//	waiting   agents waiting for you right now
//	errors    jobs that failed (API errors, usage limits)
//
// Only states and timestamps are kept, never prompts or agent text.
type codingStats struct {
	mu       sync.Mutex
	Day      string `json:"day"`
	Done     int    `json:"done"`
	Approved int    `json:"approved"`
	Errors   int    `json:"errors"`
	WorkSec  int    `json:"work_sec"`
	live     map[string]*agentLive
	dirty    bool
}

type agentLive struct {
	working, waiting, last time.Time
	permission             bool // waiting on a permission prompt / question tool
	doneAt, errAt          time.Time
	lastDur                int // seconds the last finished job took
}

// statsResult says what NOVA should announce for one event.
type statsResult struct{ needsYou, done, failed bool }

const (
	csReady = iota
	csWorking
	csWaiting
	csDone
	csError
)

func newCodingStats(now time.Time) *codingStats {
	return &codingStats{Day: now.Format("2006-01-02"), live: map[string]*agentLive{}}
}

func (s *codingStats) agent(src string) *agentLive {
	a := s.live[src]
	if a == nil {
		a = &agentLive{}
		s.live[src] = a
	}
	return a
}

// rollover starts a new day at local midnight; jobs in progress keep running.
func (s *codingStats) rollover(now time.Time) {
	if d := now.Format("2006-01-02"); d != s.Day {
		s.Day, s.Done, s.Approved, s.Errors, s.WorkSec, s.dirty = d, 0, 0, 0, 0, true
		for _, a := range s.live {
			if !a.working.IsZero() {
				a.working = now // a job running over midnight counts from 00:00
			}
		}
	}
}

func (s *codingStats) closeJob(a *agentLive, at time.Time) int {
	if a.working.IsZero() {
		return 0
	}
	d := int(at.Sub(a.working) / time.Second)
	if d < 0 {
		d = 0
	}
	if d > 12*3600 {
		d = 12 * 3600
	}
	s.WorkSec += d
	a.working = time.Time{}
	return d
}

// observe records one agent event. begin marks a new user prompt; ask marks a
// question/permission tool; hook marks events from Claude Code hooks (no
// timestamp of their own, so "at" is when the Bridge read them).
func (s *codingStats) observe(src, state string, begin, ask, hook bool, at, now time.Time) statsResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rollover(now)
	if at.IsZero() {
		at = now
	}
	a := s.agent(src)
	a.last = now
	var r statsResult
	switch state {
	case "waiting":
		if a.waiting.IsZero() {
			a.waiting, a.permission = at, hook || ask
			r.needsYou = true
		} else if hook || ask {
			a.permission = true
		}
		if a.working.IsZero() {
			a.working = at
		}
	case "thinking", "coding", "running", "testing":
		if begin || (hook && state == "thinking" && a.waiting.IsZero()) {
			// A new prompt: whatever NOVA waited for was answered by typing.
			a.waiting, a.permission = time.Time{}, false
		} else if !a.waiting.IsZero() && a.permission && at.After(a.waiting) {
			// The agent continued after a permission prompt or question.
			s.Approved++
			s.dirty = true
			a.waiting, a.permission = time.Time{}, false
		}
		if a.working.IsZero() {
			a.working = at
		}
	case "success":
		if !a.doneAt.IsZero() && at.Sub(a.doneAt) < 10*time.Second && at.Sub(a.doneAt) > -10*time.Second {
			break // the same turn reported twice
		}
		s.Done++
		s.dirty = true
		a.doneAt, a.lastDur = at, s.closeJob(a, at)
		a.waiting, a.permission = time.Time{}, false
		r.done = true
	case "error", "warning":
		if !a.errAt.IsZero() && at.Sub(a.errAt) < 30*time.Second && at.Sub(a.errAt) > -30*time.Second {
			break
		}
		s.Errors++
		s.dirty = true
		a.errAt = at
		s.closeJob(a, at)
		a.waiting, a.permission = time.Time{}, false
		r.failed = true
	case "idle":
		s.closeJob(a, at)
		a.waiting, a.permission = time.Time{}, false
	}
	return r
}

// wire is the "home visual codestats D,A,P,E,S,T,G,W" value for NOVA.
func (s *codingStats) wire(now time.Time) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rollover(now)
	waiting, state, secs, agent := 0, csReady, 0, 0
	rank := -1
	ids := map[string]int{"codex": 1, "claude": 2}
	work := s.WorkSec
	for src, a := range s.live {
		// An agent that went silent for 20 minutes is no longer working.
		if !a.working.IsZero() && now.Sub(a.last) > 20*time.Minute {
			s.closeJob(a, a.last)
			a.waiting, a.permission = time.Time{}, false
		}
		if !a.working.IsZero() {
			work += int(now.Sub(a.working) / time.Second)
		}
		st, t, r := csReady, 0, -1
		switch {
		case !a.waiting.IsZero():
			waiting++
			st, t, r = csWaiting, int(now.Sub(a.waiting)/time.Second), 4
		case !a.working.IsZero():
			st, t, r = csWorking, int(now.Sub(a.working)/time.Second), 3
		case !a.errAt.IsZero() && now.Sub(a.errAt) < 60*time.Second && (a.doneAt.IsZero() || a.errAt.After(a.doneAt)):
			st, r = csError, 2
		case !a.doneAt.IsZero() && now.Sub(a.doneAt) < 60*time.Second:
			st, t, r = csDone, a.lastDur, 1
		}
		if r > rank || (r == rank && ids[src] > agent) {
			rank, state, secs, agent = r, st, t, ids[src]
		}
	}
	if state == csReady {
		agent = 0
	}
	return fmt.Sprintf("%d,%d,%d,%d,%d,%d,%d,%d", clampInt(s.Done, 0, 9999), clampInt(s.Approved, 0, 9999),
		clampInt(waiting, 0, 9), clampInt(s.Errors, 0, 9999), state, clampInt(secs, 0, 86399), agent, clampInt(work/60, 0, 1440))
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// save returns the day's counters to persist when they changed.
func (s *codingStats) save() ([]byte, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.dirty {
		return nil, false
	}
	s.dirty = false
	b, _ := json.Marshal(struct {
		Day      string `json:"day"`
		Done     int    `json:"done"`
		Approved int    `json:"approved"`
		Errors   int    `json:"errors"`
		WorkSec  int    `json:"work_sec"`
	}{s.Day, s.Done, s.Approved, s.Errors, s.WorkSec})
	return b, true
}

// load restores today's counters (a Bridge restart keeps the day's statistics).
func (s *codingStats) load(b []byte, now time.Time) {
	var v struct {
		Day      string `json:"day"`
		Done     int    `json:"done"`
		Approved int    `json:"approved"`
		Errors   int    `json:"errors"`
		WorkSec  int    `json:"work_sec"`
	}
	if len(b) > 4096 || json.Unmarshal(b, &v) != nil || v.Day != now.Format("2006-01-02") {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Day = v.Day
	s.Done, s.Approved, s.Errors = clampInt(v.Done, 0, 9999), clampInt(v.Approved, 0, 9999), clampInt(v.Errors, 0, 9999)
	s.WorkSec = clampInt(v.WorkSec, 0, 86400)
}

// codingVoice picks what NOVA says for an agent event: nothing while it works,
// a short fixed sentence when it needs you, finishes or fails.
func codingVoice(c VoiceConfig, src, state string, r statsResult) utterance {
	switch {
	case r.needsYou:
		return voiceAI(c, src, "waiting")
	case r.done:
		return voiceAI(c, src, "success")
	case r.failed && state == "warning":
		return voiceAI(c, src, "warning")
	case r.failed:
		return voiceAI(c, src, "error")
	}
	return utterance{}
}
