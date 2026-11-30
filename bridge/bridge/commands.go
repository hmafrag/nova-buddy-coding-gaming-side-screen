package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode"
)

// Only these allowlisted intents may cause actions. No shell, arbitrary PC actions or LLM.
var commandPhrases = map[string][]string{
	"hello":  {"how are you", "hello", "how are you doing"},
	"cpu":    {"what is my cpu temperature", "what's my cpu temperature", "cpu temperature", "what is my c p u temperature", "what's my c p u temperature", "c p u temperature"},
	"gpu":    {"what is my gpu temperature", "what's my gpu temperature", "gpu temperature", "what is my g p u temperature", "what's my g p u temperature", "g p u temperature"},
	"fps":    {"what is my fps", "what's my fps", "frame rate", "what is my frame rate", "what's my frame rate", "what is my f p s", "what's my f p s", "f p s", "fps"},
	"ram":    {"how much ram am i using", "ram usage", "memory usage"},
	"codex":  {"how much codex usage is left", "how much codex usage do i have left", "codex usage", "codex remaining", "code x usage", "code x remaining", "how much code x usage is left"},
	"report": {"give me a system report", "system report", "hardware status"},
	"sleep":  {"go to sleep", "sleep"}, "wake": {"wake up"},
	"mute": {"be quiet", "mute voice"}, "unmute": {"start talking", "unmute voice"},
	"joke": {"tell me a joke", "tell a joke", "joke", "me a joke", "a joke", "make me laugh", "say something funny"},
	"end":  {"goodbye nova", "end conversation", "stop listening"},
}

func normalizeCommand(s string) string {
	s = strings.ToLower(s)
	s = strings.ReplaceAll(s, "’", "'")
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && r != '\'' }), " ")
}

// Free-form transcription is mapped to a finite set of supported intents.
// State changes remain explicit; ambiguous requests are never guessed.
func commandIntent(s string, armed bool) (intent string, wake bool) {
	s = normalizeCommand(s)
	for _, prefix := range []string{"hey nova", "hey no va", "hi nova"} {
		if s == prefix {
			return "", true
		}
		if strings.HasPrefix(s, prefix+" ") {
			s = strings.TrimPrefix(s, prefix+" ")
			armed, wake = true, true
			break
		}
	}
	if !armed {
		return "", false
	}
	s = " " + s + " "
	for _, pair := range [][2]string{{" c p u ", " cpu "}, {" g p u ", " gpu "}, {" f p s ", " fps "}, {" code x ", " codex "}, {" r a m ", " ram "}, {" g p you ", " gpu "}, {" see p you ", " cpu "}, {" c p you ", " cpu "}, {" frame rates ", " frame rate "}} {
		s = strings.ReplaceAll(s, pair[0], pair[1])
	}
	has := func(phrases ...string) bool {
		for _, p := range phrases {
			if strings.Contains(s, " "+p+" ") {
				return true
			}
		}
		return false
	}
	if has("not", "don't", "dont", "do not", "never", "no", "without") {
		return "", wake
	}
	// exact aliases, including polite requests and short fragments
	clean := strings.TrimSpace(s)
	for _, intent := range []string{"end", "mute", "unmute", "sleep", "wake", "hello", "joke", "cpu", "gpu", "fps", "ram", "codex", "report"} {
		for _, p := range commandPhrases[intent] {
			if clean == p {
				return intent, wake
			}
		}
	}
	// Explicit state changes only. Do not trigger on an isolated 'quiet' or 'stop'.
	action := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(clean, "please "), " please"))
	if intent := visualIntent(action); intent != "" {
		return intent, wake
	}
	switch action {
	case "sleep now", "go to sleep now", "go to bed":
		return "sleep", wake
	case "wake up now":
		return "wake", wake
	case "mute yourself", "be quiet now", "mute nova":
		return "mute", wake
	case "unmute yourself", "you can speak again":
		return "unmute", wake
	case "goodbye", "bye nova", "end the conversation":
		return "end", wake
	}
	// Do not guess unsupported/destructive requests, even if a known topic occurs.
	if has("delete", "remove", "install", "shutdown", "shut down", "restart", "reset", "kill", "disable", "enable", "change", "set", "turn off", "turn on", "open", "close", "overclock", "increase", "decrease") {
		return "", wake
	}
	if intent := exactExtended(clean); intent != "" {
		return intent, wake
	}
	candidates := []string{}
	if has("joke", "jokes", "make me laugh", "something funny", "funny story", "another joke", "make me smile", "cheer me up", "make us laugh") {
		candidates = append(candidates, "joke")
	}
	if has("cpu", "processor temperature", "processor temp", "processor heat", "processor hot", "processor running hot") {
		candidates = append(candidates, "cpu")
	}
	if has("gpu", "graphics card", "graphics temperature", "graphics temp", "graphics heat") {
		candidates = append(candidates, "gpu")
	}
	if has("fps", "frame rate", "frames per second", "framerate") {
		candidates = append(candidates, "fps")
	}
	if has("ram", "memory usage", "memory used", "memory am i using", "memory left", "memory consumption", "memory utilization") {
		candidates = append(candidates, "ram")
	}
	if has("codex", "codecs", "code ex", "code dex", "codecs usage", "code ex usage") {
		candidates = append(candidates, "codex")
	}
	if has("system report", "system status", "hardware status", "hardware report", "computer status", "pc status", "how is my pc", "how is my computer doing", "how is the computer doing", "performance report", "system health") {
		candidates = append(candidates, "report")
	}
	if x := extendedCandidate(clean); x != "" {
		candidates = append(candidates, x)
	}
	if len(candidates) == 1 {
		return candidates[0], wake
	}
	if len(candidates) == 2 && candidates[0] == "cpu" && candidates[1] == "gpu" {
		return "report", wake
	}
	if len(candidates) == 0 && has("my temperatures", "temperatures", "temperature readings", "how hot is my pc") {
		return "report", wake
	}
	if len(candidates) == 0 && has("how are you", "how's it going", "what's up", "whats up", "how you doing") {
		return "hello", wake
	}
	return "", wake
}
func speechGrammar() []string {
	g := []string{"hey nova", "[unk]"}
	for _, phrases := range commandPhrases {
		for _, p := range phrases {
			g = append(g, p, "hey nova "+p)
		}
	}
	return g
}
func voiceMetric(intent string, s hardwareVoiceSample, now time.Time) string {
	if s.at.IsZero() || now.Sub(s.at) > 15*time.Second {
		return "Hardware readings are not available right now."
	}
	switch intent {
	case "cpu":
		if s.cpu >= 0 {
			return fmt.Sprintf("Your CPU temperature is %d degrees Celsius.", s.cpu)
		}
	case "gpu":
		if s.gpu >= 0 {
			return fmt.Sprintf("Your GPU temperature is %d degrees Celsius.", s.gpu)
		}
	case "fps":
		if s.fps >= 0 {
			return fmt.Sprintf("Your frame rate is %d FPS.", s.fps)
		}
		return "No current game frame rate is available."
	case "ram":
		if s.ram >= 0 {
			return fmt.Sprintf("You are using %d percent of your RAM.", s.ram)
		}
	}
	return "That reading is not available right now."
}

type listenConfig struct {
	Device       *int    `json:"device"`
	DeviceName   string  `json:"device_name,omitempty"`
	DeviceAPI    string  `json:"device_host_api,omitempty"`
	Confidence   float64 `json:"confidence"`
	Conversation int     `json:"conversation_seconds"`
	Window       int     `json:"command_window_seconds"`
}

func sameListenConfig(a, b listenConfig) bool {
	if (a.Device == nil) != (b.Device == nil) {
		return false
	}
	if a.Device != nil && *a.Device != *b.Device {
		return false
	}
	a.Device, b.Device = nil, nil
	return a == b
}
func listenDefaults() listenConfig {
	return listenConfig{Device: nil, Confidence: 0.65, Conversation: 30, Window: 8}
}
func parseListenConfig(b []byte) (listenConfig, error) {
	c := listenDefaults()
	if e := json.Unmarshal(bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf}), &c); e != nil {
		return c, e
	}
	if c.Confidence < 0.3 || c.Confidence > 1 || c.Window < 3 || c.Window > 20 || c.Conversation < 5 || c.Conversation > 120 || (c.Device != nil && *c.Device < 0) || len(c.DeviceName) > 2048 || len(c.DeviceAPI) > 200 || strings.ContainsRune(c.DeviceName, 0) || strings.ContainsRune(c.DeviceAPI, 0) || ((c.DeviceName == "") != (c.DeviceAPI == "")) || (c.DeviceName != "" && c.Device == nil) {
		return c, fmt.Errorf("invalid microphone settings")
	}
	return c, nil
}
