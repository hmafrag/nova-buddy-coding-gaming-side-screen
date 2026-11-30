// NOVA Claude Code adapter. Only public quota numbers and permission notifications
// leave this process. No credentials, transcripts, prompts or tool input are stored.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"time"
)

type window struct {
	Used  *float64 `json:"used_percentage"`
	Reset *int64   `json:"resets_at"`
}
type rate struct {
	Five *window `json:"five_hour,omitempty"`
	Week *window `json:"seven_day,omitempty"`
}
type input struct {
	Rate         rate   `json:"rate_limits"`
	Event        string `json:"hook_event_name"`
	Notification string `json:"notification_type"`
}
type report struct {
	Updated time.Time `json:"updated_at"`
	Rate    rate      `json:"rate_limits"`
}

func validWindow(w *window, now time.Time) *window {
	if w == nil || w.Used == nil || w.Reset == nil || math.IsNaN(*w.Used) || math.IsInf(*w.Used, 0) || *w.Used < 0 || *w.Used > 100 || *w.Reset <= now.Unix() || *w.Reset > now.Add(7*24*time.Hour+time.Minute).Unix() {
		return nil
	}
	return w
}
func writeJSON(dir, name string, v any) error {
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
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(p, filepath.Join(dir, name))
}
func remaining(w *window) string {
	if w == nil {
		return "--"
	}
	return fmt.Sprintf("%d%%", int(math.Floor(100-*w.Used)))
}
func main() {
	if len(os.Args) != 2 {
		return
	}
	b, e := io.ReadAll(io.LimitReader(os.Stdin, 1024*1024+1))
	if e != nil || len(b) > 1024*1024 {
		return
	}
	var in input
	if json.Unmarshal(b, &in) != nil {
		return
	}
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		return
	}
	root := filepath.Join(local, "NOVA Bridge")
	now := time.Now()
	switch os.Args[1] {
	case "statusline":
		r := rate{validWindow(in.Rate.Five, now), validWindow(in.Rate.Week, now)}
		ok := true
		if r.Five != nil || r.Week != nil {
			ok = writeJSON(root, "claude-quota.json", report{now.UTC(), r}) == nil
		}
		if e := writeJSON(root, "claude-adapter-status.json", struct {
			Updated     time.Time `json:"updated_at"`
			FivePresent bool      `json:"five_hour_present"`
			WeekPresent bool      `json:"seven_day_present"`
			FiveValid   bool      `json:"five_hour_valid"`
			WeekValid   bool      `json:"seven_day_valid"`
			WriteOK     bool      `json:"quota_write_ok"`
		}{now.UTC(), in.Rate.Five != nil, in.Rate.Week != nil, r.Five != nil, r.Week != nil, ok}); e != nil {
			fmt.Println("NOVA callback status write unavailable")
			return
		}
		if !ok {
			fmt.Println("NOVA quota write unavailable")
			return
		}

		fmt.Printf("NOVA Claude remaining 5H %s | Week %s\n", remaining(r.Five), remaining(r.Week))
	case "permission":
		if in.Event == "Notification" && in.Notification == "permission_prompt" {
			_ = writeJSON(filepath.Join(root, "events"), fmt.Sprintf("%020d-claude-permission-%d.json", now.UnixNano(), os.Getpid()), struct{ Source, State string }{"claude", "waiting"})
		}
	}
}
