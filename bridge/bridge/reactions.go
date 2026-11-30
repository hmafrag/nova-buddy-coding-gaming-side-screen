package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"time"
)

// Reactions are cosmetic only. They never change clocks, fan speeds or power.
type ReactionConfig struct {
	Enabled                bool `json:"enabled"`
	CPUWarning             int  `json:"cpu_warning_c"`
	GPUWarning             int  `json:"gpu_warning_c"`
	LowFPS                 int  `json:"low_fps"`
	TemperatureSeconds     int  `json:"temperature_seconds"`
	LowFPSSeconds          int  `json:"low_fps_seconds"`
	IdleMinutes            int  `json:"idle_minutes"`
	WarningCooldownSeconds int  `json:"warning_cooldown_seconds"`
}

func defaults() ReactionConfig { return ReactionConfig{true, 90, 85, 45, 12, 15, 5, 120} }
func parseReactionConfig(b []byte) (ReactionConfig, error) {
	c := defaults()
	if err := json.Unmarshal(bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf}), &c); err != nil {
		return defaults(), err
	}
	if c.CPUWarning < 50 || c.CPUWarning > 120 || c.GPUWarning < 50 || c.GPUWarning > 120 || c.LowFPS < 10 || c.LowFPS > 500 || c.TemperatureSeconds < 5 || c.TemperatureSeconds > 300 || c.LowFPSSeconds < 5 || c.LowFPSSeconds > 300 || c.IdleMinutes < 1 || c.IdleMinutes > 120 || c.WarningCooldownSeconds < 30 || c.WarningCooldownSeconds > 3600 {
		return defaults(), fmt.Errorf("reaction settings outside supported range")
	}
	return c, nil
}

type sustained struct {
	since  time.Time
	active bool
}

func (s *sustained) update(now time.Time, value, threshold int, high bool, hysteresis int, delay time.Duration) bool {
	if value < 0 {
		*s = sustained{}
		return false
	}
	bad := value >= threshold
	recovered := value <= threshold-hysteresis
	if !high {
		bad = value < threshold
		recovered = value >= threshold+hysteresis
	}
	if s.active {
		if recovered {
			*s = sustained{}
		}
		return s.active
	}
	if !bad {
		s.since = time.Time{}
		return false
	}
	if s.since.IsZero() {
		s.since = now
	}
	s.active = now.Sub(s.since) >= delay
	return s.active
}

type reactionSample struct {
	CPU, GPU, FPS int
	Game          string
	Idle          time.Duration
	IdleKnown     bool
}
type reactionEngine struct {
	cfg                   ReactionConfig
	cpu, gpu, fps         sustained
	lastSample, gameSeen  time.Time
	game, mode, reason    string
	lastWarning           time.Time
	warningReason         string
	holdUntil, pulseUntil time.Time
	ai                    map[string]time.Time
	manual                bool
}

func newReactions(c ReactionConfig) *reactionEngine {
	return &reactionEngine{cfg: c, ai: map[string]time.Time{}, mode: "idle"}
}

// Called only by the serial worker; preserve active AI sessions and warning cooldown.
func (r *reactionEngine) applyConfig(c ReactionConfig) bool {
	if r.cfg == c {
		return false
	}
	if r.cfg.CPUWarning != c.CPUWarning || r.cfg.TemperatureSeconds != c.TemperatureSeconds || r.cfg.Enabled != c.Enabled {
		r.cpu = sustained{}
	}
	if r.cfg.GPUWarning != c.GPUWarning || r.cfg.TemperatureSeconds != c.TemperatureSeconds || r.cfg.Enabled != c.Enabled {
		r.gpu = sustained{}
	}
	if r.cfg.LowFPS != c.LowFPS || r.cfg.LowFPSSeconds != c.LowFPSSeconds || r.cfg.Enabled != c.Enabled {
		r.fps = sustained{}
	}
	r.cfg = c
	return true
}
func (r *reactionEngine) external(now time.Time, source, state string) {
	r.holdUntil = now.Add(12 * time.Second)
	r.pulseUntil = time.Time{}
	r.mode = "external"
	r.manual = true
	if source == "local" {
		if state == "idle" {
			clear(r.ai)
		}
		return
	}
	switch state {
	case "thinking", "coding", "running", "testing", "waiting", "speaking", "listening":
		r.ai[source] = now.Add(10 * time.Minute)
	default:
		delete(r.ai, source)
	}
}
func (r *reactionEngine) step(now time.Time, s reactionSample) (string, string) {
	if !r.cfg.Enabled {
		return "", "Automatic reactions disabled"
	}
	if !r.lastSample.IsZero() && now.Sub(r.lastSample) > 20*time.Second {
		r.cpu = sustained{}
		r.gpu = sustained{}
		r.fps = sustained{}
		r.game = ""
		r.gameSeen = time.Time{}
	}
	r.lastSample = now
	previous := r.game
	if s.Game != "" {
		r.game = s.Game
		r.gameSeen = now
	} else if now.Sub(r.gameSeen) > 15*time.Second {
		r.game = ""
	}
	if previous != r.game {
		r.fps = sustained{}
	}
	hotCPU := r.cpu.update(now, s.CPU, r.cfg.CPUWarning, true, 5, time.Duration(r.cfg.TemperatureSeconds)*time.Second)
	hotGPU := r.gpu.update(now, s.GPU, r.cfg.GPUWarning, true, 5, time.Duration(r.cfg.TemperatureSeconds)*time.Second)
	fps := s.FPS
	if s.Game == "" || s.Game != r.game {
		fps = -1
	}
	slow := r.fps.update(now, fps, r.cfg.LowFPS, false, 5, time.Duration(r.cfg.LowFPSSeconds)*time.Second)
	warning := ""
	if hotCPU {
		warning = "High CPU temperature"
	}
	if hotGPU {
		if warning != "" {
			warning += " + GPU"
		} else {
			warning = "High GPU temperature"
		}
	}
	if warning == "" && slow {
		warning = "Sustained low FPS"
	}
	for source, expiry := range r.ai {
		if !now.Before(expiry) {
			delete(r.ai, source)
		}
	}
	if len(r.ai) > 0 || now.Before(r.holdUntil) {
		return "", "AI/manual priority; automatic reactions paused" + optionalWarning(warning)
	}
	base := "idle"
	reason := "Desktop idle animation"
	if r.game != "" {
		base = "running"
		reason = "Gaming: " + r.game
	} else if s.IdleKnown && s.Idle >= time.Duration(r.cfg.IdleMinutes)*time.Minute {
		base = "sleep"
		reason = "Windows input inactive"
	}
	if warning != "" {
		if warning != r.warningReason || now.Sub(r.lastWarning) >= time.Duration(r.cfg.WarningCooldownSeconds)*time.Second {
			r.mode = "pulse"
			r.reason = warning
			r.warningReason = warning
			r.lastWarning = now
			r.pulseUntil = now.Add(6 * time.Second)
			return "warning", warning
		}
	} else {
		r.warningReason = ""
	}
	if !now.Before(r.pulseUntil) {
		r.pulseUntil = time.Time{}
	} else if r.mode == "pulse" {
		return "", r.reason
	}
	if warning == "" && !r.manual && previous != r.game && (previous == "" || r.game == "") {
		r.mode = "pulse"
		r.reason = "Gaming finished / focus lost"
		if r.game != "" {
			r.reason = "Gaming started: " + r.game
		}
		r.pulseUntil = now.Add(6 * time.Second)
		return "success", r.reason
	}
	r.manual = false
	if warning != "" {
		reason = warning + " (cooldown); " + reason
	}
	if r.mode == "sleep" && base != "sleep" {
		r.mode = "pulse"
		r.reason = "Windows activity resumed"
		r.pulseUntil = now.Add(6 * time.Second)
		return "wake", r.reason
	}
	if r.mode != base {
		r.mode = base
		r.reason = reason
		return base, reason
	}
	r.reason = reason
	return "", reason
}
func optionalWarning(s string) string {
	if s == "" {
		return ""
	}
	return "; " + s
}
