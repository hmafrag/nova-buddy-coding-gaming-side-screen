package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type memoryDay struct {
	Games     map[string]int64 `json:"game_seconds"`
	Coding    int64            `json:"coding_seconds"`
	Connected int64            `json:"connected_seconds"`
}
type memoryData struct {
	Version       int                   `json:"version"`
	Enabled       bool                  `json:"enabled"`
	Commands      int64                 `json:"commands"`
	Conversations int64                 `json:"conversations"`
	Spontaneous   int64                 `json:"spontaneous"`
	GameSessions  int64                 `json:"game_sessions"`
	Favorite      string                `json:"favorite_game,omitempty"`
	LastGame      string                `json:"last_game,omitempty"`
	Days          map[string]*memoryDay `json:"days"`
}
type memoryStore struct {
	mu         sync.Mutex
	path       string
	data       memoryData
	dirty      bool
	problem    string
	last       time.Time
	mode, game string
}

func freshMemory(enabled bool) memoryData {
	return memoryData{Version: 1, Enabled: enabled, Days: map[string]*memoryDay{}}
}
func openMemory(path string) *memoryStore {
	m := &memoryStore{path: path, data: freshMemory(true)}
	b, e := os.ReadFile(path)
	if os.IsNotExist(e) {
		return m
	}
	if e == nil {
		var d memoryData
		if len(b) > 1024*1024 {
			e = fmt.Errorf("memory file too large")
		} else {
			e = json.Unmarshal(b, &d)
		}
		if e == nil {
			if d.Version != 1 || d.Days == nil || d.Commands < 0 || d.Conversations < 0 || d.Spontaneous < 0 || d.GameSessions < 0 {
				e = fmt.Errorf("invalid memory schema")
			} else {
				for key, day := range d.Days {
					if _, err := time.Parse("2006-01-02", key); err != nil || day == nil || day.Games == nil || day.Connected < 0 || day.Coding < 0 {
						e = fmt.Errorf("invalid memory day")
						break
					}
					for _, seconds := range day.Games {
						if seconds < 0 {
							e = fmt.Errorf("invalid game duration")
							break
						}
					}
				}
			}
			if e == nil {
				m.data = d
				m.pruneLocked(time.Now())
				return m
			}
		}
	}
	m.data = freshMemory(false)
	m.problem = "Unreadable memory retained: " + e.Error()
	return m
}
func (m *memoryStore) saveLocked() error {
	if m.problem != "" {
		return fmt.Errorf("%s", m.problem)
	}
	if !m.dirty {
		return nil
	}
	b, e := json.MarshalIndent(m.data, "", "  ")
	if e != nil {
		return e
	}
	if e = os.MkdirAll(filepath.Dir(m.path), 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(m.path), "memory-pending-")
	if e != nil {
		return e
	}
	n := f.Name()
	defer os.Remove(n)
	if _, e = f.Write(b); e == nil {
		e = f.Sync()
	}
	if ce := f.Close(); e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	if e = os.Rename(n, m.path); e != nil {
		return e
	}
	m.dirty = false
	return nil
}
func (m *memoryStore) flush() error { m.mu.Lock(); defer m.mu.Unlock(); return m.saveLocked() }
func (m *memoryStore) configure(enabled bool, favorite string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	favorite = strings.TrimSpace(favorite)
	if utf8.RuneCountInString(favorite) > 48 {
		return fmt.Errorf("Favorite game must be at most 48 characters")
	}
	if favorite != "" {
		if _, e := validateSpeech(favorite); e != nil {
			return e
		}
	}
	if m.problem != "" {
		return fmt.Errorf("%s; clear explicitly to reset", m.problem)
	}
	oldEnabled, oldFavorite, oldDirty := m.data.Enabled, m.data.Favorite, m.dirty
	m.data.Enabled = enabled
	m.data.Favorite = favorite
	m.dirty = true
	if e := m.saveLocked(); e != nil {
		m.data.Enabled = oldEnabled
		m.data.Favorite = oldFavorite
		m.dirty = oldDirty
		return e
	}
	if oldEnabled != enabled {
		m.last = time.Time{}
		m.mode = ""
		m.game = ""
	}
	return nil
}
func (m *memoryStore) clear() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e := os.Remove(m.path); e != nil && !os.IsNotExist(e) {
		return e
	}
	m.data = freshMemory(false)
	m.problem = ""
	m.last = time.Time{}
	m.mode = ""
	m.game = ""
	m.dirty = true
	return m.saveLocked()
}
func (m *memoryStore) count(kind string, first bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.data.Enabled {
		return
	}
	switch kind {
	case "command":
		m.data.Commands++
		if first {
			m.data.Conversations++
		}
	case "spontaneous":
		m.data.Spontaneous++
	default:
		return
	}
	m.dirty = true
}
func (m *memoryStore) observe(now time.Time, mode, game string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.data.Enabled {
		return
	}
	if utf8.RuneCountInString(game) > 60 {
		game = ""
	}
	if _, e := validateSpeech(game); game != "" && e != nil {
		game = ""
	}
	delta := now.Sub(m.last)
	continuous := !m.last.IsZero() && delta > 0 && delta <= 25*time.Second
	if mode == "gaming" && game != "" && (!continuous || m.mode != mode || m.game != game) {
		m.data.GameSessions++
		m.data.LastGame = game
		m.dirty = true
	}
	if continuous { // attribute time only to the same observed activity; never extrapolate across disconnects
		start := m.last.In(now.Location())
		for start.Before(now) {
			midnight := time.Date(start.Year(), start.Month(), start.Day()+1, 0, 0, 0, 0, start.Location())
			end := now
			if midnight.Before(end) {
				end = midnight
			}
			seconds := int64(end.Sub(start) / time.Second)
			if seconds > 0 {
				key := start.Format("2006-01-02")
				d := m.data.Days[key]
				if d == nil {
					d = &memoryDay{Games: map[string]int64{}}
					m.data.Days[key] = d
				}
				d.Connected += seconds
				if mode == m.mode {
					if mode == "coding" {
						d.Coding += seconds
					}
					if mode == "gaming" && game == m.game && game != "" {
						if _, ok := d.Games[game]; ok || len(d.Games) < 50 {
							d.Games[game] += seconds
						}
					}
				}
				m.dirty = true
			}
			start = end
		}
	}
	m.pruneLocked(now)

	m.last = now
	m.mode = mode
	m.game = game
}
func (m *memoryStore) pruneLocked(now time.Time) {
	cutoff := now.AddDate(0, 0, -29).Format("2006-01-02")
	for key := range m.data.Days {
		if key < cutoff {
			delete(m.data.Days, key)
			m.dirty = true
		}
	}
}

// Adapt an explicit return greeting to actual prior use, not inferred feelings.
func (m *memoryStore) familiarGreeting() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.data.Enabled || m.data.Conversations < 5 {
		return ""
	}
	return fmt.Sprintf("Welcome back, boss. We've had %d conversation sessions!", m.data.Conversations)
}
func (m *memoryStore) disconnect() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.last = time.Time{}
	m.mode = ""
	m.game = ""
}
func minutesText(seconds int64) string {
	if seconds <= 0 {
		return "zero minutes"
	}
	if seconds < 60 {
		return "less than a minute"
	}
	if seconds < 3600 {
		return fmt.Sprintf("%d minutes", seconds/60)
	}
	return fmt.Sprintf("%d hours and %d minutes", seconds/3600, (seconds%3600)/60)
}
func topGame(games map[string]int64) (string, int64) {
	names := make([]string, 0, len(games))
	for k := range games {
		names = append(names, k)
	}
	sort.Strings(names)
	var name string
	var best int64
	for _, k := range names {
		if games[k] > best {
			name, best = k, games[k]
		}
	}
	return name, best
}
func (m *memoryStore) answer(intent string, now time.Time) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	d := m.data
	if !d.Enabled {
		return "Local memory is off, boss."
	}
	switch intent {
	case "memory_yesterday", "memory_today":
		day := now
		if intent == "memory_yesterday" {
			day = day.AddDate(0, 0, -1)
		}
		v := d.Days[day.Format("2006-01-02")]
		if v != nil {
			if name, seconds := topGame(v.Games); name != "" {
				return fmt.Sprintf("Most played: %s, about %s.", name, minutesText(seconds))
			}
		}
		return "I have no recorded gaming time for that day."
	case "memory_last":
		if d.LastGame != "" {
			return "The last game I saw was " + d.LastGame + "."
		}
		return "I haven't seen a supported game yet."
	case "memory_favorite":
		if d.Favorite != "" {
			return "Your saved favorite is " + d.Favorite + "."
		}
		return "You haven't set a favorite game in Settings."
	case "memory_stats":
		return fmt.Sprintf("I've accepted %d commands and %d conversations.", d.Commands, d.Conversations)
	case "memory_coding":
		v := d.Days[now.Format("2006-01-02")]
		if v != nil {
			return "Recorded coding activity today: " + minutesText(v.Coding) + "."
		}
		return "No coding activity recorded today."
	case "memory_time":
		v := d.Days[now.Format("2006-01-02")]
		if v != nil {
			return "We've been connected for about " + minutesText(v.Connected) + " today."
		}
		return "No connection time recorded today."
	}
	return "No memory answer for that request."
}
func (m *memoryStore) status(now time.Time) (string, bool, string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d := m.data
	v := d.Days[now.Format("2006-01-02")]
	s := fmt.Sprintf("Memory enabled: %t\r\nAccepted commands: %d\r\nConversation sessions: %d\r\nSpontaneous comments accepted by display: %d\r\nObserved game sessions: %d\r\nLast observed game: %s\r\nDays retained: %d", d.Enabled, d.Commands, d.Conversations, d.Spontaneous, d.GameSessions, d.LastGame, len(d.Days))
	if v != nil {
		s += "\r\nConnected today: " + minutesText(v.Connected) + "\r\nCoding today: " + minutesText(v.Coding)
		if n, secs := topGame(v.Games); n != "" {
			s += "\r\nMost played today: " + n + " (" + minutesText(secs) + ")"
		}
	}
	if m.problem != "" {
		s += "\r\n" + m.problem
	}
	return s, d.Enabled, d.Favorite
}

// Explicit follow-ups only; never expand an unarmed or unrelated utterance.
func contextIntent(raw string, armed bool, previous string) (string, bool) {
	s := normalizeCommand(raw)
	wake := false
	for _, p := range []string{"hey nova", "hey no va", "hi nova"} {
		if strings.HasPrefix(s, p+" ") {
			s = strings.TrimPrefix(s, p+" ")
			armed = true
			wake = true
			break
		}
	}
	if !armed {
		return "", wake
	}
	s = extendedPolite(s)
	switch s {
	case "what did i play yesterday", "what game did i play yesterday", "what was i playing yesterday":
		return "memory_yesterday", wake
	case "what did i play today", "what game did i play today":
		return "memory_today", wake
	case "what did i play last", "what was my last game", "last game":
		return "memory_last", wake
	case "what is my favorite game", "what's my favorite game", "my favorite game":
		return "memory_favorite", wake
	case "how many conversations have we had", "how many commands", "our statistics", "our stats":
		return "memory_stats", wake
	case "how long have i been coding today", "coding time today":
		return "memory_coding", wake
	case "how long have we been together today", "connection time today":
		return "memory_time", wake
	}
	switch previous {
	case "joke", "riddle", "funfact", "motivate":
		switch s {
		case "another", "another one", "one more", "more please", "tell me another":
			return previous, wake
		}
	case "cpu", "gpu", "ram", "fps", "report":
		switch s {
		case "and the cpu", "and cpu", "and the c p u":
			return "cpu", wake
		case "and the gpu", "and gpu", "and the g p u":
			return "gpu", wake
		case "and the ram", "and ram":
			return "ram", wake
		case "and the fps", "and fps":
			return "fps", wake
		case "and now", "what about now", "how about now":
			return previous, wake
		}
	case "memory_yesterday", "memory_today":
		switch s {
		case "and yesterday", "what about yesterday":
			return "memory_yesterday", wake
		case "and today", "what about today":
			return "memory_today", wake
		}
	}
	return "", wake
}
