// Package main is NOVA's Claude Code process wrapper for the VS Code extension
// (setting claudeCode.claudeProcessWrapper). It runs the real Claude binary with
// stdin/stdout/stderr passed through unchanged and observes only the
// rate_limit_event messages Claude Code already sends to the extension. Only the
// numeric utilization and reset time of each window are stored. Prompts, tool
// data, transcripts and credentials are never read or written by this program.
package main

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"time"
)

// quotaWindow mirrors the statusline-compatible file the Bridge already reads.
type quotaWindow struct {
	Used  float64 `json:"used_percentage"`
	Reset int64   `json:"resets_at"`
}
type quotaFile struct {
	Updated time.Time               `json:"updated_at"`
	Source  string                  `json:"source,omitempty"`
	Rate    map[string]*quotaWindow `json:"rate_limits"`
}

// Windows the NOVA display shows. Others (overage, model scoped) are ignored.
var trackedWindows = []string{"five_hour", "seven_day"}

type rawWindow struct {
	Utilization *float64 `json:"utilization"`
	ResetsAt    *float64 `json:"resetsAt"`
}
type rateEvent struct {
	Type string `json:"type"`
	Info struct {
		Unified       map[string]json.RawMessage `json:"unifiedWindows"`
		RateLimitType string                     `json:"rateLimitType"`
		Utilization   *float64                   `json:"utilization"`
		ResetsAt      *float64                   `json:"resetsAt"`
	} `json:"rate_limit_info"`
}

// normalize converts the extension's 0..1 utilization into 0..100 percent and
// a seconds/milliseconds epoch into seconds. Invalid values are rejected.
func normalize(u, r *float64, now time.Time) (*quotaWindow, bool) {
	if u == nil || r == nil || math.IsNaN(*u) || math.IsInf(*u, 0) || math.IsNaN(*r) || math.IsInf(*r, 0) {
		return nil, false
	}
	pct := *u
	if pct >= 0 && pct <= 1 {
		pct *= 100
	}
	if pct < 0 || pct > 100 {
		return nil, false
	}
	reset := *r
	if reset > 1e12 {
		reset /= 1000
	}
	rs := int64(reset)
	if rs <= now.Unix() || rs > now.Add(7*24*time.Hour+time.Hour).Unix() {
		return nil, false
	}
	return &quotaWindow{Used: math.Round(pct*10) / 10, Reset: rs}, true
}

// parseEvent returns window updates from one stream-json line. A nil value
// means the window was explicitly cleared (null). ok=false: not a usable event.
func parseEvent(line []byte, now time.Time) (map[string]*quotaWindow, bool) {
	if !bytes.Contains(line, []byte(`"rate_limit_event"`)) {
		return nil, false
	}
	var ev rateEvent
	if json.Unmarshal(line, &ev) != nil || ev.Type != "rate_limit_event" {
		return nil, false
	}
	out := map[string]*quotaWindow{}
	for _, k := range trackedWindows {
		raw, present := ev.Info.Unified[k]
		if !present {
			continue
		}
		if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			out[k] = nil
			continue
		}
		var w rawWindow
		if json.Unmarshal(raw, &w) != nil {
			continue
		}
		if v, ok := normalize(w.Utilization, w.ResetsAt, now); ok {
			out[k] = v
		}
	}
	// Older form: a single window described at top level.
	if len(out) == 0 && (ev.Info.RateLimitType == "five_hour" || ev.Info.RateLimitType == "seven_day") {
		if v, ok := normalize(ev.Info.Utilization, ev.Info.ResetsAt, now); ok {
			out[ev.Info.RateLimitType] = v
		}
	}
	return out, len(out) > 0
}

// merge applies updates onto the previous file, dropping windows whose reset passed.
func merge(prev *quotaFile, upd map[string]*quotaWindow, now time.Time) quotaFile {
	next := quotaFile{Updated: now.UTC(), Source: "vscode-extension", Rate: map[string]*quotaWindow{}}
	if prev != nil {
		for k, v := range prev.Rate {
			if v != nil && v.Reset > now.Unix() {
				next.Rate[k] = v
			}
		}
	}
	for k, v := range upd {
		if v == nil {
			delete(next.Rate, k)
		} else {
			next.Rate[k] = v
		}
	}
	return next
}

func readQuota(path string) *quotaFile {
	b, e := os.ReadFile(path)
	if e != nil || len(b) > 16384 {
		return nil
	}
	var q quotaFile
	if json.Unmarshal(b, &q) != nil {
		return nil
	}
	return &q
}

func writeAtomic(dir, name string, v any) error {
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(dir, "nova-tmp-")
	if e != nil {
		return e
	}
	p := f.Name()
	defer os.Remove(p)
	e = json.NewEncoder(f).Encode(v)
	if ce := f.Close(); e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	return os.Rename(p, filepath.Join(dir, name))
}

// lineTap receives a copy of stdout and extracts complete lines. It never
// blocks or alters the stream; overlong lines (tool output) are skipped.
type lineTap struct {
	buf      []byte
	skipping bool
	onLine   func([]byte)
}

const maxLine = 256 * 1024

func (t *lineTap) Write(p []byte) {
	for len(p) > 0 {
		i := bytes.IndexByte(p, '\n')
		if i < 0 {
			if !t.skipping {
				if len(t.buf)+len(p) > maxLine {
					t.buf, t.skipping = t.buf[:0], true
				} else {
					t.buf = append(t.buf, p...)
				}
			}
			return
		}
		if !t.skipping && len(t.buf)+i <= maxLine {
			line := append(t.buf, p[:i]...)
			t.onLine(line)
		}
		t.buf, t.skipping = t.buf[:0], false
		p = p[i+1:]
	}
}
