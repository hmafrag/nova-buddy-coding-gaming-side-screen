//go:build windows

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var k = syscall.NewLazyDLL("kernel32.dll")
var u = syscall.NewLazyDLL("user32.dll")
var sh = syscall.NewLazyDLL("shell32.dll")

func call(d *syscall.LazyDLL, n string, a ...uintptr) (uintptr, uintptr, error) {
	return d.NewProc(n).Call(a...)
}
func ptr(s string) uintptr { p, _ := syscall.UTF16PtrFromString(s); return uintptr(unsafe.Pointer(p)) }
func hidden(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	// Do not search PATH or the working directory for Windows system utilities.
	if name == "powershell.exe" || name == "reg.exe" {
		var buf [32768]uint16
		n, _, err := call(k, "GetSystemDirectoryW", uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if n == 0 || n >= uintptr(len(buf)) {
			return "", fmt.Errorf("cannot locate Windows system directory: %v", err)
		}
		dir := syscall.UTF16ToString(buf[:n])
		if name == "powershell.exe" {
			name = filepath.Join(dir, "WindowsPowerShell", "v1.0", name)
		} else {
			name = filepath.Join(dir, name)
		}
	}
	c := exec.CommandContext(ctx, name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	b, e := c.Output()
	return strings.TrimSpace(string(b)), e
}

var root = filepath.Join(os.Getenv("LOCALAPPDATA"), "NOVA Bridge")
var mu sync.Mutex
var status = "Starting..."
var logFile *os.File
var stop = make(chan struct{})
var wg sync.WaitGroup
var hwnd uintptr

func set(s string) {
	mu.Lock()
	defer mu.Unlock()
	if status != s {
		status = s
		if logFile != nil {
			fmt.Fprintln(logFile, time.Now().Format(time.RFC3339), s)
		}
	}
}
func get() string { mu.Lock(); defer mu.Unlock(); return status }

var states = " idle thinking coding running testing waiting speaking success warning error sleep wake listening offline "

func valid(a, b string) bool {
	return (a == "codex" || a == "claude" || a == "local") && b != "" && !strings.Contains(b, " ") && strings.Contains(states, " "+b+" ")
}

type Event struct{ Source, State string }

func enqueue(a, b string) error {
	if !valid(a, b) {
		return fmt.Errorf("invalid event")
	}
	d := filepath.Join(root, "events")
	if e := os.MkdirAll(d, 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(d, "pending-")
	if e != nil {
		return e
	}
	n := f.Name()
	e = json.NewEncoder(f).Encode(Event{a, b})
	f.Close()
	if e != nil {
		os.Remove(n)
		return e
	}
	return os.Rename(n, filepath.Join(d, fmt.Sprintf("%020d-%s.json", time.Now().UnixNano(), filepath.Base(n))))
}
func events() []string {
	f, _ := filepath.Glob(filepath.Join(root, "events", "*.json"))
	sort.Strings(f)
	return f
}
func msg(s string) { call(u, "MessageBoxW", hwnd, ptr(s), ptr("NOVA Bridge"), 0x40) }
func main() {
	os.MkdirAll(root, 0700)
	if len(os.Args) == 1 {
		supervisor()
		return
	}
	if !recoveryChild(os.Args) {
		if len(os.Args) == 4 && os.Args[1] == "event" {
			if e := enqueue(os.Args[2], os.Args[3]); e != nil {
				msg(e.Error())
				os.Exit(1)
			}
			return
		}
		msg("Usage: NOVA-Bridge.exe event codex|claude|local STATE")
		return
	}
	m, _, e := call(k, "CreateMutexW", 0, 0, ptr("Local\\NOVA-Bridge-v1"))
	if m == 0 {
		msg("Cannot start: " + e.Error())
		return
	}
	defer func() {
		if m != 0 {
			syscall.CloseHandle(syscall.Handle(m))
		}
	}()
	if e == syscall.Errno(183) {
		msg("NOVA Bridge is already running. Check the tray.")
		return
	}
	logPath := filepath.Join(root, "bridge.log")
	if info, err := os.Stat(logPath); err == nil && info.Size() > 5*1024*1024 {
		os.Remove(logPath + ".previous")
		os.Rename(logPath, logPath+".previous")
	}
	logFile, _ = os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if logFile != nil {
		defer logFile.Close()
	}
	pulseUI()
	pulseSerial()
	initPersonality()
	initVisuals()
	initMemory()
	initVoice()
	initListen()
	initCodingStats()
	initGameStats()
	wg.Add(11)
	go updateWorker()
	go pulseWorker()
	go recoveryBackupWorker()
	go gpuWorker()
	go memoryWorker()
	go visualAudioWorker() // independent read-only audio meter; never blocks serial or shutdown
	go voiceWorker()
	go worker()
	go sensorWorker()
	go codexWorker()
	go agentWorker()
	go gamingWorker()
	wg.Add(1)
	go weatherWorker() // v1.0 idle clock: Open-Meteo weather, only when a city is set
	wg.Add(1)
	go claudeWrapperGuard() // v1.0.2: keep Claude usage tracking enabled in VS Code
	wg.Add(1)
	go tokenWorker() // v1.2: token meter (prompt / session / today / 7 days)
	tray()
	if restartBridge {
		recoveryExitIntent("restart")
	} else {
		recoveryExitIntent("exit")
	}
	listenerStop()
	close(stop)
	wg.Wait()
	if e := localMemory.flush(); e != nil && logFile != nil {
		fmt.Fprintln(logFile, "MEMORY", e)
	}
	if restartBridge && recoveryPulsePath != "" {
		os.Exit(recoveryRestartCode)
	}
	if restartBridge {
		syscall.CloseHandle(syscall.Handle(m))
		m = 0
		if exe, e := os.Executable(); e == nil {
			if e = exec.Command(exe).Start(); e != nil {
				msg("Settings saved, but restart failed: " + e.Error())
			}
		}
	}
}

// Find only present matching USB runtime interfaces, never preboot or unrelated serial devices.
var portRE = regexp.MustCompile(`(?i)\bCOM[0-9]+\b`)

func ports() ([]string, error) {
	sel, _ := os.ReadFile(filepath.Join(root, "device.txt")) // optional, see device_select.go
	fixed, id, e := parseDeviceSelection(string(sel))
	if e != nil {
		return nil, e
	}
	if fixed != "" {
		return []string{fixed}, nil
	}
	// id is validated to VID_hhhh&PID_hhhh, so it is safe inside the command.
	s, e := hidden("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", `$ErrorActionPreference='Stop'; Get-PnpDevice -PresentOnly -Class Ports | Where-Object { $_.InstanceId -match '`+id+`' -and $_.Status -eq 'OK' } | ForEach-Object {$_.FriendlyName}`)
	if e != nil {
		return nil, e
	}
	m := portRE.FindAllString(s, -1)
	seen := map[string]bool{}
	var p []string
	for _, v := range m {
		v = strings.ToUpper(v)
		if !seen[v] {
			p = append(p, v)
			seen[v] = true
		}
	}
	return p, nil
}

type DCB struct {
	Length, Baud, Flags                                                        uint32
	Reserved, XonLim, XoffLim                                                  uint16
	ByteSize, Parity, StopBits, XonChar, XoffChar, ErrorChar, EofChar, EvtChar byte
	Reserved1                                                                  uint16
}
type Timeouts struct{ Interval, ReadMultiplier, ReadConstant, WriteMultiplier, WriteConstant uint32 }

func openPort(p string) (syscall.Handle, error) {
	h, e := syscall.CreateFile(syscall.StringToUTF16Ptr(`\\.\`+p), syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_EXISTING, 0, 0)
	if e != nil {
		return h, e
	}
	d := DCB{Length: uint32(unsafe.Sizeof(DCB{}))}
	r, _, e := call(k, "GetCommState", uintptr(h), uintptr(unsafe.Pointer(&d)))
	if r == 0 {
		syscall.CloseHandle(h)
		return 0, e
	}
	d.Baud = 115200
	d.Flags = 1 | 0x10 | 0x1000
	d.ByteSize = 8
	d.Parity = 0
	d.StopBits = 0
	r, _, e = call(k, "SetCommState", uintptr(h), uintptr(unsafe.Pointer(&d)))
	if r == 0 {
		syscall.CloseHandle(h)
		return 0, e
	}
	t := Timeouts{Interval: 0xffffffff, ReadConstant: 120, WriteConstant: 1000}
	r, _, e = call(k, "SetCommTimeouts", uintptr(h), uintptr(unsafe.Pointer(&t)))
	if r == 0 {
		syscall.CloseHandle(h)
		return 0, e
	}
	return h, nil
}
func write(h syscall.Handle, s string) error {
	b := []byte(s)
	var n uint32
	e := syscall.WriteFile(h, b, &n, nil)
	if e == nil && int(n) != len(b) {
		return fmt.Errorf("short write")
	}
	return e
}
func drain(h syscall.Handle, d time.Duration) (string, error) {
	end := time.Now().Add(d)
	var out string
	b := make([]byte, 4096)
	for time.Now().Before(end) {
		var n uint32
		if e := syscall.ReadFile(h, b, &n, nil); e != nil {
			return out, e
		}
		out += string(b[:n])
		if len(out) > 32768 {
			out = out[len(out)-32768:]
		}
	}
	return out, nil
}
func command(h syscall.Handle, s, ack string) error {
	_, e := commandOut(h, s, ack)
	return e
}

// commandOut is command that also returns the firmware's reply text.
func commandOut(h syscall.Handle, s, ack string) (string, error) {
	if _, e := drain(h, 120*time.Millisecond); e != nil {
		return "", e
	}
	if e := write(h, s+"\n"); e != nil {
		return "", e
	}
	end := time.Now().Add(4 * time.Second)
	var out string
	for time.Now().Before(end) {
		b, e := drain(h, 150*time.Millisecond)
		if e != nil {
			return out, e
		}
		out += b
		if strings.Contains(out, ack) {
			return out, nil
		}
		if strings.Contains(out, "NOVA ERROR:") {
			// Let the error line arrive completely so callers can classify it.
			if more, e := drain(h, 60*time.Millisecond); e == nil {
				out += more
			}
			return out, fmt.Errorf("firmware rejected command")
		}
		if len(out) > 32768 {
			out = out[len(out)-32768:]
		}
	}
	return out, fmt.Errorf("no acknowledgement for %s", s)
}

type Memory struct {
	Length, Load                                                                          uint32
	TotalPhys, AvailPhys, TotalPage, AvailPage, TotalVirtual, AvailVirtual, AvailExtended uint64
}

func ticks(f syscall.Filetime) uint64 { return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime) }
func cpuTimes() (uint64, uint64, bool) {
	var a, b, c syscall.Filetime
	r, _, _ := call(k, "GetSystemTimes", uintptr(unsafe.Pointer(&a)), uintptr(unsafe.Pointer(&b)), uintptr(unsafe.Pointer(&c)))
	return ticks(a), ticks(b) + ticks(c), r != 0
}
func mem() (int, bool) {
	m := Memory{Length: uint32(unsafe.Sizeof(Memory{}))}
	r, _, _ := call(k, "GlobalMemoryStatusEx", uintptr(unsafe.Pointer(&m)))
	if r == 0 || m.TotalPhys == 0 {
		return 0, false
	}
	return int((m.TotalPhys - m.AvailPhys) * 100 / m.TotalPhys), true
}

var vramPercent atomic.Int32

func queryGPU() (int, string, bool) {
	vramPercent.Store(-1)
	path, e := exec.LookPath("nvidia-smi.exe")
	if e != nil {
		path = filepath.Join(os.Getenv("SystemRoot"), "System32", "nvidia-smi.exe")
	}
	s, e := hidden(path, "-i", "0", "--query-gpu=utilization.gpu,temperature.gpu,memory.used,memory.total", "--format=csv,noheader,nounits")
	if e != nil {
		s, e = hidden(path, "-i", "0", "--query-gpu=utilization.gpu,temperature.gpu", "--format=csv,noheader,nounits")
	}
	if e != nil {
		return 0, "N/A", false
	}
	a := strings.Split(s, ",")
	if len(a) != 2 && len(a) != 4 {
		return 0, "N/A", false
	}
	if len(a) == 4 {
		used, ue := strconv.Atoi(strings.TrimSpace(a[2]))
		total, te := strconv.Atoi(strings.TrimSpace(a[3]))
		if ue == nil && te == nil && total > 0 && used >= 0 && used <= total {
			vramPercent.Store(int32(100 * used / total))
		}
	}
	v, e := strconv.Atoi(strings.TrimSpace(a[0]))
	return v, strings.TrimSpace(a[1]), e == nil && v >= 0 && v <= 100
}
func wait(d time.Duration) bool {
	select {
	case <-stop:
		return false
	case <-time.After(d):
		return true
	}
}
func worker() {
	defer wg.Done()
	config, configInfo := loadReactions()
	reactions := newReactions(config)
	autonomy := newAutonomous()
	setReactionInfo(configInfo)
	failures := 0
	for {
		pulseSerial()
		select {
		case <-stop:
			return
		default:
		}
		ps, e := ports()
		if e != nil {
			set("USB detection failed: " + e.Error())
		} else if len(ps) == 0 {
			set("Waiting for the NOVA display (USB 1209:0002 or device.txt).")
			setAutoDecision("Waiting for display connection")
		} else {
			for _, p := range ps {
				h, e := openPort(p)
				if e != nil {
					set(p + " busy/unavailable: " + e.Error())
					continue
				}
				set("Connecting to " + p)
				write(h, "\n\n\n")
				drain(h, 350*time.Millisecond)
				failures = 0
				runPort(h, p, reactions, configInfo, autonomy)
				syscall.CloseHandle(h)
				select {
				case <-stop:
					return
				default:
				}
			}
		}
		if failures < 3 {
			failures++
		}
		if !wait(recoveryDelay(failures)) {
			return
		}
	}
}

// Optional sensor/usage adapters can write timestamped integer readings to
// the existing local application directory. Missing/stale fields stay unknown.
type Sample struct {
	Value     int
	UpdatedAt time.Time
}

func extra(name string, max int, age time.Duration) int {
	b, err := os.ReadFile(filepath.Join(root, name+".json"))
	if err != nil {
		return -1
	}
	var s Sample
	if json.Unmarshal(b, &s) != nil || s.UpdatedAt.IsZero() || s.Value < 0 || s.Value > max {
		return -1
	}
	d := time.Since(s.UpdatedAt)
	if d > age || d < -time.Minute {
		return -1
	}
	return s.Value
}

var sensorMu sync.Mutex
var sensorValue = -1
var gpuSensorValue = -1
var sensorTime time.Time
var sensorInfo = "NOVA Sensor: starting"

func sensorWorker() {
	defer wg.Done()
	path := filepath.Join(os.Getenv("ProgramFiles"), "NOVA Sensor", "readings.json")
	var failedSince, lastAttempt time.Time
	for {
		v, gt, err := readLocalSensors(path, time.Now())
		sensorMu.Lock()
		sensorValue, gpuSensorValue, sensorTime = v, gt, time.Now()
		sensorInfo = "NOVA Sensor: local"
		if err != nil {
			sensorInfo = "NOVA Sensor: " + err.Error()
		}
		sensorMu.Unlock()
		if err == nil {
			failedSince = time.Time{}
			sensorRecoveryStatus("Healthy sample")
		} else {
			now := time.Now()
			if failedSince.IsZero() {
				failedSince = now
			}
			if now.Sub(failedSince) >= 20*time.Second && (lastAttempt.IsZero() || now.Sub(lastAttempt) >= 2*time.Minute) {
				lastAttempt = now
				result := recoverSensor()
				sensorRecoveryStatus(result)
				recoveryLog("Sensor: " + result)
			}
		}
		if !wait(2 * time.Second) {
			return
		}
	}
}
func cpuTemperature() (int, string) {
	sensorMu.Lock()
	v, t, info := sensorValue, sensorTime, sensorInfo
	sensorMu.Unlock()
	if v >= 0 && time.Since(t) <= 10*time.Second {
		return v, info
	}
	if v >= 0 {
		info = "NOVA Sensor: stale"
	}
	return extra("cpu-temp", 150, 30*time.Second), info
}
func gpuTemperature(raw string) (int, string) {
	gt, err := strconv.Atoi(strings.TrimSpace(raw))
	if err == nil && gt >= 0 && gt <= 150 {
		return gt, "NVIDIA"
	}
	sensorMu.Lock()
	v, t := gpuSensorValue, sensorTime
	sensorMu.Unlock()
	if v >= 0 && time.Since(t) <= 10*time.Second {
		return v, "NOVA Sensor"
	}
	return -1, "unavailable"
}
func runPort(h syscall.Handle, p string, reactions *reactionEngine, configInfo string, autonomy *autonomousEngine) {
	defer localMemory.disconnect()
	defer agentMode("desktop")
	pulseSerial()
	defer pulseSerial()
	autonomy.since = time.Time{}
	reactions.mode = "external"
	reactions.manual = true
	reactions.pulseUntil = time.Time{}
	extended := true
	metricFailures := 0
	lastDisplayMode := ""
	reactionFailure := ""
	nativeReady := command(h, "home voice status", "NOVA VOICE: READY V1") == nil
	dynReady := nativeReady && command(h, "home voice dynamic", "NOVA DYN READY V1") == nil
	setDynamicReady(dynReady)
	defer setDynamicReady(false)
	queueV2 := false
	if dynReady {
		if st, e := queryQueue(h); e == nil {
			queueV2 = true
			setDynamicQueue(true, st.Chunk)
			modeLog(fmt.Sprintf("VOICE QUEUE V2 free=%d chunk=%d audio=%s", st.Free, st.Chunk, st.Audio))
		}
	}
	if !queueV2 {
		setDynamicQueue(false, 0)
	}
	defer setDynamicQueue(false, 0)
	nativeConfig := ""
	moodReady := command(h, "home mood status", "NOVA MOOD READY V1") == nil
	moodWire := moodSync{}
	visualReady := command(h, "home visual status", "NOVA VISUAL READY V1") == nil
	visualWire := visualLink{}
	modeWire := displayModeSync{}
	modeLog("NOVA 0.9.6 startup: visual=" + strconv.FormatBool(visualReady))
	quotaResetReady := visualReady && command(h, "home visual quotareset status", "NOVA QUOTARESET READY V1") == nil
	var quotaResetAt time.Time
	gameExtrasReady := visualReady && command(h, "home visual gameextras status", "NOVA GAMEEXTRAS READY V1") == nil
	var gameExtrasAt time.Time
	// v1.1 coding statistics line on NOVA (firmware 1.1+).
	codeStatsReady := visualReady && command(h, "home visual codestats status", "NOVA CODESTATS READY V1") == nil
	modeLog("CODESTATS ready=" + strconv.FormatBool(codeStatsReady))
	var codeStatsAt time.Time
	lastCodeStats := ""
	// v1.2 token meter on the right half of the coding screen (firmware 1.2+).
	tokensReady := visualReady && command(h, "home visual tokens status", "NOVA TOKENS READY V1") == nil
	modeLog("TOKENS display ready=" + strconv.FormatBool(tokensReady))
	var tokensAt time.Time
	lastTokens := ""
	// v1.2.1 gaming screen: game name, session time, today's play time, average FPS, GPU peak.
	gameInfoReady := visualReady && command(h, "home visual gameinfo status", "NOVA GAMEINFO READY V1") == nil
	modeLog("GAMEINFO ready=" + strconv.FormatBool(gameInfoReady))
	var gameInfoAt, gameObservedAt time.Time
	lastGameInfo := ""
	// v1.2.2 idle screen: today's summary (coded, jobs, tokens, played).
	daySumReady := visualReady && command(h, "home visual daysum status", "NOVA DAYSUM READY V1") == nil
	modeLog("DAYSUM ready=" + strconv.FormatBool(daySumReady))
	var daySumAt time.Time
	lastDaySum := ""
	// v1.0 idle clock: the device RTC is not set, so the Bridge sends time + UTC offset.
	clockReady := visualReady && command(h, "home visual clock status", "NOVA CLOCK READY V1") == nil
	weatherReady := visualReady && command(h, "home visual weather status", "NOVA WEATHER READY V1") == nil
	var clockAt, weatherSentAt time.Time
	lastClockLang, lastWeather := "", ""
	lastQuotaReset := ""
	lastClaudeQuota := ""
	lastClaudeCallback := ""
	touchReady := command(h, "home buddyui status", "NOVA TOUCH READY V1") == nil
	touchWire := touchLink{}
	mirrorWire := mirrorLink{}
	setMirror(nil, "Waiting for display screen")
	defer setMirror(nil, "Display disconnected")
	setVisualAvailable(visualReady)
	defer setVisualAvailable(false)
	if visualReady {
		setVisualStatus("Display visual protocol V1 ready")
	} else {
		setVisualStatus("Legacy firmware: visual suite unavailable")
	}
	defer setVisualStatus("Not connected")
	if moodReady {
		setEmotionInfo("Display mood protocol V1 ready")
	} else {
		setEmotionInfo("Firmware without mood protocol; existing animations retained")
	}
	defer setEmotionInfo("Not connected")
	oldIdle, oldTotal, ok := cpuTimes()
	if !wait(time.Second) {
		return
	}
	for {
		select {
		case <-stop:
			return
		default:
		}
		pulseSerial()
		if recoveryReconnect.Swap(false) {
			set("Manual display reconnect")
			return
		}
		if c := appliedReactions.Load(); c != nil {
			reactions.applyConfig(*c)
			configInfo = "Settings applied"
		}
		vcfg := currentVoiceConfig()
		i, t, good := cpuTimes()
		ram, memOK := mem()
		g, temp, gpuOK := gpu()
		if !ok || !good || !memOK || t <= oldTotal || i < oldIdle || i-oldIdle > t-oldTotal {
			set("Hardware sample unavailable; retrying")
			setAutoDecision("Waiting for valid hardware sample")
			oldIdle, oldTotal, ok = i, t, good
			if !wait(2 * time.Second) {
				return
			}
			continue
		}
		cpu := int((t - oldTotal - (i - oldIdle)) * 100 / (t - oldTotal))
		oldIdle, oldTotal, ok = i, t, good
		// Existing firmware requires three integers. Zero is a protocol placeholder when GPU missing, explicitly labelled in status.
		ack := fmt.Sprintf("NOVA RX: CPU=%d GPU=%d RAM=%d", cpu, g, ram)
		ct, sensorStatus := cpuTemperature()
		gt, gpuSource := gpuTemperature(temp)
		gpuTempNow.Store(int32(gt))
		updateHardwareVoice(ct, gt, ram, gameFPS())
		claudeQuota := map[string]quotaReading{}
		if raw, e := os.ReadFile(filepath.Join(root, "claude-quota.json")); e == nil {
			claudeQuota = parseClaudeQuota(raw, time.Now())
		}
		callbackData, _ := os.ReadFile(filepath.Join(root, "claude-adapter-status.json"))
		callback := claudeCallbackStatus(callbackData, time.Now())
		if callback != lastClaudeCallback {
			lastClaudeCallback = callback
			modeLog("CLAUDE CALLBACK " + callback)
		}
		c5, cw := -1, -1
		if v, ok := claudeQuota["5h"]; ok {
			c5 = v.Value
		}
		if v, ok := claudeQuota["week"]; ok {
			cw = v.Value
		}
		quotaLog := fmt.Sprintf("CLAUDE QUOTA 5H=%d WEEK=%d", c5, cw)
		if quotaLog != lastClaudeQuota {
			lastClaudeQuota = quotaLog
			modeLog(quotaLog)
		}
		if extended {
			gg := g
			if !gpuOK {
				gg = -1
			}
			codexFive, codexWeek, _, _ := preferredCodex(time.Now())
			values := []int{cpu, ct, gg, gt, ram, gameFPS(), codexFive, codexWeek, c5, cw}
			parts := make([]string, len(values))
			for j, v := range values {
				parts[j] = strconv.Itoa(v)
			}
			packed := strings.Join(parts, ",")
			if e := command(h, "home metrics "+packed, "NOVA METRICS: "+packed); e != nil {
				if visualReady || moodReady || dynReady {
					metricFailures++
					set("Extended metrics ACK lost; retrying")
					if metricFailures >= 2 {
						recoveryLog("Display metrics ACK lost; reconnecting")
						return
					}
					if !wait(time.Second) {
						return
					}
					continue
				}
				extended = false
			} else {
				metricFailures = 0
			}
		}
		if !extended {
			if e := command(h, fmt.Sprintf("home stats %d %d %d", cpu, g, ram), ack); e != nil {
				set(p + ": " + e.Error())
				return
			}
		}
		gpuLoadText := "--"
		if gpuOK {
			gpuLoadText = fmt.Sprintf("%d%%", g)
		}
		gpuTempText := "--"
		if gt >= 0 {
			gpuTempText = fmt.Sprintf("%d C (%s)", gt, gpuSource)
		}
		gpuText := gpuLoadText + " / " + gpuTempText
		mode := "extended metrics"
		if !extended {
			mode = "legacy stats"
		}
		cpuTempText := "--"
		if ct >= 0 {
			cpuTempText = fmt.Sprintf("%d C", ct)
		}
		set(fmt.Sprintf("LIVE %s | CPU %d%% / %s | GPU %s | RAM %d%% | %s | %s", p, cpu, cpuTempText, gpuText, ram, mode, sensorStatus))
		processedEvent := false
		// Agent events use the existing serial owner, never a competing COM handle.
		_, currentGame := activeGame()
		displayMode := selectActivityMode(currentGame != "", editorWindowOpen())
		agentMode(displayMode)
		if displayMode != lastDisplayMode {
			lastDisplayMode = displayMode
			mu.Lock()
			if logFile != nil {
				fmt.Fprintln(logFile, time.Now().Format(time.RFC3339), "MODE", displayMode)
			}
			mu.Unlock()
			if displayMode != "coding" {
				clear(reactions.ai)
				autonomy.completion = time.Time{}
				// Release stale coding holds so the idle/game animation can take over.
				reactions.holdUntil = time.Time{}
				reactions.pulseUntil = time.Time{}
				reactions.mode = "external"
			}
		}
		visualWire.observe(time.Now(), displayMode, gameFPS())
		// Layout traffic is independent of speech, visual effects, and the optional
		// capability probe. This worker remains the sole COM owner.
		if visualWire.syncDisplay(h, time.Now(), &modeWire) && !visualReady {
			visualReady = true
			setVisualAvailable(true)
		}
		// The usage line (and its reset countdown) shows in coding and desktop mode.
		if quotaResetReady && displayMode != "gaming" && moodSyncSpeechIdle() {
			now := time.Now()
			packed := dualQuotaWithClaude(&codexState, &sessionCodexState, claudeQuota, now)
			if now.Sub(quotaResetAt) >= 20*time.Second || (packed != lastQuotaReset && now.Sub(quotaResetAt) >= 5*time.Second) {
				quotaResetAt = now
				if e := fastVoiceExchange(h, "home visual quotareset "+packed, "NOVA QUOTARESET: "+packed); e == nil {
					lastQuotaReset = packed
					modeLog("QUOTA RESET ACK " + packed)
				} else {
					modeLog("QUOTA RESET ACK missing; retry")
				}
			}
		} else if displayMode == "gaming" {
			quotaResetAt = time.Time{}
		}

		if codeStatsReady && displayMode == "coding" && time.Since(codeStatsAt) >= time.Second {
			w := codingTracker.wire(time.Now())
			// The timer counts on NOVA itself: resend when anything else changes, or every 10 s.
			key := codeStatsKey(w)
			if key != lastCodeStats || time.Since(codeStatsAt) >= 10*time.Second {
				codeStatsAt = time.Now()
				if e := fastVoiceExchange(h, "home visual codestats "+w, "NOVA CODESTATS: "+w); e != nil {
					modeLog("CODESTATS ACK missing")
					lastCodeStats = ""
				} else {
					if key != lastCodeStats {
						modeLog("CODESTATS " + w)
					}
					lastCodeStats = key
				}
			}
		} else if displayMode != "coding" {
			lastCodeStats = ""
		}
		saveCodingStats()
		if tokensReady && displayMode == "coding" && time.Since(tokensAt) >= 3*time.Second {
			snap := tokenTracker.snapshot(time.Now())
			w := tokenWire(snap)
			if w != lastTokens || time.Since(tokensAt) >= 15*time.Second {
				tokensAt = time.Now()
				// NOVA confirms with today's total (thousands), the last value on its line.
				if e := fastVoiceExchange(h, "home visual tokens "+w, "NOVA TOKENS OK "+strconv.FormatInt(kTok(snap.Today), 10)); e != nil {
					modeLog("TOKENS ACK missing")
					lastTokens = ""
				} else {
					lastTokens = w
				}
			}
		} else if displayMode != "coding" {
			lastTokens = ""
		}
		if time.Since(gameObservedAt) >= time.Second {
			gameObservedAt = time.Now()
			observeGame(gameObservedAt)
		}
		if daySumReady && time.Since(daySumAt) >= 10*time.Second {
			now := time.Now()
			w := daySumWire(codingTracker.wire(now), tokenTracker.snapshot(now).Today, gameTracker.playedMinutes(now))
			if w != lastDaySum || now.Sub(daySumAt) >= 45*time.Second {
				daySumAt = now
				if e := fastVoiceExchange(h, "home visual daysum "+w, "NOVA DAYSUM OK"); e != nil {
					modeLog("DAYSUM ACK missing")
					lastDaySum = ""
				} else {
					lastDaySum = w
				}
			}
		}
		if gameInfoReady && displayMode == "gaming" && time.Since(gameInfoAt) >= 5*time.Second {
			if w, ok := gameTracker.wire(time.Now()); ok {
				// NOVA counts the session timer itself; resend on change of anything else, or every 20 s.
				key := w[strings.Index(w, ","):]
				if key != lastGameInfo || time.Since(gameInfoAt) >= 20*time.Second {
					gameInfoAt = time.Now()
					if e := fastVoiceExchange(h, "home visual gameinfo "+w, "NOVA GAMEINFO OK"); e != nil {
						modeLog("GAMEINFO ACK missing")
						lastGameInfo = ""
					} else {
						if key != lastGameInfo {
							modeLog("GAMEINFO " + w)
						}
						lastGameInfo = key
					}
				}
			}
		} else if displayMode != "gaming" {
			lastGameInfo = ""
		}
		if gameExtrasReady && displayMode == "gaming" && time.Since(gameExtrasAt) >= 5*time.Second {
			gameExtrasAt = time.Now()
			vr := int(vramPercent.Load())
			if !gpuOK {
				vr = -1
			}
			packed := fmt.Sprintf("%d,%d,%d", vr, gameLowFPS(), gameMinutes())
			if e := fastVoiceExchange(h, "home visual gameextras "+packed, "NOVA GAMEEXTRAS: "+packed); e != nil {
				modeLog("GAMEEXTRAS ACK missing")
			} else {
				modeLog("GAMEEXTRAS ACK " + packed)
			}
		}
		if clockReady && moodSyncSpeechIdle() {
			now := time.Now()
			lang := currentVoiceConfig().Language
			if clockAt.IsZero() || now.Sub(clockAt) >= 10*time.Minute || lang != lastClockLang {
				clockAt = now
				packed := clockPacked(now, lang)
				if e := fastVoiceExchange(h, "home visual clock "+packed, "NOVA CLOCK: "+packed); e == nil {
					lastClockLang = lang
					modeLog("CLOCK ACK " + packed)
				} else {
					clockAt = now.Add(-9 * time.Minute) // retry in about a minute
				}
			}
		}
		if weatherReady && moodSyncSpeechIdle() {
			if w := currentWeather(); w != "" && (w != lastWeather || time.Since(weatherSentAt) >= 15*time.Minute) {
				weatherSentAt = time.Now()
				if e := fastVoiceExchange(h, "home visual weather "+w, "NOVA WEATHER: "+w); e == nil {
					lastWeather = w
					modeLog("WEATHER ACK " + w)
				}
			}
		}
		if ev, ok := nextAgent(time.Now(), displayMode != "coding"); ok {
			if e := command(h, "home event "+ev.Source+" "+ev.State, "NOVA EVENT: "+ev.Source+" "+ev.State); e != nil {
				set("Agent event not acknowledged")
				return
			}
			now := time.Now()
			reactions.external(now, ev.Source, ev.State)
			personality.event(now, ev.Source, ev.State)
			autonomy.event(now, ev.Source, ev.State)
			deferAutonomous(12*time.Second, "agent event")
			processedEvent = true
			// v1.1: NOVA no longer reads agent messages aloud. It speaks only when an
			// agent needs you, finished its job or failed (decided by the statistics).
			if ev.Note.failed && ev.State == "warning" && ev.Text != "" {
				ev.Text = agentExcerpt(ev.Text) // NOVA's own usage-limit sentence
				if err := submitAgentSpeech(ev); err != nil {
					_ = submitVoice(codingVoice(vcfg, ev.Source, ev.State, ev.Note))
				}
			} else {
				_ = submitVoice(codingVoice(vcfg, ev.Source, ev.State, ev.Note))
			}
			mu.Lock()
			if logFile != nil {
				fmt.Fprintln(logFile, now.Format(time.RFC3339), "AGENT ACK", ev.Source, ev.State)
			}
			mu.Unlock()
		}
		for _, f := range events() {
			if processedEvent {
				break
			}
			info, e := os.Stat(f)
			if e != nil {
				continue
			}
			if time.Since(info.ModTime()) > 2*time.Minute {
				os.Remove(f)
				continue
			}
			b, e := os.ReadFile(f)
			var ev Event
			if e != nil || json.Unmarshal(b, &ev) != nil || !valid(ev.Source, ev.State) {
				os.Remove(f)
				continue
			}
			agentHook := ev.Source == "codex" || ev.Source == "claude"
			var hookNote statsResult
			if agentHook {
				// v1.1: a failed tool call is part of normal work, not a failed job
				// (real failures arrive from the transcripts).
				if ev.State == "error" {
					ev.State = "running"
				}
				if ev.State != "success" {
					hookNote = codingTracker.observe(ev.Source, ev.State, false, false, true, time.Time{}, time.Now())
				}
			}
			if agentHook && displayMode != "coding" && displayMode != "gaming" && hookNote.needsYou {
				_ = submitVoice(codingVoice(vcfg, ev.Source, ev.State, hookNote)) // needs you, even outside coding mode
			}
			if agentHook && (displayMode != "coding" || ev.State == "success") {
				os.Remove(f)
				mu.Lock()
				if logFile != nil {
					fmt.Fprintln(logFile, time.Now().Format(time.RFC3339), "HOOK SKIPPED", ev.Source, ev.State, "unverified completion or outside coding")
				}
				mu.Unlock()
				continue
			}
			if e := command(h, "home event "+ev.Source+" "+ev.State, "NOVA EVENT: "+ev.Source+" "+ev.State); e != nil {
				set("Event not acknowledged: " + e.Error())
				return
			}
			os.Remove(f)
			p := voiceAI(vcfg, ev.Source, ev.State)
			if agentHook {
				p = codingVoice(vcfg, ev.Source, ev.State, hookNote)
			}
			pause := autonomousEventPause(ev.Source, ev.State, p)
			processedEvent = pause > 0
			if processedEvent {
				deferAutonomous(pause, "event "+ev.Source+"/"+ev.State)
			}
			reactions.external(time.Now(), ev.Source, ev.State)
			personality.event(time.Now(), ev.Source, ev.State)
			autonomy.event(time.Now(), ev.Source, ev.State)
			_ = submitVoice(p)
			mu.Lock()
			if logFile != nil {
				fmt.Fprintln(logFile, time.Now().Format(time.RFC3339), "EVENT ACK", ev.Source, ev.State)
			}
			mu.Unlock()
			break
		}
		if !processedEvent && extended && len(events()) == 0 && reactionFailure == "" {
			sample := reactionInput(ct, gt)
			state, reason := reactions.step(time.Now(), sample)
			activity := displayMode
			if displayMode == "coding" && len(reactions.ai) == 0 {
				activity = "coding-idle"
			}
			personality.observe(time.Now(), activity, sample.Idle, sample.IdleKnown)

			localMemory.observe(time.Now(), activity, sample.Game)
			setReactionInfo(configInfo + " | " + reason)
			if state != "" {
				p := voiceReaction(vcfg, state, reason)
				if pause := autonomousReactionPause(state, p); pause > 0 {
					deferAutonomous(pause, "reaction "+state+": "+reason)
				}
				if e := command(h, "home event local "+state, "NOVA EVENT: local "+state); e != nil {
					reactionFailure = "Automatic reaction ACK lost; reconnecting: " + e.Error()
					setReactionInfo(reactionFailure)
					mu.Lock()
					if logFile != nil {
						fmt.Fprintln(logFile, time.Now().Format(time.RFC3339), reactionFailure)
					}
					mu.Unlock()
					return
				} else {
					mu.Lock()
					if logFile != nil {
						fmt.Fprintln(logFile, time.Now().Format(time.RFC3339), "REACTION ACK", state, reason)
					}
					mu.Unlock()
					personality.event(time.Now(), "local", state)
					if visualReady && state == "warning" {
						if kind := visualAlertKind(reason); kind != 0 {
							visualWire.exchange(h, "alert", strconv.Itoa(kind))
						}
					}
					text := ""
					if vcfg.Language == "en" || vcfg.Language == "da" {
						text = reactionSpeechLang(p, ct, gt, gameFPS(), vcfg.Language)
					}
					_ = submitVoiceText(p, text)
				}
			}
			// Low-priority commentary uses the existing confirmed activity and metrics.
			now := time.Now()
			autoMode := activity
			as := autonomousSample{mode: autoMode, game: sample.Game, idle: sample.Idle, idleKnown: sample.IdleKnown, fps: sample.FPS,
				warning: reactions.cpu.active || reactions.gpu.active || reactions.fps.active || ct >= reactions.cfg.CPUWarning || gt >= reactions.cfg.GPUWarning || (sample.Game != "" && sample.FPS >= 0 && sample.FPS < reactions.cfg.LowFPS),
				sleep:   reactions.mode == "sleep" || (sample.IdleKnown && sample.Idle >= time.Duration(reactions.cfg.IdleMinutes)*time.Minute)}
			autonomy.observe(now, as)
			if as.warning {
				deferAutonomous(20*time.Second, "active hardware warning")
			} else if as.sleep || autonomy.asleep {
				deferAutonomous(20*time.Second, "sleep mode")
			}
			cfg, mood, _ := personality.snapshot(now)
			if visualReady && currentVisualConfig().night(now) && cfg.Initiative > 30 {
				cfg.Initiative = 30
			}
			block := autonomy.sampleBlock(as, cfg, vcfg)
			switch {
			case !reactions.cfg.Enabled:
				block = "Automatic reactions disabled in Settings"
			case reactionFailure != "":
				block = reactionFailure
			case !dynReady:
				block = "Dynamic display voice not ready"
			case state != "" && autonomousReactionPause(state, voiceReaction(vcfg, state, reason)) > 0:
				block = "Automatic reaction: " + state
			case len(events()) > 0:
				block = "AI/manual event queue has priority"
			}
			if block == "" {
				block = autoSpeechBlock()
			}
			test := false
			select {
			case requested := <-autoTestRequests:
				if now.Sub(requested) > 30*time.Second {
					setAutoTestInfo("Expired; try again")
				} else {
					test = true
				}
			default:
			}
			if block != "" {
				setAutoDecision(block)
				if test {
					setAutoTestInfo("Blocked: " + block)
				}
			} else if test {
				if submitAutonomous("test", novaText(vcfg.Language, "Autonomous voice test. I can speak on my own, boss.")) {
					setAutoTestInfo("Queued in autonomous voice engine")
					setAutoDecision("Autonomous test queued")
					autonomy.last = now // do not immediately follow a test with an unsolicited comment
				} else {
					setAutoTestInfo("Queue busy; retry")
				}
			} else if key := autonomy.candidate(now, as, cfg, vcfg); key != "" {
				autonomy.lastAttempt = now
				autonomy.lang = vcfg.Language
				if text := autonomy.phrase(cfg, mood, key); text != "" && submitAutonomous(key, text) {
					autonomy.commit(now, key)
					setAutoDecision("Queued: " + key)
				} else {
					setAutoDecision("Queue busy or phrase unavailable")
				}
			} else {
				setAutoDecision(autonomy.waitingReason(now, as))
			}
		} else if !extended {
			setReactionInfo("Automatic reactions unavailable in legacy metrics mode")
			setAutoDecision("Legacy metrics mode; extended firmware required")
		} else if reactionFailure != "" {
			setAutoDecision(reactionFailure)
		} else {
			setAutoDecision("AI/manual events being processed")
		}
		// Only this worker accesses the COM handle. Speech uses the existing queue.
		if moodReady && len(events()) == 0 && moodSyncSpeechIdle() {
			now := time.Now()
			_, mood, _ := personality.snapshot(now)
			if w, due := moodWire.due(now, mood); due {
				e := command(h, w.text, w.ack)
				moodWire.result(time.Now(), mood, e == nil)
				if e == nil {
					setEmotionInfo("Last accepted by display: " + mood)
				} else {
					setEmotionInfo("Mood sync retry: " + e.Error())
				}
			}
		}
		// Keep the same metrics cadence but service speech while waiting for the next sample.
		nextSample := time.Now().Add(3 * time.Second)
		for {
			pulseSerial()
			if recoveryReconnect.Swap(false) {
				set("Manual display reconnect")
				return
			}
			if touchReady {
				touchWire.tick(h)
			}
			nativePortTick(h, nativeReady, dynReady, &nativeConfig)
			if visualReady {
				visualWire.tick(h, time.Now())
			}
			if touchReady {
				mirrorWire.tick(h)
			}
			if !time.Now().Before(nextSample) {
				break
			}
			gap := 100 * time.Millisecond
			if mirrorWanted.Load() && mirrorWire.stream {
				gap = 25 * time.Millisecond
			}
			if !wait(gap) {
				return
			}
		}
	}
}

// Win32 tray; no console, no external runtime.
type WndClass struct {
	Style                              uint32
	Proc                               uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background uintptr
	MenuName, ClassName                *uint16
}
type Point struct{ X, Y int32 }
type Msg struct {
	Hwnd           uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	Pt             Point
	Private        uint32
}
type Notify struct {
	Size                uint32
	Hwnd                uintptr
	ID, Flags, Callback uint32
	Icon                uintptr
	Tip                 [128]uint16
	State, StateMask    uint32
	Info                [256]uint16
	Version             uint32
	InfoTitle           [64]uint16
	InfoFlags           uint32
	Guid                [16]byte
	BalloonIcon         uintptr
}

var nid Notify
var taskbar uint32

func tray() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	inst, _, _ := call(k, "GetModuleHandleW", 0)
	name, _ := syscall.UTF16PtrFromString("NOVABridgeWindow")
	ic := novaIcon(inst, true)
	wc := WndClass{Proc: syscall.NewCallback(wndproc), Instance: inst, Icon: novaIcon(inst, false), ClassName: name}
	r, _, e := call(u, "RegisterClassW", uintptr(unsafe.Pointer(&wc)))
	if r == 0 {
		msg("RegisterClass: " + e.Error())
		return
	}
	hwnd, _, e = call(u, "CreateWindowExW", 0, uintptr(unsafe.Pointer(name)), ptr("NOVA Bridge"), 0, 0, 0, 0, 0, 0, 0, inst, 0)
	if hwnd == 0 {
		msg("CreateWindow: " + e.Error())
		return
	}
	tb, _, _ := call(u, "RegisterWindowMessageW", ptr("TaskbarCreated"))
	taskbar = uint32(tb)
	nid = Notify{Size: uint32(unsafe.Sizeof(Notify{})), Hwnd: hwnd, ID: 1, Flags: 7, Callback: 0x8001, Icon: ic}
	rHot, _, _ := call(u, "RegisterHotKey", hwnd, 501, 0x4003, 0x4e)
	hotkeyRegistered = rHot != 0
	defer call(u, "UnregisterHotKey", hwnd, 501)
	pulseUI()
	call(u, "SetTimer", hwnd, 502, 2000, 0)
	defer call(u, "KillTimer", hwnd, 502)
	copy(nid.Tip[:], syscall.StringToUTF16("NOVA v"+updateVersion+" - Control Center"))
	call(sh, "Shell_NotifyIconW", 0, uintptr(unsafe.Pointer(&nid)))
	var m Msg
	for {
		v, _, _ := call(u, "GetMessageW", uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(v) <= 0 {
			break
		}
		if settingsWindow != 0 {
			handled, _, _ := call(u, "IsDialogMessageW", settingsWindow, uintptr(unsafe.Pointer(&m)))
			if handled != 0 {
				continue
			}
		}
		call(u, "TranslateMessage", uintptr(unsafe.Pointer(&m)))
		call(u, "DispatchMessageW", uintptr(unsafe.Pointer(&m)))
	}
	call(sh, "Shell_NotifyIconW", 2, uintptr(unsafe.Pointer(&nid)))
}
func wndproc(h uintptr, m uint32, w, l uintptr) uintptr {
	if taskbar != 0 && m == taskbar {
		call(sh, "Shell_NotifyIconW", 0, uintptr(unsafe.Pointer(&nid)))
		return 0
	}
	switch m {
	case 0x0113:
		if w == 502 {
			pulseUI()
			return 0
		}
	case 0x0011: // WM_QUERYENDSESSION
		return 1
	case 0x0016: // WM_ENDSESSION
		if w != 0 {
			recoveryExitIntent("exit")
			call(u, "DestroyWindow", h)
		}
		return 0
	case 0x0312:
		if w == 501 {
			listenerStart("once")
		}
		return 0
	case 0x8001:
		if l == 0x205 {
			menu(h)
		} else if l == 0x203 {
			showSettings(h, 0)
		}
		return 0
	case 0x0002:
		call(u, "PostQuitMessage", 0)
		return 0
	}
	r, _, _ := call(u, "DefWindowProcW", h, uintptr(m), w, l)
	return r
}

var restartBridge bool

func menu(h uintptr) {
	m, _, _ := call(u, "CreatePopupMenu")
	if m == 0 {
		return
	}
	defer call(u, "DestroyMenu", m)
	entries := []struct {
		id    uintptr
		label string
	}{{1, "Open NOVA Control Center..."}, {0, ""}, {2, "Speak with Heart..."}, {3, listenerLabel()}, {4, "Listen once (Ctrl+Alt+N)"}, {5, voiceMuteLabel()}, {0, ""}, {6, "Exit"}}
	for _, e := range entries {
		if e.id == 0 {
			call(u, "AppendMenuW", m, 0x800, 0, 0)
		} else {
			call(u, "AppendMenuW", m, 0, e.id, ptr(e.label))
		}
	}
	var p Point
	call(u, "GetCursorPos", uintptr(unsafe.Pointer(&p)))
	call(u, "SetForegroundWindow", h)
	id, _, _ := call(u, "TrackPopupMenu", m, 0x100|2, uintptr(p.X), uintptr(p.Y), 0, h, 0)
	call(u, "PostMessageW", h, 0, 0, 0)
	switch id {
	case 1:
		showSettings(h, 0)
	case 2:
		showSpeakWindow(h)
	case 3:
		listenerToggle()
	case 4:
		listenerStart("once")
	case 5:
		if e := toggleVoiceMute(); e != nil {
			msg(e.Error())
		}
	case 6:
		if settingsSaving {
			return
		}
		call(u, "DestroyWindow", h)
	}
}
