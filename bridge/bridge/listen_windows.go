//go:build windows

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

var listenMu sync.Mutex
var listenProcessMu sync.Mutex
var listenMode = "off"
var listenInfo = "Microphone off. Enable Hey Nova or use Listen once."
var listenLast = "None"
var listenHeard = "None"
var listenCancel context.CancelFunc
var listenGeneration uint64
var touchResumeGeneration uint64 // guarded by listenMu
var listenGuard time.Time        // protected by voiceMu
var listenPath = filepath.Join(root, "microphone.json")
var hotkeyRegistered bool // UI thread only

// Call only under listenMu; lock ordering is listenMu -> voiceMu.
func setAutoListenLocked(blocked bool, hold time.Duration) {
	voiceMu.Lock()
	defer voiceMu.Unlock()
	autoListenBlocked = blocked
	if hold > 0 {
		t := time.Now().Add(hold)
		if t.After(autoListenUntil) {
			autoListenUntil = t
		}
	}
}
func setAutoListen(g uint64, blocked bool, hold time.Duration) {
	listenMu.Lock()
	defer listenMu.Unlock()
	if g == listenGeneration {
		setAutoListenLocked(blocked, hold)
	}
}

func initListen() {
	if _, e := os.Stat(listenPath); os.IsNotExist(e) {
		b, _ := json.MarshalIndent(listenDefaults(), "", "  ")
		_ = os.WriteFile(listenPath, append(b, '\n'), 0600)
	}
}
func listenerFiles() (string, string, string, error) {
	exe, e := os.Executable()
	if e != nil {
		return "", "", "", e
	}
	base := filepath.Dir(exe)
	return filepath.Join(base, ".micvenv", "Scripts", "python.exe"), filepath.Join(base, "Listen-Nova-Recovery.py"), filepath.Join(base, "models", "vosk-model-small-en-us-0.15"), nil
}
func listenerStatus() string {
	listenMu.Lock()
	defer listenMu.Unlock()
	return fmt.Sprintf("Mode: %s\n%s\nLast command: %s\nLast heard: %s\nSettings: %s\nMicrophone defaults to off each launch.\nCtrl+Alt+N: Listen once (if registered).\nConversation: say Goodbye Nova to end; otherwise times out after inactivity.\nAudio stays local; no recordings saved.", listenMode, listenInfo, listenLast, listenHeard, listenPath)
}
func listenerLabel() string {
	listenMu.Lock()
	defer listenMu.Unlock()
	if listenMode == "wake" {
		return "Disable Hey Nova (microphone off)"
	}
	return "Enable Hey Nova (conversation mode)"
}
func listenerToggle() {
	listenMu.Lock()
	mode := listenMode
	listenMu.Unlock()
	if mode == "wake" {
		listenerStop()
	} else {
		listenerStart("wake")
	}
}
func listenerStop() {
	listenMu.Lock()
	defer listenMu.Unlock()
	listenGeneration++
	if listenCancel != nil {
		listenCancel()
		listenCancel = nil
	}
	listenMode = "off"
	visualVoice(0, 0)
	setAutoListenLocked(false, 2*time.Second)
	listenInfo = "Microphone off."
}
func listenerStart(mode string) {
	listenMu.Lock()
	defer listenMu.Unlock()
	listenerStartLocked(mode)
}

// Restart only an already enabled recognizer; never activate a disabled mic.
func applyListenerConfig() bool {
	listenMu.Lock()
	defer listenMu.Unlock()
	if listenMode == "off" {
		return false
	}
	listenerStartLocked(listenMode)
	return true
}
func listenerStartLocked(mode string) {
	if listenCancel != nil {
		listenCancel()
	}
	listenGeneration++
	g := listenGeneration
	ctx, cancel := context.WithCancel(context.Background())
	listenCancel = cancel
	listenMode = mode
	visualVoice(0, 0)
	setAutoListenLocked(true, 0)
	listenInfo = "Starting local recognizer..."
	listenHeard = "None"
	wg.Add(1)
	go runListener(ctx, g, mode)
}

// Prevent a cancelled recognizer from updating a newer session’s visual state.
func setListenVisual(g uint64, state int, duration time.Duration) {
	listenMu.Lock()
	defer listenMu.Unlock()
	if g == listenGeneration {
		visualVoice(state, duration)
	}
}
func setListenInfo(g uint64, s string) {
	listenMu.Lock()
	defer listenMu.Unlock()
	if g == listenGeneration {
		listenInfo = s
	}
}
func listenerDevices() {
	p, h, _, e := listenerFiles()
	if e != nil {
		msg(e.Error())
		return
	}
	go func() {
		ctx, c := context.WithTimeout(context.Background(), 15*time.Second)
		defer c()
		cmd := exec.CommandContext(ctx, p, h, "--devices")
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
		b, e := cmd.CombinedOutput()
		if e != nil {
			msg("Microphone device query: " + e.Error() + "\n" + string(b))
			return
		}
		msg(string(b) + "\nSet device index in Microphone settings; null uses Windows default. Stop and re-enable microphone after editing.")
	}()
}
func speechBlocked() bool {
	voiceMu.Lock()
	defer voiceMu.Unlock()
	return (voiceBusy && (!autoCurrent || autoCommitted)) || len(voiceJobs) > 0 || time.Now().Before(listenGuard)
}
func guardListening(d time.Duration) {
	voiceMu.Lock()
	defer voiceMu.Unlock()
	t := time.Now().Add(d)
	if t.After(listenGuard) {
		listenGuard = t
	}
}

type listenEvent struct {
	Type       string  `json:"type"`
	Text       string  `json:"text"`
	Epoch      int     `json:"epoch"`
	Confidence float64 `json:"confidence"`
}

func listenerAttempt(ctx context.Context, g uint64, mode string) (final string) {
	listenProcessMu.Lock()
	defer listenProcessMu.Unlock()
	if ctx.Err() != nil {
		return
	}
	final = "Microphone off."
	p, h, m, e := listenerFiles()
	if e != nil {
		final = e.Error()
		return
	}
	b, e := os.ReadFile(listenPath)
	if e != nil {
		final = e.Error()
		return
	}
	cfg, e := parseListenConfig(b)
	if e != nil {
		final = e.Error()
		return
	}
	for _, path := range []string{p, h, m} {
		if _, e = os.Stat(path); e != nil {
			final = "Run Install-Microphone.ps1 first: " + path
			return
		}
	}
	grammar, _ := json.Marshal(speechGrammar())
	args := []string{"-u", h, "--model", m, "--grammar", string(grammar), "--free-form"}
	if cfg.Device != nil {
		args = append(args, "--device", fmt.Sprint(*cfg.Device))
		if cfg.DeviceName != "" {
			args = append(args, "--device-name", cfg.DeviceName, "--device-api", cfg.DeviceAPI)
		}
	}
	cmd := exec.CommandContext(ctx, p, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	cmd.WaitDelay = time.Second
	input, e := cmd.StdinPipe()
	if e != nil {
		final = e.Error()
		return
	}
	output, e := cmd.StdoutPipe()
	if e != nil {
		final = e.Error()
		return
	}
	if e = cmd.Start(); e != nil {
		final = e.Error()
		return
	}
	defer func() { _ = input.Close(); _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	events := make(chan listenEvent, 16)
	readDone := make(chan struct{})
	defer close(readDone)
	go func() {
		defer close(events)
		s := bufio.NewScanner(output)
		for s.Scan() {
			var v listenEvent
			if json.Unmarshal(s.Bytes(), &v) == nil {
				select {
				case events <- v:
				case <-readDone:
					return
				}
			}
		}
	}()
	t := time.NewTicker(50 * time.Millisecond)
	defer t.Stop()
	start := time.Now()
	lastHeartbeat := start
	ready := false
	active := false
	epoch := 0
	var conversation conversationWindow
	var gateStarted time.Time
	updateAutoListen := func(hold time.Duration) {
		setAutoListen(g, mode == "once" || !ready || !active || !gateStarted.IsZero() || conversation.active(time.Now()) || conversation.remaining > 0, hold)
	}
	var replies replySelector
	var lastReply, previousIntent string
	firstCommand := true
	conversationLength := time.Duration(cfg.Conversation) * time.Second
	var onceUntil time.Time
	var visualHints listenVisualHints
	showHint := func(event string, armed bool) {
		if state, duration, ok := visualHints.event(event, armed); ok {
			setListenVisual(g, state, duration)
		}
	}
	setGate := func(on bool) bool {
		if on == active {
			return true
		}
		active = on
		epoch++
		if !on {
			showHint("clear", false)
			conversation.pause(time.Now())
			onceUntil = time.Time{}
		}
		_, e := fmt.Fprintf(input, "%d %t\n", epoch, on)
		if e != nil {
			final = "Recognizer control pipe closed"
			return false
		}
		if on {
			gateStarted = time.Now()
			setListenInfo(g, "Opening microphone...")
		} else {
			setListenInfo(g, "Paused during NOVA speech")
		}
		return true
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-stop:
			return
		case <-t.C:
			if !ready {
				if time.Since(start) > 60*time.Second {
					final = "Recognizer startup timed out"
					return
				}
				continue
			}
			if time.Since(lastHeartbeat) > 15*time.Second {
				final = "Recognizer heartbeat lost"
				return
			}
			if !setGate(!speechBlocked()) {
				return
			}
			if active && !gateStarted.IsZero() && time.Since(gateStarted) > 15*time.Second {
				final = "Microphone did not open; check input device."
				return
			}
			if active && mode == "once" && !onceUntil.IsZero() && time.Now().After(onceUntil) {
				final = "Listen once timed out; microphone off."
				return
			}
			if active && conversation.expire(time.Now()) {
				lastReply = ""
				previousIntent = ""
				firstCommand = true
				setListenInfo(g, "Waiting for Hey Nova")
				showHint("clear", false)
			}
			updateAutoListen(0)
		case ev, ok := <-events:
			if !ok {
				final = "Recognizer stopped. Check microphone settings or run the microphone diagnostic."
				return
			}
			lastHeartbeat = time.Now()
			switch ev.Type {
			case "heartbeat":
				continue
			case "error":
				final = ev.Text
				return
			case "ready":
				ready = true
				if !setGate(!speechBlocked()) {
					return
				}
			case "active":
				if ev.Epoch == epoch && active {
					gateStarted = time.Time{}
					if mode == "once" {
						showHint("ready", true)
						onceUntil = time.Now().Add(time.Duration(cfg.Window) * time.Second)
						setListenInfo(g, "Listen once: say a command now")
					} else if conversation.resume(time.Now()) {
						showHint("ready", true)
						setListenInfo(g, fmt.Sprintf("Conversation active: up to %d seconds; say Goodbye Nova to end", cfg.Conversation))
					} else {
						setListenInfo(g, "Waiting for Hey Nova")
					}
				}
			case "activity":
				// Only timing is shared, never partial words or recorded audio.
				if active && ev.Epoch == epoch && ctx.Err() == nil {
					updateAutoListen(4 * time.Second)
					showHint("activity", mode == "once" || conversation.active(time.Now()))
				}
			case "text":
				if active && ev.Epoch == epoch && ctx.Err() == nil {
					updateAutoListen(4 * time.Second)
				}
				if !active || ev.Epoch != epoch || speechBlocked() || ctx.Err() != nil {
					continue
				}
				showHint("final", false)
				listenMu.Lock()
				if g == listenGeneration {
					listenHeard = fmt.Sprintf("%s (confidence %.2f)", ev.Text, ev.Confidence)
				}
				listenMu.Unlock()
				if ev.Confidence < cfg.Confidence {
					continue
				}
				now := time.Now()
				if mode == "once" && (onceUntil.IsZero() || now.After(onceUntil)) {
					continue
				}
				armed := mode == "once" || conversation.active(now)
				if !armed {
					previousIntent = ""
					firstCommand = true
				}
				intent, wake := contextIntent(ev.Text, armed, previousIntent)
				if intent == "" {
					intent, wake = commandIntent(ev.Text, armed)
				}
				if intent == "" {
					if wake && isWakeOnly(ev.Text) {
						conversation.renew(now, conversationLength)
						updateAutoListen(4 * time.Second)
						setListenInfo(g, "Wake word heard; say a command")
						showHint("ready", true)
						if !visualAvailable() {
							_ = enqueue("local", "listening") // legacy firmware only
						}
						if mode == "wake" {
							// Close the microphone before queuing the audible acknowledgement.
							if !setGate(false) {
								return
							}
							if err := submitNovaText(novaText(currentVoiceConfig().Language, "Yes, boss?")); err != nil {
								setListenInfo(g, "Wake word heard; acknowledgement unavailable: "+err.Error())
							}
							guardListening(250 * time.Millisecond)
						}
					} else if wake || (conversation.active(now) && looksLikeRequest(ev.Text)) {
						if mode == "wake" {
							conversation.renew(now, conversationLength)
						}
						if !setGate(false) {
							return
						}
						_ = submitNovaText(novaText(currentVoiceConfig().Language, "I didn't catch that. Could you try again?"))
						guardListening(250 * time.Millisecond)
					}
					continue
				}
				// Reject events from an outdated listener session before dispatch.
				listenMu.Lock()
				if g != listenGeneration || ctx.Err() != nil {
					listenMu.Unlock()
					return
				}
				listenLast = intent
				listenMu.Unlock()
				// Stop accepting PCM before dispatching a reply, then reopen after speech.
				if mode == "wake" {
					if intent == "end" {
						conversation.end()
					} else {
						conversation.renew(now, conversationLength)
					}
				}
				updateAutoListen(4 * time.Second)
				if !setGate(false) {
					return
				}
				if ctx.Err() != nil {
					return
				}
				showHint("thinking", true)
				err := executeVoiceCommand(intent, &replies, &lastReply)
				if intent == "end" {
					lastReply = ""
					previousIntent = ""
					firstCommand = true
				}
				if err != nil {
					setListenInfo(g, "Command "+intent+": "+err.Error())
				} else {
					setListenInfo(g, "Command accepted: "+intent)
					if intent != "end" {
						localMemory.count("command", firstCommand)
						firstCommand = false
						if intent != "repeat" {
							previousIntent = intent
						}
					}
				}
				if mode == "once" {
					final = "Listen once completed: " + intent
					if err != nil {
						final = err.Error()
					}
					return
				}
				// Drop recognition state after every accepted command, even silent actions.
				guardListening(250 * time.Millisecond)
			}
		}
	}
}
func executeVoiceCommand(intent string, replies *replySelector, last *string) error {
	speak := func(text string) error {
		if err := submitNovaText(text); err != nil {
			return err
		}
		*last = text
		return nil
	}
	if strings.HasPrefix(intent, "visual_") {
		if !visualAvailable() {
			return fmt.Errorf("visual preview firmware not connected")
		}
		if visualVoiceAction(intent) {
			return nil
		}
	}
	lang := currentVoiceConfig().Language // NOVA's own replies follow Settings > language
	if strings.HasPrefix(intent, "memory_") {
		return speak(localMemory.answerLang(intent, time.Now(), lang))
	}
	personality.interact(time.Now(), intent)
	if intent == "welcome" {
		if text := localMemory.familiarGreetingLang(lang); text != "" {
			return speak(text)
		}
	}
	switch intent {
	case "end":
		return submitNovaText(novaText(lang, "Goodbye, boss!"))
	case "mute", "unmute":
		return setVoiceMute(intent == "mute")
	case "sleep":
		return enqueue("local", "sleep")
	case "wake":
		return enqueue("local", "wake")
	case "repeat":
		if *last == "" {
			return submitNovaText(novaText(lang, "There is no previous reply in this conversation."))
		}
		return submitNovaText(*last)
	case "time", "date":
		return speak(localTimeReplyLang(intent, time.Now(), lang))
	case "report":
		return speak(readHardwareVoice())
	case "codex":
		five, week, _, _ := codexState.read(time.Now())
		return speak(codexSpeechLang(five, week, lang))
	case "cpu", "gpu", "ram", "fps":
		hardwareMu.Lock()
		sample := hardwareLatest
		hardwareMu.Unlock()
		return speak(voiceMetricLang(intent, sample, time.Now(), lang))
	default:
		if intent == "win" || intent == "celebrate" {
			// v0.9.8 Arena: "I won" / "we did it" -> trophy, confetti and a jump on NOVA.
			requestVisualEffect(8)
		}
		cfg, mood, _ := personality.snapshot(time.Now())
		if text := replies.personalityNextLang(cfg, mood, intent, lang); text != "" {
			return speak(text)
		}
		return fmt.Errorf("unsupported command")
	}
}

func isWakeOnly(s string) bool {
	s = normalizeCommand(s)
	return s == "hey nova" || s == "hey no va" || s == "hi nova"
}
func looksLikeRequest(s string) bool {
	s = normalizeCommand(s)
	for _, p := range []string{"what ", "what's ", "how ", "tell ", "give ", "can you ", "could you ", "please "} {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// Retry only a named device (name + host API), never a stale numeric ID or a fallback microphone.
func runListener(ctx context.Context, g uint64, mode string) {
	defer wg.Done()
	final := "Microphone off."
	defer func() {
		listenMu.Lock()
		defer listenMu.Unlock()
		if g == listenGeneration {
			if mode == "once" && touchResumeGeneration == g && ctx.Err() == nil {
				touchResumeGeneration = 0
				select {
				case <-stop:
				default:
					listenerStartLocked("wake")
					return
				}
			}
			listenMode = "off"
			visualVoice(0, 0)
			setAutoListenLocked(false, 2*time.Second)
			listenInfo = final
			if listenCancel != nil {
				listenCancel()
				listenCancel = nil
			}
		}
	}()
	failures := 0
	for {
		if ctx.Err() != nil {
			return
		}
		select {
		case <-stop:
			return
		default:
		}
		setAutoListen(g, true, 0)
		started := time.Now()
		final = listenerAttempt(ctx, g, mode)
		if ctx.Err() != nil || mode != "wake" {
			return
		}
		select {
		case <-stop:
			return
		default:
		}
		b, e := os.ReadFile(listenPath)
		if e != nil {
			return
		}
		cfg, e := parseListenConfig(b)
		if e != nil || cfg.Device == nil || cfg.DeviceName == "" || cfg.DeviceAPI == "" {
			return
		}
		if strings.Contains(final, "Install-Microphone") || strings.Contains(final, "Vosk model missing") {
			return
		}
		if time.Since(started) > 2*time.Minute {
			failures = 0
		}
		failures++
		delay := recoveryDelay(failures)
		setListenVisual(g, 0, 0)
		setAutoListen(g, false, 0)
		setListenInfo(g, fmt.Sprintf("%s | Reconnecting selected microphone in %s (no fallback)", final, delay))
		recoveryLog("Microphone retry: " + final)
		select {
		case <-ctx.Done():
			return
		case <-stop:
			return
		case <-time.After(delay):
		}
	}
}
