//go:build windows

package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var games = map[string]string{"hl.exe": "Counter-Strike 1.6", "cstrike.exe": "Counter-Strike 1.6", "pioneergame.exe": "ARC Raiders", "pioneergame-d.exe": "ARC Raiders", "pioneergame-e.exe": "ARC Raiders", "pioneergame-win64-shipping.exe": "ARC Raiders", "cs2.exe": "Counter-Strike 2", "fortniteclient-win64-shipping.exe": "Fortnite", "valorant-win64-shipping.exe": "VALORANT", "gta5.exe": "GTA V", "gta5_enhanced.exe": "GTA V Enhanced", "league of legends.exe": "League of Legends"}
var gamingMu sync.Mutex
var gamingFPS = -1
var gamingAt time.Time
var gamingInfo = "Starting"
var gamingLast = "No capture yet"
var gameSessionMu sync.Mutex
var gameSessionHandle syscall.Handle
var gameSessionPID uint32
var gameSessionName string
var gameSessionStart time.Time
var gamingLow = -1

func activeGame() (uint32, string) {
	pid, name := foregroundGame()
	gameSessionMu.Lock()
	defer gameSessionMu.Unlock()
	if gameSessionHandle != 0 {
		var code uint32
		ok, _, _ := call(k, "GetExitCodeProcess", uintptr(gameSessionHandle), uintptr(unsafe.Pointer(&code)))
		if ok == 0 || code != 259 {
			syscall.CloseHandle(gameSessionHandle)
			gameSessionHandle = 0
			gameSessionPID = 0
			gameSessionName = ""
			gameSessionStart = time.Time{}
			setGaming(-1, "Game session ended", false)
		}
	}
	if pid != 0 && (gameSessionHandle == 0 || pid != gameSessionPID) {
		h, _, _ := call(k, "OpenProcess", 0x1000, 0, uintptr(pid))
		if h != 0 {
			if gameSessionHandle != 0 {
				syscall.CloseHandle(gameSessionHandle)
			}
			gameSessionHandle = syscall.Handle(h)
			gameSessionPID = pid
			gameSessionName = name
			gameSessionStart = time.Now()
			setGaming(-1, "Game session changed", false)
		} else {
			return pid, name
		}
	}
	return gameSessionPID, gameSessionName
}
func gameMinutes() int {
	gameSessionMu.Lock()
	defer gameSessionMu.Unlock()
	if gameSessionStart.IsZero() {
		return -1
	}
	n := int(time.Since(gameSessionStart) / time.Minute)
	if n > 9999 {
		n = 9999
	}
	return n
}
func gameLowFPS() int {
	gamingMu.Lock()
	defer gamingMu.Unlock()
	if time.Since(gamingAt) > 15*time.Second {
		return -1
	}
	return gamingLow
}

func setGaming(fps int, info string, record bool) {
	gamingMu.Lock()
	defer gamingMu.Unlock()
	gamingFPS = fps
	if fps < 0 {
		gamingLow = -1
	}
	gamingAt = time.Now()
	gamingInfo = info
	if record {
		gamingLast = gamingAt.Format("15:04:05") + " | " + info
	}
}
func gameFPS() int {
	gamingMu.Lock()
	defer gamingMu.Unlock()
	if time.Since(gamingAt) > 15*time.Second {
		return -1
	}
	return gamingFPS
}
func gamingStatus() string {
	gamingMu.Lock()
	defer gamingMu.Unlock()
	return gamingInfo + "\nLast capture: " + gamingLast + "\nGame list: " + filepath.Join(root, "games.json")
}
func foregroundGame() (uint32, string) {
	h, _, _ := call(u, "GetForegroundWindow")
	if h == 0 {
		return 0, ""
	}
	var pid uint32
	call(u, "GetWindowThreadProcessId", h, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return 0, ""
	}
	proc, _, _ := call(k, "OpenProcess", 0x1000, 0, uintptr(pid))
	if proc == 0 {
		return 0, ""
	}
	defer syscall.CloseHandle(syscall.Handle(proc))
	buf := make([]uint16, 32768)
	n := uint32(len(buf))
	ok, _, _ := call(k, "QueryFullProcessImageNameW", proc, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	if ok == 0 {
		return 0, ""
	}
	name := strings.ToLower(filepath.Base(syscall.UTF16ToString(buf[:n])))
	if b, e := os.ReadFile(filepath.Join(root, "games.json")); e == nil && len(b) <= 65536 {
		if custom, err := parseCustomGames(b); err == nil {
			if v, ok := custom[name]; ok {
				return pid, v
			}
		}
	}
	if v, ok := games[name]; ok {
		return pid, v
	}
	return 0, ""
}

// logGamingChange writes FPS capture state changes (not every sample) to bridge.log.
func logGamingChange(last, now string) string {
	if now == last {
		return last
	}
	mu.Lock()
	if logFile != nil {
		fmt.Fprintln(logFile, time.Now().Format(time.RFC3339), "GAMING", now)
	}
	mu.Unlock()
	return now
}

// cleanupStaleFPSSessions stops ETW sessions left by earlier Bridges ("NOVA-FPS-<pid>").
// Only sessions with NOVA's own name prefix are touched.
func cleanupStaleFPSSessions(engine string) {
	out, e := exec.Command("logman", "query", "-ets").Output()
	if e != nil {
		return
	}
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) == 0 || !staleFPSSession(f[0]) {
			continue
		}
		cmd := exec.Command(engine, "--session_name", f[0], "--terminate_existing_session")
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
		if cmd.Run() == nil {
			logGamingChange("", "stopped stale ETW session "+f[0])
		}
	}
}
func gamingWorker() {
	defer wg.Done()
	self, e := os.Executable()
	if e != nil {
		setGaming(-1, e.Error(), true)
		return
	}
	engine := filepath.Join(filepath.Dir(self), "PresentMon.exe")
	// v0.9.9: one fixed session name. A Bridge that was killed mid-capture used to
	// leave its per-PID ETW session running, which starved every later capture
	// ("ETW events were lost", no frames). --stop_existing_session now reclaims it.
	session := "NOVA-FPS"
	cleanupStaleFPSSessions(engine)
	lastLogged := ""
	for {
		select {
		case <-stop:
			return
		default:
		}
		if _, e := os.Stat(engine); e != nil {
			setGaming(-1, "PresentMon.exe missing beside Bridge", true)
			if !wait(5 * time.Second) {
				return
			}
			continue
		}
		pid, name := activeGame()
		if pid == 0 {
			setGaming(-1, "Idle - no supported foreground game", false)
			if !wait(time.Second) {
				return
			}
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		cmd := exec.CommandContext(ctx, engine, "--process_id", fmt.Sprint(pid), "--session_name", session, "--stop_existing_session", "--timed", "3", "--terminate_after_timed", "--output_stdout", "--no_console_stats", "--v1_metrics", "--no_track_gpu", "--no_track_input", "--no_track_display")
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		b, err := cmd.Output()
		cancel()
		if err != nil {
			detail := strings.TrimSpace(stderr.String())
			if len(detail) > 400 {
				detail = detail[:400]
			}
			setGaming(-1, name+": "+err.Error()+" "+detail, true)
			lastLogged = logGamingChange(lastLogged, "FPS capture failed for "+name+": "+err.Error())
			if !wait(5 * time.Second) {
				return
			}
			continue
		}
		current, _ := activeGame()
		if current != pid {
			setGaming(-1, "Idle - foreground changed", false)
			continue
		}
		fps, low, err := presentedFPSStats(bytes.NewReader(b), pid)
		if err != nil {
			setGaming(-1, name+": "+err.Error(), true)
			lastLogged = logGamingChange(lastLogged, "FPS unavailable for "+name+": "+err.Error())
		} else {
			lastLogged = logGamingChange(lastLogged, "FPS capture OK for "+name)
			setGaming(fps, fmt.Sprintf("Gaming: %s | %d presented FPS", name, fps), true)
			gamingMu.Lock()
			gamingLow = low
			gamingMu.Unlock()
		}
		if !wait(time.Second) {
			return
		}
	}
}
