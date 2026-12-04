//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

var voicePath = filepath.Join(root, "voice.json")
var voiceMutePath = filepath.Join(root, "voice-muted")
var voiceMu sync.Mutex
var voiceCfg = voiceDefaults() // protected by voiceMu after startup
var voiceMuted bool
var voiceBusy bool
var voiceTiming = "Last dynamic speech timing: no sample yet"
var voiceCancel context.CancelFunc
var voiceInfo = "Starting"
var voiceLimit voiceLimiter
var voiceJobs = make(chan voiceJob, 8)
var urgentAgentJobs = make(chan voiceJob, 4)
var voiceEpoch uint64
var autoJobs = make(chan voiceJob, 1)
var autoCurrent, autoCommitted, autoListenBlocked bool // voiceMu
var autoListenUntil, autoDeferUntil time.Time          // voiceMu
var autoDeferReason string                             // voiceMu
var autoInfo = "No spontaneous comment yet"
var autoDecision = "Waiting for display connection"
var autoTestInfo = "Not requested"
var autoTestRequests = make(chan time.Time, 1)

func setAutoDecision(s string) { voiceMu.Lock(); autoDecision = s; voiceMu.Unlock() }
func setAutoTestInfo(s string) { voiceMu.Lock(); autoTestInfo = s; voiceMu.Unlock() }
func requestAutoTest() {
	select {
	case autoTestRequests <- time.Now():
		setAutoTestInfo("Requested; waiting for next scheduler sample")
	default:
	}
}
func autoSpeechBlock() string {
	voiceMu.Lock()
	defer voiceMu.Unlock()
	if voiceBusy {
		return "Voice playback or synthesis in progress"
	}
	if len(autoJobs) > 0 {
		return "Autonomous voice queued"
	}
	now := time.Now()
	reason := (autonomousGate{enabled: voiceCfg.Enabled, muted: voiceMuted, ready: dynamicReady, blocked: autoListenBlocked, volume: voiceCfg.Volume, pending: len(voiceJobs) + len(urgentAgentJobs), listenUntil: autoListenUntil, deferUntil: autoDeferUntil, guardUntil: listenGuard}).reason(now)
	if reason == "Priority event / warning cooldown" {
		return fmt.Sprintf("%s: %s (%ds remaining)", reason, autoDeferReason, int((autoDeferUntil.Sub(now)+time.Second-1)/time.Second))
	}
	return reason
}

func autoAllowedLocked(now time.Time) bool {
	return (autonomousGate{enabled: voiceCfg.Enabled, muted: voiceMuted, ready: dynamicReady, blocked: autoListenBlocked, volume: voiceCfg.Volume, pending: len(voiceJobs) + len(urgentAgentJobs), listenUntil: autoListenUntil, deferUntil: autoDeferUntil, guardUntil: listenGuard}).allows(now)
}
func autoSpeechAvailable() bool {
	voiceMu.Lock()
	defer voiceMu.Unlock()
	return !voiceBusy && len(autoJobs) == 0 && autoAllowedLocked(time.Now())
}
func deferAutonomous(d time.Duration, reason string) {
	if d <= 0 {
		return
	}
	voiceMu.Lock()
	defer voiceMu.Unlock()
	t := time.Now().Add(d)
	if t.After(autoDeferUntil) {
		autoDeferUntil = t
		autoDeferReason = reason
	}
}
func autonomousStatus() string {
	voiceMu.Lock()
	defer voiceMu.Unlock()
	return autoInfo + "\nAutonomous scheduler: " + autoDecision + "\nAutonomous test: " + autoTestInfo
}
func submitAutonomous(key, text string) bool {
	text, e := validateSpeech(text)
	if e != nil {
		return false
	}
	voiceMu.Lock()
	defer voiceMu.Unlock()
	if voiceBusy || len(autoJobs) > 0 || !autoAllowedLocked(time.Now()) {
		return false
	}
	select {
	case <-stop:
		return false
	default:
	}
	select {
	case autoJobs <- voiceJob{p: utterance{"auto:" + key, text, false}, dynamicText: text, lang: ownLang(voiceCfg.Language), epoch: voiceEpoch, queuedAt: time.Now()}:
		autoInfo = "Queued: " + key + " | " + text
		return true
	default:
		return false
	}
}
func isAutonomous(j voiceJob) bool { return strings.HasPrefix(j.p.key, "auto:") }
func commitAutonomous(j voiceJob) bool {
	voiceMu.Lock()
	defer voiceMu.Unlock()
	if !autoAllowedLocked(time.Now()) || j.epoch != voiceEpoch || time.Since(j.queuedAt) > 15*time.Second {
		return false
	}
	autoCommitted = true
	return true
}

type voiceJob struct {
	ctx         context.Context
	cancel      context.CancelFunc
	p           utterance
	dynamicText string
	lang        string // "da"/"en" for NOVA's own sentences; "" = detect from the text
	epoch       uint64
	queuedAt    time.Time
}

func initVoice() {
	b, e := os.ReadFile(voicePath)
	if os.IsNotExist(e) {
		b, _ = json.MarshalIndent(voiceCfg, "", "  ")
		e = os.WriteFile(voicePath, append(b, '\n'), 0600)
	}
	if e == nil && len(b) <= 65536 {
		voiceCfg, e = parseVoiceConfig(b)
	} else if e == nil {
		e = fmt.Errorf("settings too large")
	}
	if e != nil {
		voiceCfg.Enabled = false
		voiceInfo = "Voice disabled: " + e.Error()
	} else {
		voiceInfo = "Waiting for native display voice firmware"
	}
	_, e = os.Stat(voiceMutePath)
	voiceMuted = !os.IsNotExist(e)
}
func currentVoiceConfig() VoiceConfig {
	voiceMu.Lock()
	defer voiceMu.Unlock()
	return voiceCfg
}
func applyVoiceConfig(c VoiceConfig) {
	voiceMu.Lock()
	defer voiceMu.Unlock()
	if voiceCfg == c {
		return
	}
	old := voiceCfg
	voiceCfg = c
	// Drop queued speech if newly disabled or silenced. Do not replay old jobs.
	if old.Enabled && !c.Enabled || old.Volume != 0 && c.Volume == 0 {
		voiceEpoch++
		for {
			select {
			case <-voiceJobs:
				continue
			default:
			}
			break
		}
		select {
		case <-autoJobs:
		default:
		}
		if voiceCancel != nil {
			voiceCancel()
		}
	}
}
func voiceStatus() string {
	voiceMu.Lock()
	defer voiceMu.Unlock()
	state := "Enabled"
	if !voiceCfg.Enabled {
		state = "Disabled in settings"
	} else if voiceMuted {
		state = "Muted"
	}
	return fmt.Sprintf("%s | %s\nFixed clips: %s | Volume: %d | Legacy rate: %d | Heart speed: 0.95\nAudio: display speaker (native + Heart; no PC playback)\nDynamic firmware ready: %t | Queue: %d/8\nSettings: %s\n%s\nEdit in NOVA Settings.", state, voiceInfo, voiceCfg.Language, voiceCfg.Volume, voiceCfg.Rate, dynamicReady, len(voiceJobs), voicePath, voiceTiming)
}
func voiceMuteLabel() string {
	voiceMu.Lock()
	defer voiceMu.Unlock()
	if voiceMuted {
		return "Unmute voice"
	}
	return "Mute voice"
}
func toggleVoiceMute() error {
	voiceMu.Lock()
	defer voiceMu.Unlock()
	return setVoiceMuteLocked(!voiceMuted)
}
func setVoiceMute(muted bool) error {
	voiceMu.Lock()
	defer voiceMu.Unlock()
	return setVoiceMuteLocked(muted)
}
func setVoiceMuteLocked(muted bool) error {
	if voiceMuted == muted {
		return nil
	}
	if !muted {
		if e := os.Remove(voiceMutePath); e != nil && !os.IsNotExist(e) {
			return e
		}
		voiceMuted = false
		return nil
	}
	if e := os.WriteFile(voiceMutePath, []byte("muted\n"), 0600); e != nil {
		return e
	}
	voiceMuted = true
	voiceEpoch++
	for len(urgentAgentJobs) > 0 {
		select {
		case <-urgentAgentJobs:
		default:
		}
	}
	for len(voiceJobs) > 0 {
		select {
		case <-voiceJobs:
		default:
		}
	}
	select {
	case <-autoJobs:
	default:
	}
	if voiceCancel != nil {
		voiceCancel()
	}
	return nil
}

// stopSpeaking drops the message being spoken and everything queued (tap to stop).
// Unlike mute, voice stays on: the next new message is spoken normally.
func stopSpeaking() {
	voiceMu.Lock()
	defer voiceMu.Unlock()
	voiceEpoch++
	for len(urgentAgentJobs) > 0 {
		select {
		case <-urgentAgentJobs:
		default:
		}
	}
	for len(voiceJobs) > 0 {
		select {
		case <-voiceJobs:
		default:
		}
	}
	select {
	case <-autoJobs:
	default:
	}
	if voiceCancel != nil {
		voiceCancel()
	}
}
func submitVoice(p utterance) error                  { return submitVoiceText(p, "") }
func submitVoiceText(p utterance, text string) error { return submitVoiceTextLang(p, text, "") }

func submitVoiceTextLang(p utterance, text, lang string) error {
	if p.text == "" {
		return nil
	}
	voiceMu.Lock()
	defer voiceMu.Unlock()
	if !voiceCfg.Enabled || voiceMuted || voiceCfg.Volume == 0 {
		return fmt.Errorf("Voice is disabled or muted")
	}
	if p.key == "dynamic:manual" && !dynamicReady {
		return errDynamicUnsupported
	}
	// Danish: speak fixed phrases (voice test, AI updates, warnings) with the local Danish
	// voice instead of the old fixed clips; the fixed clip stays the fallback.
	if text == "" && voiceCfg.Language == "da" && dynamicReady {
		text, lang = p.text, "da"
	}
	now := time.Now()
	if !voiceLimit.allowed(now, p) {
		return nil
	}
	select {
	case <-stop:
		return fmt.Errorf("Bridge is stopping")
	default:
	}
	select {
	case voiceJobs <- voiceJob{p: p, dynamicText: text, lang: lang, epoch: voiceEpoch, queuedAt: now}:
		voiceLimit.record(now, p)
		return nil
	default:
		return fmt.Errorf("Voice queue full; try again shortly")
	}
}
func submitManualText(text string) error {
	text, e := validateSpeech(text)
	if e != nil {
		return e
	}
	return submitVoiceText(utterance{"dynamic:manual", text, true}, text)
}

// submitNovaText speaks one of NOVA's own replies in the configured language.
func submitNovaText(text string) error {
	text, e := validateSpeech(text)
	if e != nil {
		return e
	}
	return submitVoiceTextLang(utterance{"dynamic:manual", text, true}, text, ownLang(currentVoiceConfig().Language))
}

// All serial requests, static or dynamic, go through runPort.
type nativeRequest struct {
	job    voiceJob
	clip   audioClip
	result chan error
	status *dynQueueStatus // non-nil: v0.9.6 queue status query
}

// v0.9.6 firmware queue capability, detected per connection. Protected by voiceMu.
var dynQueueV2 bool
var dynChunk = v1Chunk

func setDynamicQueue(ok bool, chunk int) {
	voiceMu.Lock()
	dynQueueV2, dynChunk = ok, v1Chunk
	if ok && chunk > v1Chunk && chunk <= 224 {
		dynChunk = chunk
	}
	voiceMu.Unlock()
}
func dynamicQueue() (bool, int) { voiceMu.Lock(); defer voiceMu.Unlock(); return dynQueueV2, dynChunk }

// queryQueueVia asks the serial owner for the firmware queue state.
func queryQueueVia(j voiceJob) (dynQueueStatus, error) {
	var st dynQueueStatus
	r := nativeRequest{j, audioClip{}, make(chan error, 1), &st}
	select {
	case nativeRequests <- r:
	case <-j.ctx.Done():
		return st, j.ctx.Err()
	case <-stop:
		return st, fmt.Errorf("Bridge stopping")
	}
	select {
	case e := <-r.result:
		return st, e
	case <-j.ctx.Done():
		return st, j.ctx.Err()
	case <-stop:
		return st, fmt.Errorf("Bridge stopping")
	}
}

var nativeRequests = make(chan nativeRequest)

func requestSpeech(j voiceJob, clip audioClip) error {
	deadline := time.Now().Add(15 * time.Second)
	for {
		r := nativeRequest{j, clip, make(chan error, 1), nil}
		select {
		case nativeRequests <- r:
		case <-j.ctx.Done():
			return j.ctx.Err()
		case <-stop:
			return fmt.Errorf("Bridge stopping")
		}
		select {
		case e := <-r.result:
			if !errors.Is(e, errVoiceRejected) {
				return e
			}
		case <-j.ctx.Done():
			return j.ctx.Err()
		case <-stop:
			return fmt.Errorf("Bridge stopping")
		}
		// Retry only explicit refusal before any dynamic data. No uncertain commit replay.
		if isAutonomous(j) || time.Now().After(deadline) {
			return errVoiceRejected
		}
		select {
		case <-time.After(750 * time.Millisecond):
		case <-j.ctx.Done():
			return j.ctx.Err()
		case <-stop:
			return fmt.Errorf("Bridge stopping")
		}
	}
}
func nativePortTick(h syscall.Handle, ready, dynReady bool, last *string) {
	if ready {
		voiceMu.Lock()
		on := voiceCfg.Enabled && !voiceMuted
		vol := voiceCfg.Volume
		voiceMu.Unlock()
		mode := "off"
		if on {
			mode = "on"
		}
		config := mode + " " + strconv.Itoa(vol)
		if *last != config {
			if e := command(h, "home voice config "+config, "NOVA VOICE CONFIG: "+config); e != nil {
				return
			}
			*last = config
		}
	}
	select {
	case r := <-nativeRequests:
		if r.status != nil {
			st, e := queryQueue(h)
			*r.status = st
			r.result <- e
			return
		}
		if isAutonomous(r.job) {
			voiceMu.Lock()
			allowed := autoCommitted && !voiceMuted && dynamicReady && !time.Now().Before(autoDeferUntil) && !time.Now().Before(autoListenUntil) && len(voiceJobs) == 0 && len(urgentAgentJobs) == 0
			voiceMu.Unlock()
			if !allowed || len(events()) > 0 {
				r.result <- fmt.Errorf("spontaneous comment deferred for priority activity")
				return
			}
		}
		if r.job.ctx.Err() != nil {
			r.result <- r.job.ctx.Err()
			return
		}
		if !ready {
			r.result <- fmt.Errorf("Display firmware does not support native voice")
			return
		}
		if r.clip.samples > 0 {
			if !dynReady {
				r.result <- errDynamicUnsupported
				return
			}
			r.result <- sendDynamic(h, r.job.ctx, r.clip)
			return
		}
		id, e := nativeClipID(currentVoiceConfig().Language, r.job.p.key)
		if e == nil {
			var out string
			out, e = commandOut(h, "home voice play "+id, "NOVA VOICE QUEUED: "+id)
			if fe := firmwareVoiceError(out); e != nil && fe != nil {
				e = fe
			}
		}
		r.result <- e
	default:
	}
}
func speakWindows(j voiceJob) (string, error) {
	if !strings.HasPrefix(j.p.key, "agent:") || j.dynamicText == "" {
		return speakSingleWindows(j)
	}
	chunks := narrationChunks(j.dynamicText)
	if len(chunks) == 0 {
		return "", fmt.Errorf("no safe narration")
	}
	if !isDynamicReady() {
		return "", errDynamicUnsupported
	}
	waitFor := func(d time.Duration) error {
		if d <= 0 {
			return j.ctx.Err()
		}
		select {
		case <-time.After(d):
			return nil
		case <-j.ctx.Done():
			return j.ctx.Err()
		case <-stop:
			return fmt.Errorf("Bridge stopping")
		}
	}
	if queued, _ := dynamicQueue(); queued {
		// v0.9.6: upload ahead into the firmware queue; completion is reported by the display.
		err := playQueued(j.ctx, chunks, func(text string) (audioClip, error) {
			if !agentCodingActive() {
				return audioClip{}, fmt.Errorf("agent narration skipped outside coding mode")
			}
			return prepareHeart(j.ctx, text, j.lang)
		}, func(clip audioClip) error {
			return requestSpeech(j, clip)
		}, func() (dynQueueStatus, error) { return queryQueueVia(j) }, waitFor)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Heart (%d narration parts played by display)", len(chunks)), nil
	}
	// Synthesize the next clip during the current clip's playback. The same worker
	// owns Heart and its cache, so there is never a competing TTS process or COM writer.
	err := playAgentChunks(j.ctx, chunks, func(text string) (audioClip, error) {
		if !agentCodingActive() {
			return audioClip{}, fmt.Errorf("agent narration skipped outside coding mode")
		}
		return prepareHeart(j.ctx, text, j.lang)
	}, func(clip audioClip) error {
		if !agentCodingActive() {
			return fmt.Errorf("agent narration skipped outside coding mode")
		}
		return requestSpeech(j, clip)
	}, time.Now, func(d time.Duration) error {
		if d <= 0 {
			return j.ctx.Err()
		}
		select {
		case <-time.After(d):
			return nil
		case <-j.ctx.Done():
			return j.ctx.Err()
		case <-stop:
			return fmt.Errorf("Bridge stopping")
		}
	})
	if err != nil {
		return "", err
	}
	return "Heart (all narration clips accepted by display)", nil
}
func speakSingleWindows(j voiceJob) (string, error) {
	if j.dynamicText != "" {
		if strings.HasPrefix(j.p.key, "agent:") {
			if _, game := activeGame(); game != "" {
				return "", fmt.Errorf("Agent narration skipped in foreground game")
			}
		}
		if isDynamicReady() {
			started := time.Now()
			clip, e := prepareHeart(j.ctx, j.dynamicText, j.lang)
			synthTime := time.Since(started)
			if e == nil {
				if isAutonomous(j) && !commitAutonomous(j) {
					return "", fmt.Errorf("spontaneous comment deferred for priority activity")
				}
				e = requestSpeech(j, clip)
				if e == nil {
					voiceMu.Lock()
					voiceTiming = fmt.Sprintf("Last dynamic speech: prepare %.2fs | USB/queue %.2fs | speech %.2fs", synthTime.Seconds(), (time.Since(started) - synthTime).Seconds(), float64(clip.samples)/16000)
					voiceMu.Unlock()
					// Wait conservatively for estimated playback; firmware still guards its one dynamic slot.
					select {
					case <-time.After(time.Duration(clip.samples)*time.Second/16000 + 350*time.Millisecond):
					case <-j.ctx.Done():
						return "", j.ctx.Err()
					case <-stop:
						return "", fmt.Errorf("Bridge stopping")
					}
					return "Heart (accepted by display)", nil
				}
				if !errors.Is(e, errDynamicUnsupported) || (j.p.key == "dynamic:manual" || strings.HasPrefix(j.p.key, "agent:") || isAutonomous(j)) {
					return "", e
				}
			} else if j.p.key == "dynamic:manual" || strings.HasPrefix(j.p.key, "agent:") || isAutonomous(j) {
				return "", e
			}
		} else if j.p.key == "dynamic:manual" || strings.HasPrefix(j.p.key, "agent:") || isAutonomous(j) {
			return "", errDynamicUnsupported
		}
		// A pre-transfer synthesis or capability failure can safely fall back to fixed warnings.
	}
	e := requestSpeech(j, audioClip{})
	if e == nil {
		guardListening(9 * time.Second)
	}
	return "Display fixed clip (queued)", e
}
func voiceWorker() {
	defer wg.Done()
	defer closeHeart()
	// Load once at startup and warm the short wake acknowledgement without playing it.
	// While a game runs no TTS model is loaded or used (see gameVoiceCheck).
	gamePaused := gameRunning()
	if gamePaused {
		recoveryLog("Game running at start: voice generation paused")
	} else {
		warm, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		wl := currentVoiceConfig().Language
		_, _ = prepareHeart(warm, novaText(wl, "Yes, boss?"), ownLang(wl))
		cancel()
	}
	gameTick := time.NewTicker(3 * time.Second)
	defer gameTick.Stop()
	for {
		select {
		case <-stop:
			return
		default:
		}
		var j voiceJob
		// Prefer urgent agent warnings/questions over regular narration.
		select {
		case <-stop:
			return
		case j = <-urgentAgentJobs:
		default:
			select {
			case <-stop:
				return
			case <-gameTick.C:
				gamePaused = gameVoiceCheck(gamePaused)
				continue
			case j = <-urgentAgentJobs:
			case j = <-voiceJobs:
			case j = <-autoJobs:
			}
		}
		voiceMu.Lock()
		if isAutonomous(j) && (!autoAllowedLocked(time.Now()) || time.Since(j.queuedAt) > 10*time.Second) {
			autoInfo = "Skipped: priority activity"
			if j.p.key == "auto:test" {
				autoTestInfo = autoInfo
			}
			voiceMu.Unlock()
			continue
		}

		if j.epoch != voiceEpoch || voiceMuted || !voiceCfg.Enabled || (!j.p.manual && time.Since(j.queuedAt) > 30*time.Second) || time.Since(j.queuedAt) > 2*time.Minute {
			voiceMu.Unlock()
			continue
		}
		limit := 60 * time.Second
		if strings.HasPrefix(j.p.key, "agent:") {
			limit = 120 * time.Second
		}
		if isAutonomous(j) {
			limit = 15 * time.Second
		}
		j.ctx, j.cancel = context.WithTimeout(context.Background(), limit)
		voiceCancel = j.cancel
		autoCurrent = isAutonomous(j)
		autoCommitted = false
		voiceBusy = true
		voiceInfo = "Processing: " + j.p.key
		voiceMu.Unlock()
		done := make(chan struct{})
		go func() {
			select {
			case <-stop:
				j.cancel()
			case <-done:
			}
		}()
		name, e := speakWindows(j)
		close(done)
		cancelled := j.ctx.Err()
		j.cancel()
		voiceMu.Lock()
		if autoCurrent {
			if e != nil {
				autoInfo = "Not played: " + e.Error()
			} else if cancelled != nil {
				autoInfo = "Cancelled"
			} else {
				autoInfo = "Last accepted by display: " + j.p.key + " | " + j.dynamicText
			}
		}
		if j.p.key == "auto:test" {
			autoTestInfo = autoInfo
		}
		autoCurrent, autoCommitted = false, false
		voiceBusy = false
		if t := time.Now().Add(250 * time.Millisecond); t.After(listenGuard) {
			listenGuard = t
		}
		voiceCancel = nil
		if cancelled != nil {
			voiceInfo = "Speech cancelled or timed out"
		} else if e != nil {
			voiceInfo = "Speech error: " + e.Error()
		} else {
			voiceInfo = "Last phrase: " + j.p.key + " | Voice: " + name
		}
		info := voiceInfo
		voiceMu.Unlock()
		if isAutonomous(j) && j.p.key != "auto:test" && e == nil && cancelled == nil {
			localMemory.count("spontaneous", false)
		}
		mu.Lock()
		if logFile != nil {
			fmt.Fprintln(logFile, time.Now().Format(time.RFC3339), "VOICE", info)
		}
		mu.Unlock()
	}
}
