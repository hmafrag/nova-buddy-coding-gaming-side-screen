package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"sync"
	"time"
)

type Window struct {
	Used    *float64 `json:"usedPercent"`
	Minutes *int     `json:"windowDurationMins"`
	Reset   *int64   `json:"resetsAt"`
}
type Limits struct {
	ID        string  `json:"limitId"`
	Primary   *Window `json:"primary"`
	Secondary *Window `json:"secondary"`
}
type Result struct {
	Limits *Limits            `json:"rateLimits"`
	ByID   map[string]*Limits `json:"rateLimitsByLimitId"`
}
type Reply struct {
	ID     *int            `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  json.RawMessage `json:"error"`
}

func remaining(u *float64) (int, bool) {
	if u == nil || math.IsNaN(*u) || math.IsInf(*u, 0) || *u < 0 || *u > 100 {
		return 0, false
	}
	return int(math.Floor(100 - *u)), true
}
func usableReset(r *int64, now time.Time) bool { return r == nil || *r > now.Unix() }
func codexValues(r Result, now time.Time) map[string]int {
	out := map[string]int{}
	l := r.ByID["codex"]
	if l == nil {
		l = r.Limits
	}
	if l == nil || (l.ID != "" && l.ID != "codex") {
		return out
	}
	for _, w := range []*Window{l.Primary, l.Secondary} {
		if w == nil || w.Minutes == nil || !usableReset(w.Reset, now) {
			continue
		}
		v, ok := remaining(w.Used)
		if !ok {
			continue
		}
		switch *w.Minutes {
		case 300:
			out["5h"] = v
		case 10080:
			out["week"] = v
		}
	}
	return out
}
func rpc(in io.Writer, out io.Reader) (Result, error) {
	enc := json.NewEncoder(in)
	scan := bufio.NewScanner(out)
	scan.Buffer(make([]byte, 4096), 4*1024*1024)
	send := func(m map[string]any) error { return enc.Encode(m) }
	wait := func(id int) (json.RawMessage, error) {
		for scan.Scan() {
			var r Reply
			if json.Unmarshal(scan.Bytes(), &r) != nil || r.ID == nil || *r.ID != id {
				continue
			}
			if len(r.Error) > 0 && string(r.Error) != "null" {
				return nil, fmt.Errorf("app-server rejected request %d (check sign-in/version)", id)
			}
			if len(r.Result) == 0 {
				return nil, errors.New("no result")
			}
			return r.Result, nil
		}
		return nil, errors.New("app-server response ended")
	}
	if e := send(map[string]any{"method": "initialize", "id": 1, "params": map[string]any{"clientInfo": map[string]string{"name": "nova_usage", "title": "NOVA Usage", "version": "0.1.0"}}}); e != nil {
		return Result{}, e
	}
	if _, e := wait(1); e != nil {
		return Result{}, e
	}
	if e := send(map[string]any{"method": "initialized", "params": map[string]any{}}); e != nil {
		return Result{}, e
	}
	if e := send(map[string]any{"method": "account/rateLimits/read", "id": 2}); e != nil {
		return Result{}, e
	}
	b, e := wait(2)
	if e != nil {
		return Result{}, e
	}
	var r Result
	e = json.Unmarshal(b, &r)
	return r, e
}

// A reading is valid only within its provider window and local freshness limit.
type quotaReading struct {
	Value   int
	Expires time.Time
	Reset   time.Time
}

func quotaReadings(r Result, now time.Time) map[string]quotaReading {
	out := map[string]quotaReading{}
	l := r.ByID["codex"]
	if l == nil {
		l = r.Limits
	}
	if l == nil || (l.ID != "" && l.ID != "codex") {
		return out
	}
	for _, w := range []*Window{l.Primary, l.Secondary} {
		if w == nil || w.Minutes == nil || !usableReset(w.Reset, now) {
			continue
		}
		v, ok := remaining(w.Used)
		if !ok {
			continue
		}
		key := ""
		switch *w.Minutes {
		case 300:
			key = "5h"
		case 10080:
			key = "week"
		}
		if key == "" {
			continue
		}
		expires := now.Add(15 * time.Minute)
		if w.Reset != nil && time.Unix(*w.Reset, 0).Before(expires) {
			expires = time.Unix(*w.Reset, 0)
		}
		var reset time.Time
		if w.Reset != nil {
			reset = time.Unix(*w.Reset, 0)
		}
		out[key] = quotaReading{Value: v, Expires: expires, Reset: reset}
	}
	return out
}

type quotaState struct {
	mu     sync.Mutex
	values map[string]quotaReading
	last   time.Time
	info   string
}

func (s *quotaState) update(v map[string]quotaReading, now time.Time, info string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.values = v
	s.last = now
	s.info = info
}
func (s *quotaState) failure(info string) { s.mu.Lock(); defer s.mu.Unlock(); s.info = info }
func (s *quotaState) read(now time.Time) (int, int, string, time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	get := func(k string) int {
		v, ok := s.values[k]
		if !ok || !now.Before(v.Expires) {
			return -1
		}
		return v.Value
	}
	return get("5h"), get("week"), s.info, s.last
}
func quotaText(v int) string {
	if v < 0 {
		return "--"
	}
	return fmt.Sprintf("%d%%", v)
}
