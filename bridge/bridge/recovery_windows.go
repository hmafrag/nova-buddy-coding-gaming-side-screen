//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var recoveryUI, recoverySerial atomic.Int64
var recoveryIntent atomic.Value
var recoveryPulsePath string
var recoveryMu sync.Mutex
var pulseMu sync.Mutex
var recoveryLogMu sync.Mutex
var recoverySnapshotInfo = "Not created yet"
var sensorRecoveryInfo = "Waiting for sensor sample"
var recoverySnapshotRequest = make(chan struct{}, 1)
var recoveryReconnect atomic.Bool

func recoveryLog(s string) {
	recoveryLogMu.Lock()
	defer recoveryLogMu.Unlock()
	p := filepath.Join(root, "recovery.log")
	if i, e := os.Stat(p); e == nil && i.Size() > 1024*1024 {
		_ = os.Remove(p + ".previous")
		_ = os.Rename(p, p+".previous")
	}
	if f, e := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600); e == nil {
		fmt.Fprintln(f, time.Now().Format(time.RFC3339), s)
		f.Close()
	}
}
func recoveryStatus() string {
	recoveryMu.Lock()
	defer recoveryMu.Unlock()
	last := ""
	if b, e := os.ReadFile(filepath.Join(root, "watchdog-status.txt")); e == nil {
		last = string(b)
	}
	return "Recovery: " + last + "\nSensor recovery: " + sensorRecoveryInfo + "\nAutomatic snapshot: " + recoverySnapshotInfo + "\nSnapshots: " + filepath.Join(root, "auto-recovery")
}
func pulseUI()     { recoveryUI.Store(time.Now().UnixNano()) }
func pulseSerial() { recoverySerial.Store(time.Now().UnixNano()) }
func writePulse() {
	pulseMu.Lock()
	defer pulseMu.Unlock()
	if recoveryPulsePath == "" {
		return
	}
	s, _ := recoveryIntent.Load().(string)
	b, _ := json.Marshal(recoveryPulse{UI: recoveryUI.Load(), Serial: recoverySerial.Load(), Beat: time.Now().UnixNano(), Intent: s})
	tmp := recoveryPulsePath + ".tmp"
	if os.WriteFile(tmp, b, 0600) == nil {
		_ = os.Rename(tmp, recoveryPulsePath)
	}
}
func pulseWorker() {
	defer wg.Done()
	for {
		writePulse()
		if !wait(3 * time.Second) {
			return
		}
	}
}
func recoveryExitIntent(s string) { recoveryIntent.Store(s); writePulse() }
func recoveryBackupWorker() {
	defer wg.Done()
	t := time.NewTicker(6 * time.Hour)
	defer t.Stop()
	first := true
	for {
		if !first {
			select {
			case <-stop:
				return
			case <-t.C:
			case <-recoverySnapshotRequest:
			}
		}
		first = false
		recoveryMu.Lock()
		memoryErr := localMemory.flush()
		_, enabled, _ := localMemory.status(time.Now())
		p, e := snapshotRecovery(root, time.Now(), enabled && memoryErr == nil)
		if e == nil {
			recoverySnapshotInfo = filepath.Base(p)
			if memoryErr != nil {
				recoverySnapshotInfo += " (memory skipped: " + memoryErr.Error() + ")"
			}
		} else {
			recoverySnapshotInfo = e.Error()
		}
		recoveryMu.Unlock()
	}
}
func recoveryClearMemory() error {
	recoveryMu.Lock()
	defer recoveryMu.Unlock()
	if e := localMemory.clear(); e != nil {
		return e
	}
	return purgeRecoveryMemory(root)
}

// Only use a single existing NOVA Sensor task. Never change task permissions,
// install drivers, elevate, or terminate an already-running elevated task.
func recoverSensor() string {
	// Do not invoke an existing privileged task selected by wildcard. Keep sensor
	// reads functional; setup/repair of the sensor is an explicit user action.
	return "Sensor repair is manual in Security Preview; existing samples remain supported."
}

func sensorRecoveryStatus(s string) { recoveryMu.Lock(); sensorRecoveryInfo = s; recoveryMu.Unlock() }

// The supervisor owns a Windows job containing ONLY its own Bridge child and
// descendants. Closing the job terminates orphaned Vosk/Heart workers.
func newRecoveryJob() (uintptr, error) {
	j, _, e := call(k, "CreateJobObjectW", 0, 0)
	if j == 0 {
		return 0, e
	}
	// JOBOBJECT_EXTENDED_LIMIT_INFORMATION (amd64, 144 bytes), LimitFlags offset 16.
	var info [144]byte
	*(*uint32)(unsafe.Pointer(&info[16])) = 0x2000 // KILL_ON_JOB_CLOSE
	r, _, e := call(k, "SetInformationJobObject", j, 9, uintptr(unsafe.Pointer(&info[0])), uintptr(len(info)))
	if r == 0 {
		syscall.CloseHandle(syscall.Handle(j))
		return 0, e
	}
	return j, nil
}
func assignRecoveryJob(j uintptr, pid int) error {
	p, _, e := call(k, "OpenProcess", 0x0101, 0, uintptr(pid))
	if p == 0 {
		return e
	}
	defer syscall.CloseHandle(syscall.Handle(p))
	r, _, e := call(k, "AssignProcessToJobObject", j, p)
	if r == 0 {
		return e
	}
	return nil
}
func releaseSupervisorMutex(m *uintptr) {
	if *m != 0 {
		syscall.CloseHandle(syscall.Handle(*m))
		*m = 0
	}
}
func supervisor() {
	m, _, e := call(k, "CreateMutexW", 0, 0, ptr("Local\\NOVA-Recovery-Supervisor-v1"))
	if m == 0 {
		return
	}
	defer releaseSupervisorMutex(&m)
	if e == syscall.Errno(183) {
		return
	}
	// Do not launch over an older Bridge still running.
	h, _, _ := call(k, "OpenMutexW", 0x100000, 0, ptr("Local\\NOVA-Bridge-v1"))
	if h != 0 {
		syscall.CloseHandle(syscall.Handle(h))
		msg("Close the existing NOVA Bridge using Exit first.")
		return
	}
	exe, e := os.Executable()
	if e != nil {
		return
	}
	budget := restartBudget{}
	failures := 0
	for {
		j, e := newRecoveryJob()
		if e != nil {
			msg("NOVA watchdog could not create job: " + e.Error())
			return
		}
		f, e := os.CreateTemp(root, "watchdog-pulse-")
		if e != nil {
			syscall.CloseHandle(syscall.Handle(j))
			msg(e.Error())
			return
		}
		p := f.Name()
		f.Close()
		_ = os.Remove(p)
		// Child waits for a unique admission file; it cannot start helpers before job assignment.
		cmd := exec.Command(exe, "--recovery-child", p)
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
		if e = cmd.Start(); e != nil {
			syscall.CloseHandle(syscall.Handle(j))
			msg(e.Error())
			return
		}
		if e = assignRecoveryJob(j, cmd.Process.Pid); e == nil {
			e = os.WriteFile(p+".go", []byte("go"), 0600)
		}
		if e != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			syscall.CloseHandle(syscall.Handle(j))
			_ = os.Remove(p + ".go")
			msg("Watchdog could not safely supervise Bridge: " + e.Error())
			return
		}
		_ = os.WriteFile(filepath.Join(root, "watchdog-status.txt"), []byte(fmt.Sprintf("Watchdog active | Bridge PID %d | automatic restarts %d", cmd.Process.Pid, failures)), 0600)
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		t := time.NewTicker(5 * time.Second)
		monitor := pulseMonitor{}
		started := time.Now()
		var shutting time.Time
		reason := ""
		intent := ""
		var exitErr error
	loop:
		for {
			select {
			case exitErr = <-done:
				break loop
			case now := <-t.C:
				pulse, ok := readPulse(p)
				if ok && pulse.Intent != "" {
					if shutting.IsZero() {
						shutting = now
					}
					intent = pulse.Intent
					if now.Sub(shutting) < 90*time.Second {
						continue
					}
					reason = "shutdown exceeded 90s"
					_ = cmd.Process.Kill()
					exitErr = <-done
					break loop
				}
				if now.Sub(started) < 60*time.Second {
					continue
				}
				if reason = monitor.check(now, pulse, ok); reason != "" {
					_ = cmd.Process.Kill()
					exitErr = <-done
					break loop
				}
			}
		}
		t.Stop()
		if pulse, ok := readPulse(p); ok && pulse.Intent != "" {
			intent = pulse.Intent
		}
		syscall.CloseHandle(syscall.Handle(j))
		_ = os.Remove(p)
		_ = os.Remove(p + ".tmp")
		_ = os.Remove(p + ".go")
		action := recoveryAction(cmd.ProcessState.ExitCode(), intent)
		if action == "stop" {
			if cmd.ProcessState.ExitCode() == 0 && intent == "exit" && updateHandoff(p, exe, &m) {
				return
			}
			_ = os.Remove(p + ".update")
			recoveryLog("Normal exit; watchdog stopped")
			return
		}
		_ = os.Remove(p + ".update")
		if action == "restart" {
			recoveryLog("Settings restart")
			time.Sleep(time.Second)
			continue
		}
		if reason == "" {
			reason = fmt.Sprint(exitErr)
		}
		recoveryLog("Bridge recovery: " + reason)
		if !budget.allow(time.Now()) {
			_ = os.WriteFile(filepath.Join(root, "watchdog-status.txt"), []byte("Restart limit reached; see recovery.log"), 0600)
			msg("NOVA stopped after repeated failures. See recovery.log in NOVA settings folder.")
			return
		}
		failures++
		time.Sleep(recoveryDelay(failures))
	}
}
func recoveryChild(args []string) bool {
	if len(args) != 3 || args[1] != "--recovery-child" {
		return false
	}
	p := args[2]
	if filepath.Dir(p) != root || !strings.HasPrefix(filepath.Base(p), "watchdog-pulse-") {
		return false
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if _, e := os.Stat(p + ".go"); e == nil {
			recoveryPulsePath = p
			_ = os.Remove(p + ".go")
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	return false
}

// Keep nvidia-smi off the serial path. Missing or stale measurements remain unknown.
var gpuCache struct {
	sync.Mutex
	value       int
	temperature string
	ok          bool
	at          time.Time
}

func gpuWorker() {
	defer wg.Done()
	for {
		v, t, ok := queryGPU()
		gpuCache.Lock()
		gpuCache.value, gpuCache.temperature, gpuCache.ok, gpuCache.at = v, t, ok, time.Now()
		gpuCache.Unlock()
		if !wait(3 * time.Second) {
			return
		}
	}
}
func gpu() (int, string, bool) {
	gpuCache.Lock()
	defer gpuCache.Unlock()
	if !gpuCache.ok || time.Since(gpuCache.at) > 15*time.Second {
		return 0, "N/A", false
	}
	return gpuCache.value, gpuCache.temperature, true
}
