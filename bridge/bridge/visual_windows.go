//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var visualPath = filepath.Join(root, "visuals.json")
var visuals = visualDefaults() // protected by visMu after startup
var visualLoadErr error
var visMu sync.Mutex
var visStatus = "Not connected"
var visOverride int // 0 auto, 1 music, 2 desktop
var visAvailable bool
var visVoice voiceVisualLease
var visEffectRequest int
var visEffectUntil time.Time
var visPeakRequests = make(chan struct{}, 1)
var visPeakValue int
var visPeakTime time.Time

func initVisuals() {
	b, e := os.ReadFile(visualPath)
	if os.IsNotExist(e) {
		return
	}
	if e == nil {
		if len(b) > 65536 {
			e = fmt.Errorf("visual settings too large")
		} else {
			var c visualConfig
			c, e = parseVisual(b)
			if e == nil {
				visuals = c
			}
		}
	}
	visualLoadErr = e
}
func currentVisualConfig() visualConfig {
	visMu.Lock()
	defer visMu.Unlock()
	return visuals
}
func applyVisualConfig(c visualConfig) {
	visMu.Lock()
	defer visMu.Unlock()
	visuals = c
	visualLoadErr = nil
}
func setVisualAvailable(b bool) {
	visMu.Lock()
	visAvailable = b
	if !b {
		visEffectRequest = 0
		visVoice = voiceVisualLease{}
	}
	visMu.Unlock()
}
func visualAvailable() bool    { visMu.Lock(); defer visMu.Unlock(); return visAvailable }
func setVisualStatus(s string) { visMu.Lock(); visStatus = s; visMu.Unlock() }
func visualStatus() string {
	visMu.Lock()
	defer visMu.Unlock()
	s := visStatus
	s += " | Voice visual: " + []string{"idle", "listening (brief hint)", "thinking"}[visVoice.at(time.Now())]
	if visualLoadErr != nil {
		s += " | Invalid settings retained: " + visualLoadErr.Error()
	}
	return s
}
func visualVoice(v int, d time.Duration) {
	visMu.Lock()
	visVoice.set(time.Now(), v, d)
	visMu.Unlock()
}
func requestVisualEffect(n int) {
	if n < 1 || n > len(visualEffects) {
		return
	}
	visMu.Lock()
	visEffectRequest = n
	visEffectUntil = time.Now().Add(20 * time.Second)
	visMu.Unlock()
}
func visualVoiceAction(intent string) bool {
	switch intent {
	case "visual_secret":
		requestVisualEffect(9)
	case "visual_celebrate":
		requestVisualEffect(5)
	case "visual_heart":
		requestVisualEffect(7)
	case "visual_music", "visual_desktop", "visual_auto":
		visMu.Lock()
		visOverride = 0
		if intent == "visual_music" {
			visOverride = 1
		} else if intent == "visual_desktop" {
			visOverride = 2
		}
		visMu.Unlock()
	default:
		return false
	}
	return true
}
func visualSnapshot(now time.Time) (int, int, int) {
	visMu.Lock()
	defer visMu.Unlock()
	v := visVoice.at(now)
	fx := 0
	if now.Before(visEffectUntil) {
		fx = visEffectRequest
	}
	return visOverride, v, fx
}
func visualEffectDone(n int) {
	visMu.Lock()
	if visEffectRequest == n {
		visEffectRequest = 0
	}
	visMu.Unlock()
}

// Default output endpoint peak, not recording audio. COM objects stay on this OS thread.
var oleVisual = syscall.NewLazyDLL("ole32.dll")
var mmEnumeratorCLSID = syscall.GUID{Data1: 0xbcde0395, Data2: 0xe52f, Data3: 0x467c, Data4: [8]byte{0x8e, 0x3d, 0xc4, 0x57, 0x92, 0x91, 0x69, 0x2e}}
var mmEnumeratorIID = syscall.GUID{Data1: 0xa95664d2, Data2: 0x9614, Data3: 0x4f35, Data4: [8]byte{0xa7, 0x46, 0xde, 0x8d, 0xb6, 0x36, 0x17, 0xe6}}
var audioMeterIID = syscall.GUID{Data1: 0xc02216f6, Data2: 0x8c67, Data3: 0x4b5b, Data4: [8]byte{0x9d, 0x00, 0xd0, 0x08, 0xe7, 0x3e, 0x00, 0x64}}

func comVisualFn(obj uintptr, idx int) uintptr {
	vt := *(*uintptr)(unsafe.Pointer(obj))
	fn := *(*uintptr)(unsafe.Pointer(vt + uintptr(idx)*unsafe.Sizeof(uintptr(0))))
	return fn
}
func audioPeak() int {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	r, _, _ := oleVisual.NewProc("CoInitializeEx").Call(0, 0)
	if int32(r) < 0 {
		return 0
	}
	defer oleVisual.NewProc("CoUninitialize").Call()
	var en, dev, meter uintptr
	r, _, _ = oleVisual.NewProc("CoCreateInstance").Call(uintptr(unsafe.Pointer(&mmEnumeratorCLSID)), 0, 23, uintptr(unsafe.Pointer(&mmEnumeratorIID)), uintptr(unsafe.Pointer(&en)))
	if int32(r) < 0 || en == 0 {
		return 0
	}
	defer syscall.SyscallN(comVisualFn(en, 2), en)
	r, _, _ = syscall.SyscallN(comVisualFn(en, 4), en, 0, 1, uintptr(unsafe.Pointer(&dev)))
	if int32(r) < 0 || dev == 0 {
		return 0
	}
	defer syscall.SyscallN(comVisualFn(dev, 2), dev)
	r, _, _ = syscall.SyscallN(comVisualFn(dev, 3), dev, uintptr(unsafe.Pointer(&audioMeterIID)), 23, 0, uintptr(unsafe.Pointer(&meter)))
	if int32(r) < 0 || meter == 0 {
		return 0
	}
	defer syscall.SyscallN(comVisualFn(meter, 2), meter)
	var f float32
	r, _, _ = syscall.SyscallN(comVisualFn(meter, 3), meter, uintptr(unsafe.Pointer(&f)))
	if int32(r) < 0 || !(f >= 0 && f <= 1) {
		return 0
	}
	return int(f * 100)
}

// Keep potentially slow Core Audio calls off the COM/voice worker. No recording.
func visualAudioWorker() {
	for {
		select {
		case <-stop:
			return
		case <-visPeakRequests:
			level := audioPeak()
			visMu.Lock()
			visPeakValue = level
			visPeakTime = time.Now()
			visMu.Unlock()
		}
	}
}
func cachedAudioPeak(now time.Time) int {
	select {
	case visPeakRequests <- struct{}{}:
	default:
	}
	visMu.Lock()
	defer visMu.Unlock()
	if visPeakTime.IsZero() || now.Sub(visPeakTime) > 3*time.Second {
		return 0
	}
	return visPeakValue
}
func mediaForeground() bool {
	h, _, _ := call(u, "GetForegroundWindow")
	if h == 0 {
		return false
	}
	var pid uint32
	call(u, "GetWindowThreadProcessId", h, uintptr(unsafe.Pointer(&pid)))
	p, _, _ := call(k, "OpenProcess", 0x1000, 0, uintptr(pid))
	if p == 0 {
		return false
	}
	defer syscall.CloseHandle(syscall.Handle(p))
	var b [1024]uint16
	n := uint32(len(b))
	ok, _, _ := call(k, "QueryFullProcessImageNameW", p, 0, uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n)))
	if ok == 0 {
		return false
	}
	switch strings.ToLower(filepath.Base(syscall.UTF16ToString(b[:n]))) {
	case "spotify.exe", "vlc.exe", "wmplayer.exe", "music.ui.exe", "foobar2000.exe", "aimp.exe", "musicbee.exe":
		return true
	}
	return false
}

type visualLink struct {
	highSince                                                    time.Time
	highAwarded                                                  bool
	config, activity                                             string
	voice                                                        int
	configAt, activityAt, voiceAt, retry                         time.Time
	mode                                                         int
	music                                                        bool
	peak                                                         int
	peakAt                                                       time.Time
	commandCount, gameCount, conversationCount, spontaneousCount int64
	activitySince, lastObserved                                  time.Time
	sessionAwarded                                               bool
	streak                                                       int
	initialized                                                  bool
	holiday                                                      string
}

func (v *visualLink) exchange(h syscall.Handle, kind, packed string) bool {
	w := visualCommand(kind, packed)
	if e := fastVoiceExchange(h, w.text, w.ack); e != nil {
		setVisualStatus("Visual sync retry: " + e.Error())
		v.retry = time.Now().Add(10 * time.Second)
		return false
	}
	setVisualStatus("Last accepted by display: " + kind + " " + packed)
	return true
}
func (v *visualLink) observe(now time.Time, activity string, fps int) {
	cfg := currentVisualConfig()
	oldMode := v.mode
	switch activity {
	case "gaming":
		v.mode = 1
	case "coding":
		v.mode = 2
	default:
		v.mode = 0
	}
	if oldMode != v.mode || v.activitySince.IsZero() || now.Sub(v.lastObserved) > 25*time.Second {
		v.activitySince = now
		v.sessionAwarded = false
		v.highAwarded = false
		v.highSince = time.Time{}
	}
	v.lastObserved = now
	if v.mode == 1 && fps >= 120 {
		if v.highSince.IsZero() {
			v.highSince = now
		}
		if !v.highAwarded && now.Sub(v.highSince) >= 25*time.Second {
			v.highAwarded = true
			requestVisualEffect(13)
		}
	} else {
		v.highSince = time.Time{}
	}
	if cfg.Achievements && !v.sessionAwarded && ((v.mode == 1 && now.Sub(v.activitySince) >= 45*time.Minute) || (v.mode == 2 && now.Sub(v.activitySince) >= 60*time.Minute)) {
		v.sessionAwarded = true
		requestVisualEffect(8)
	}
	if v.mode != 0 {
		v.music = false
	} else {
		override, _, _ := visualSnapshot(now)
		v.music = override == 1 || override == 0 && cfg.Music && mediaForeground()
	}
	if !v.music {
		v.peak = 0
	}
	if cfg.Achievements && localMemory != nil {
		localMemory.mu.Lock()
		d := localMemory.data
		streak := observedStreak(d.Days, now)
		localMemory.mu.Unlock()
		if v.initialized && d.Enabled && (crossedVisualMilestone(v.commandCount, d.Commands, 100) || crossedVisualMilestone(v.gameCount, d.GameSessions, 10) || crossedVisualMilestone(v.conversationCount, d.Conversations, 100) || crossedVisualMilestone(v.spontaneousCount, d.Spontaneous, 50) || v.streak < 3 && streak >= 3) {
			requestVisualEffect(8)
		}
		v.commandCount = d.Commands
		v.gameCount = d.GameSessions
		v.conversationCount = d.Conversations
		v.spontaneousCount = d.Spontaneous
		v.streak = streak
		v.initialized = true
	}
	day := now.Format("2006-01-02")
	if cfg.Holidays && v.holiday != day {
		if cfg.Birthday != "" && now.Format("01-02") == cfg.Birthday {
			v.holiday = day
			requestVisualEffect(11)
		} else if season := visualSeasonEffect(now); season != 0 {
			v.holiday = day
			requestVisualEffect(season)
		}
	}
}

// At most one visual wire exchange per tick. No second serial owner or voice cooldown.
func (v *visualLink) tick(h syscall.Handle, now time.Time) {
	if now.Before(v.retry) || len(events()) > 0 {
		return
	}
	_, voice, fx := visualSnapshot(now)
	if voice != v.voice || voice != 0 && now.Sub(v.voiceAt) >= 2*time.Second {
		if v.exchange(h, "voice", strconv.Itoa(voice)) {
			v.voice = voice
			v.voiceAt = now
		}
		return
	}
	if !moodSyncSpeechIdle() {
		return
	}
	cfg := currentVisualConfig().wire(now)
	if cfg != v.config || now.Sub(v.configAt) >= 30*time.Second {
		if v.exchange(h, "config", cfg) {
			v.config = cfg
			v.configAt = now
		}
		return
	}
	if fx != 0 {
		if v.exchange(h, "effect", strconv.Itoa(fx)) {
			visualEffectDone(fx)
		}
		return
	}

}

// Called before any agent events or speech, not gated by optional effects or voice jobs.
func (v *visualLink) syncDisplay(h syscall.Handle, now time.Time, sync *displayModeSync) bool {
	mode := v.mode
	if v.music {
		mode = 3
		if now.Sub(v.peakAt) >= time.Second {
			v.peak = cachedAudioPeak(now) / 10 * 10
			v.peakAt = now
		}
	}
	packed := fmt.Sprintf("%d,%d", mode, v.peak)
	if !sync.due(now, packed) {
		return false
	}
	w := visualCommand("activity", packed)
	err := command(h, w.text, w.ack)
	sync.result(time.Now(), packed, err == nil)
	if err != nil {
		modeLog("LAYOUT NACK " + packed + " " + err.Error())
		setVisualStatus("Layout sync retry: " + err.Error())
		return false
	}
	modeLog("LAYOUT ACK " + packed)
	return true
}

func modeLog(text string) {
	mu.Lock()
	defer mu.Unlock()
	if logFile != nil {
		fmt.Fprintln(logFile, time.Now().Format(time.RFC3339), text)
	}
}
