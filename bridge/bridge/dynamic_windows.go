//go:build windows

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var dynamicReady bool // protected by voiceMu
var hardwareMu sync.Mutex
var hardwareLatest hardwareVoiceSample

func updateHardwareVoice(ct, gt, ram, fps int) {
	hardwareMu.Lock()
	hardwareLatest = hardwareVoiceSample{ct, gt, ram, fps, time.Now()}
	hardwareMu.Unlock()
}
func readHardwareVoice() string {
	hardwareMu.Lock()
	defer hardwareMu.Unlock()
	return hardwareSpeechLang(hardwareLatest, time.Now(), currentVoiceConfig().Language)
}
func setDynamicReady(ready bool) { voiceMu.Lock(); dynamicReady = ready; voiceMu.Unlock() }
func isDynamicReady() bool       { voiceMu.Lock(); defer voiceMu.Unlock(); return dynamicReady }

// Cache is owned by the one speech worker. 32 clips max (~2 MB).
var audioCache = map[string]audioClip{}
var cacheKeys []string

// The single voice worker owns the resident Python process and cache.
type heartResponse struct {
	Type  string `json:"type"`
	Data  []byte `json:"data"`
	Error string `json:"error"`
}
type heartProcess struct {
	cmd       *exec.Cmd
	input     io.WriteCloser
	responses chan heartResponse
	done      chan struct{}
}

var heart *heartProcess

func closeHeart() {
	if heart == nil {
		return
	}
	h := heart
	heart = nil
	close(h.done)
	_ = h.input.Close()
	// Kill the whole tree: the venv launcher, the real Python and the Danish
	// GPU worker it started, so no model stays resident in VRAM or RAM.
	kill := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(h.cmd.Process.Pid))
	kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	_ = kill.Run()
	_ = h.cmd.Process.Kill()
	_ = h.cmd.Wait()
}

// v1.0.1 gaming rule: while a game runs, NOVA generates no speech at all. The
// resident TTS helper (Kokoro, Plapre, Danish Chatterbox on the GPU) is shut
// down and only clips that are already finished (cache or firmware) can play.
var errGamePaused = errors.New("voice generation paused while a game is running")

func gameRunning() bool { _, game := activeGame(); return game != "" }

// gameVoiceCheck is called by the voice worker (the owner of heart).
// It returns the new paused state.
func gameVoiceCheck(paused bool) bool {
	if gameRunning() {
		if !paused || heart != nil {
			if heart != nil {
				closeHeart()
			}
			recoveryLog("Game running: voice generation paused, TTS helper stopped (GPU/CPU free)")
		}
		return true
	}
	if paused {
		recoveryLog("Game ended: voice generation resumed")
		warm, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		wl := currentVoiceConfig().Language
		_, _ = prepareHeart(warm, novaText(wl, "Yes, boss?"), ownLang(wl))
		cancel()
	}
	return false
}
func receiveHeart(ctx context.Context, h *heartProcess) (heartResponse, error) {
	select {
	case v, ok := <-h.responses:
		if !ok {
			return v, fmt.Errorf("Heart worker stopped")
		}
		return v, nil
	case <-ctx.Done():
		return heartResponse{}, ctx.Err()
	case <-stop:
		return heartResponse{}, fmt.Errorf("Bridge stopping")
	}
}
func startHeart(ctx context.Context) error {
	if heart != nil {
		return nil
	}
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	base := filepath.Dir(exe)
	lab := filepath.Join(filepath.Dir(base), "VoiceLab")
	if p := os.Getenv("NOVA_VOICE_LAB"); p != "" {
		lab = p
	}
	python := filepath.Join(lab, ".venv", "Scripts", "python.exe")
	helper := filepath.Join(base, "Prepare-Heart-Smart.py")
	for _, p := range []string{python, helper} {
		if _, e = os.Stat(p); e != nil {
			return fmt.Errorf("missing %s", p)
		}
	}
	// The child survives individual jobs, but is killed on cancellation or Bridge exit.
	cmd := exec.Command(python, "-u", helper, "--lab", lab)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	cmd.WaitDelay = 2 * time.Second
	input, e := cmd.StdinPipe()
	if e != nil {
		return e
	}
	output, e := cmd.StdoutPipe()
	if e != nil {
		_ = input.Close()
		return e
	}
	if e = cmd.Start(); e != nil {
		_ = input.Close()
		return e
	}
	h := &heartProcess{cmd: cmd, input: input, responses: make(chan heartResponse, 1), done: make(chan struct{})}
	heart = h
	go func() {
		defer close(h.responses)
		scanner := bufio.NewScanner(output)
		scanner.Buffer(make([]byte, 4096), 100000)
		for scanner.Scan() {
			var v heartResponse
			if e := json.Unmarshal(scanner.Bytes(), &v); e != nil {
				v = heartResponse{Type: "error", Error: "invalid Heart worker response"}
			}
			select {
			case h.responses <- v:
			case <-h.done:
				return
			}
		}
	}()
	v, e := receiveHeart(ctx, h)
	if e != nil {
		closeHeart()
		return e
	}
	if v.Type != "ready" {
		closeHeart()
		return fmt.Errorf("Heart startup: %s", v.Error)
	}
	return nil
}
func prepareHeartOnce(ctx context.Context, text, lang string) (audioClip, error) {
	text, e := validateSpeech(text)
	if e != nil {
		return audioClip{}, e
	}
	// v0.9.6: Danish text is spoken by the local Danish voice, everything else by Heart.
	if lang != "da" && lang != "en" {
		lang = speechLanguage(text)
	}
	key := lang + "\x00" + text
	if clip, ok := audioCache[key]; ok {
		return clip, nil
	}
	if gameRunning() {
		closeHeart()
		return audioClip{}, errGamePaused
	}
	if e = startHeart(ctx); e != nil {
		return audioClip{}, e
	}
	h := heart
	// "fast": a game is running, so the helper keeps the GPU free (Danish on CPU).
	_, game := activeGame()
	b, _ := json.Marshal(map[string]any{"text": text, "lang": lang, "fast": game != ""})
	if _, e = h.input.Write(append(b, '\n')); e != nil {
		closeHeart()
		return audioClip{}, e
	}
	v, e := receiveHeart(ctx, h)
	if e != nil {
		closeHeart()
		return audioClip{}, e
	}
	if v.Type != "clip" {
		return audioClip{}, fmt.Errorf("Heart synthesis: %s", v.Error)
	}
	clip, e := parseClip(v.Data)
	if e != nil {
		return clip, e
	}
	if len(cacheKeys) >= 32 {
		delete(audioCache, cacheKeys[0])
		cacheKeys = cacheKeys[1:]
	}
	cacheKeys = append(cacheKeys, key)
	audioCache[key] = clip
	return clip, nil
}

// Fast ACK reads from proven Fix2, without opening another serial connection.
func fastVoiceExchange(h syscall.Handle, cmd, ack string) error {
	if e := write(h, cmd+"\n"); e != nil {
		return e
	}
	end := time.Now().Add(2 * time.Second)
	out := ""
	buf := make([]byte, 4096)
	for time.Now().Before(end) {
		var n uint32
		if e := syscall.ReadFile(h, buf, &n, nil); e != nil {
			return e
		}
		out += string(buf[:n])
		if ok, e := voiceReply(out, ack); e != nil {
			return e
		} else if ok {
			return nil
		}
		if len(out) > 16384 {
			out = out[len(out)-8192:]
		}
	}
	return fmt.Errorf("no acknowledgement for %s", cmd)
}
func sendDynamic(h syscall.Handle, ctx context.Context, clip audioClip) error {
	// Preserve original timeout for telemetry. Switch only while transmitting.
	t := Timeouts{Interval: 0xffffffff, ReadMultiplier: 0xffffffff, ReadConstant: 120, WriteConstant: 1000}
	old := Timeouts{Interval: 0xffffffff, ReadConstant: 120, WriteConstant: 1000}
	r, _, e := call(k, "SetCommTimeouts", uintptr(h), uintptr(unsafe.Pointer(&t)))
	if r == 0 {
		return e
	}
	defer call(k, "SetCommTimeouts", uintptr(h), uintptr(unsafe.Pointer(&old)))
	// Discard only stale responses before transaction, not between chunks.
	if _, e := drain(h, 120*time.Millisecond); e != nil {
		return e
	}
	_, chunk := dynamicQueue()
	return transferClip(ctx, clip, func(cmd, ack string) error { return fastVoiceExchange(h, cmd, ack) }, chunk)
}

// queryQueue reads one complete v0.9.6 queue status line (serial owner only).
func queryQueue(h syscall.Handle) (dynQueueStatus, error) {
	if _, e := drain(h, 20*time.Millisecond); e != nil {
		return dynQueueStatus{}, e
	}
	if e := write(h, "home voice queue\n"); e != nil {
		return dynQueueStatus{}, e
	}
	end := time.Now().Add(2 * time.Second)
	out := ""
	buf := make([]byte, 1024)
	for time.Now().Before(end) {
		var n uint32
		if e := syscall.ReadFile(h, buf, &n, nil); e != nil {
			return dynQueueStatus{}, e
		}
		out += string(buf[:n])
		if st, ok := parseQueueStatus(out); ok {
			return st, nil
		}
		if strings.Contains(out, "NOVA ERROR:") {
			return dynQueueStatus{}, errVoiceRejected
		}
		if len(out) > 8192 {
			out = out[len(out)-4096:]
		}
	}
	return dynQueueStatus{}, fmt.Errorf("no acknowledgement for home voice queue")
}

// Retry only a lost resident TTS process before any display transfer occurs.
func prepareHeart(ctx context.Context, text, lang string) (audioClip, error) {
	hadWorker := heart != nil
	clip, e := prepareHeartOnce(ctx, text, lang)
	if e != nil && hadWorker && heart == nil && ctx.Err() == nil {
		recoveryLog("Heart worker lost; retrying synthesis")
		return prepareHeartOnce(ctx, text, lang)
	}
	return clip, e
}
