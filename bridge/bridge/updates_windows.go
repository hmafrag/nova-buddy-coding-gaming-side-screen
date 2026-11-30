//go:build windows

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const wmUpdateReady = 0x8053

var updateState struct {
	sync.Mutex
	status string
	busy   bool
}
var updateResult = make(chan error, 1)

type updateRequest struct {
	Rollback bool   `json:"rollback"`
	Manifest []byte `json:"manifest,omitempty"`
}
type updateHistory struct{ Current, Previous, PreviousSHA string }

func updateConfigPath() string  { return filepath.Join(root, "updates.json") }
func updateHistoryPath() string { return filepath.Join(root, "update-history.json") }
func readUpdateJSON(p string, v any) error {
	f, e := os.Open(p)
	if e != nil {
		return e
	}
	defer f.Close()
	b, e := readBounded(f, 256*1024)
	if e != nil {
		return e
	}
	return json.Unmarshal(b, v)
}
func loadUpdateConfig() (updateConfig, error) {
	c := updateConfig{Channel: "stable"}
	e := readUpdateJSON(updateConfigPath(), &c)
	return c, e
}
func updateStatusText() string {
	updateState.Lock()
	defer updateState.Unlock()
	if updateState.status == "" {
		return "No publisher feed configured or checked.\r\nConfigure a trusted manifest and public key below. Updates require confirmation."
	}
	return strings.ReplaceAll(updateState.status, "\n", "\r\n")
}
func setUpdateStatus(s string) { updateState.Lock(); updateState.status = s; updateState.Unlock() }
func updateBegin() bool {
	updateState.Lock()
	defer updateState.Unlock()
	if updateState.busy {
		return false
	}
	updateState.busy = true
	return true
}
func updateEnd() { updateState.Lock(); updateState.busy = false; updateState.Unlock() }
func runUpdateCheck(c updateConfig) {
	if !updateBegin() {
		return
	}
	defer updateEnd()
	setUpdateStatus("Checking signed manifest...")
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	r, _, e := checkRelease(ctx, c)
	if e != nil {
		setUpdateStatus("Check failed: " + e.Error())
		return
	}
	if !newerVersion(r.Version, updateVersion) {
		setUpdateStatus("Up to date on this channel. Latest signed release: " + r.Version)
		return
	}
	setUpdateStatus("Verified update available: " + r.Version + " (" + r.Channel + ")\n" + r.Notes + "\nFirmware remains unchanged. Install requires confirmation.")
}
func updateWorker() {
	defer wg.Done()
	if !wait(8 * time.Second) {
		return
	}
	for {
		if c, e := loadUpdateConfig(); e == nil && automaticUpdateAllowed(c) {
			runUpdateCheck(c)
		}
		if !wait(6 * time.Hour) {
			return
		}
	}
}
func ccUpdatesPage() {
	c, _ := loadUpdateConfig()
	pageTitle(10, "Updates", "Signed Bridge updates. Firmware is never flashed automatically.")
	label(10, "GitHub repository URL, HTTPS manifest or local path", 200, 90, 530, 23)
	edit(10, "updatefeed", c.Feed, 200, 115, 530, 25)
	label(10, "Trusted publisher public key (64 hex characters)", 200, 146, 530, 22)
	edit(10, "updatekey", c.Key, 200, 170, 530, 25)
	label(10, "Release channel", 200, 205, 170, 24)
	x := combo(10, "updatechannel", 375, 201, 155)
	uiAdd(x, "Stable")
	uiAdd(x, "Beta")
	if c.Channel == "beta" {
		uiSelect(x, 1)
	} else {
		uiSelect(x, 0)
	}
	checkbox(10, "updateauto", "Check GitHub automatically every 6 hours", c.Automatic, 200, 235, 530)
	btn(10, "Save update source", 200, 270, 173, 230)
	btn(10, "Check now", 383, 270, 160, 231)
	btn(10, "Install update", 553, 270, 177, 232)
	uiControl(10, "updatestatus", "EDIT", updateStatusText(), wsChild|wsTab|0x00800000|0x00200000|0x0800|0x0004|0x0040, 200, 312, 530, 151, 0)
	btn(10, "Roll back Bridge", 200, 473, 173, 233)
	label(10, "Rollback preserves your current memory and settings. Firmware and dependencies are not replaced.", 200, 510, 530, 36)
}
func ccUpdateSave() (updateConfig, error) {
	c := updateConfig{Feed: strings.TrimSpace(uiText(settingsControls["updatefeed"])), Key: strings.ToLower(strings.TrimSpace(uiText(settingsControls["updatekey"]))), Channel: "stable", Automatic: uiChecked(settingsControls["updateauto"])}
	if uiSelected(settingsControls["updatechannel"]) == 1 {
		c.Channel = "beta"
	}
	if e := validateUpdateConfig(c); e != nil {
		return c, e
	}
	if c.Automatic && githubRepository(c.Feed) == "" {
		return c, fmt.Errorf("Automatic checks require a GitHub repository URL. Uncheck automatic checks for a local or custom manifest.")
	}
	old, _ := loadUpdateConfig()
	if old.Key != c.Key {
		if r, _, _ := call(u, "MessageBoxW", settingsWindow, ptr("Trust this publisher key? Only use a key you obtained independently from the publisher.\n\n"+c.Key), ptr("NOVA update trust"), 0x24); r != 6 {
			return c, fmt.Errorf("Trust change canceled")
		}
	}
	if e := writeUpdateJSON(updateConfigPath(), c); e != nil {
		return c, e
	}
	return c, nil
}
func ccRefreshUpdate() {
	if h := settingsControls["updatestatus"]; h != 0 {
		v := updateStatusText()
		if uiText(h) != v {
			uiSet(h, v)
		}
	}
}
func ccUpdateCheck() {
	c, e := ccUpdateSave()
	if e != nil {
		uiError(e)
		return
	}
	go runUpdateCheck(c)
}
func updateStagePath(r releaseInfo) string {
	return filepath.Join(root, "update-stage-"+r.SHA256+".exe")
}
func stageUpdate(c updateConfig) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 95*time.Second)
	defer cancel()
	r, b, e := checkRelease(ctx, c)
	if e != nil {
		return nil, e
	}
	if !newerVersion(r.Version, updateVersion) {
		return nil, fmt.Errorf("no newer release on selected channel")
	}
	setUpdateStatus("Downloading verified release " + r.Version + "...")
	p, e := updateRead(ctx, releaseLocation(c, r), updateMaxEXE)
	if e != nil {
		return nil, e
	}
	if e = verifyPayload(p, r); e != nil {
		return nil, e
	}
	f, e := os.CreateTemp(root, ".update-payload-")
	if e != nil {
		return nil, e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(p)
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		return nil, e
	}
	if e = os.Rename(f.Name(), updateStagePath(r)); e != nil {
		return nil, e
	}
	return b, nil
}
func ccUpdateInstall(rollback bool) {
	if !updateBegin() {
		uiError(fmt.Errorf("Another update operation is running"))
		return
	}
	var c updateConfig
	var e error
	if !rollback {
		c, e = ccUpdateSave()
		if e != nil {
			updateEnd()
			uiError(e)
			return
		}
	}
	q := "Download the latest signed Bridge update, back up settings, then restart NOVA? Firmware stays unchanged."
	if rollback {
		q = "Return to the previous verified Bridge executable? Current settings and memory will be kept. Firmware stays unchanged."
	}
	if r, _, _ := call(u, "MessageBoxW", settingsWindow, ptr(q), ptr("NOVA update"), 0x24); r != 6 {
		updateEnd()
		return
	}
	h := settingsWindow
	settingsSaving = true
	call(u, "EnableWindow", h, 0)
	setUpdateStatus("Preparing update and backup...")
	go func() {
		defer updateEnd()
		req := updateRequest{Rollback: rollback}
		var e error
		if rollback {
			_, e = rollbackTarget()
		} else {
			req.Manifest, e = stageUpdate(c)
		}
		if e == nil {
			recoveryMu.Lock()
			e = localMemory.flush()
			if e == nil {
				_, enabled, _ := localMemory.status(time.Now())
				_, e = snapshotRecovery(root, time.Now(), enabled)
			}
			recoveryMu.Unlock()
		}
		if e == nil {
			if recoveryPulsePath == "" {
				e = fmt.Errorf("watchdog not active")
			} else {
				e = writeUpdateJSON(recoveryPulsePath+".update", req)
			}
		}
		updateResult <- e
		call(u, "PostMessageW", h, wmUpdateReady, 0, 0)
	}()
}
func ccUpdateFinished(h uintptr) {
	select {
	case e := <-updateResult:
		settingsSaving = false
		call(u, "EnableWindow", h, 1)
		if e != nil {
			setUpdateStatus("Update failed: " + e.Error())
			uiError(e)
			return
		}
		setUpdateStatus("Update ready; stopping Bridge safely...")
		call(u, "DestroyWindow", h)
		call(u, "DestroyWindow", hwnd)
	default:
	}
}
func rollbackTarget() (string, error) {
	var r updateHistory
	if e := readUpdateJSON(updateHistoryPath(), &r); e != nil {
		return "", fmt.Errorf("no rollback record: %w", e)
	}
	exe, e := os.Executable()
	if e != nil {
		return "", e
	}
	if !strings.EqualFold(filepath.Base(exe), r.Current) || !releaseFilePattern.MatchString(r.Previous) || !hashPattern.MatchString(r.PreviousSHA) {
		return "", fmt.Errorf("rollback record does not match this build")
	}
	p := filepath.Join(filepath.Dir(exe), r.Previous)
	hash, e := fileSHA(p)
	if e != nil || hash != r.PreviousSHA {
		return "", fmt.Errorf("previous executable failed integrity check")
	}
	return p, nil
}
func installUpdateTarget(req updateRequest, exe string) (string, error) {
	if req.Rollback {
		return rollbackTarget()
	}
	c, e := loadUpdateConfig()
	if e != nil {
		return "", e
	}
	r, e := verifiedRelease(req.Manifest, c)
	if e != nil || !newerVersion(r.Version, updateVersion) {
		return "", fmt.Errorf("update manifest no longer valid or newer: %v", e)
	}
	p := updateStagePath(r)
	f, e := os.Open(p)
	if e != nil {
		return "", e
	}
	b, e := readBounded(f, updateMaxEXE)
	f.Close()
	if e != nil {
		return "", e
	}
	if e = verifyPayload(b, r); e != nil {
		return "", e
	}
	dest := filepath.Join(filepath.Dir(exe), "NOVA-Bridge-"+r.Version+"-"+r.SHA256[:12]+".exe")
	if h, e := fileSHA(dest); e == nil {
		if h != r.SHA256 {
			return "", fmt.Errorf("existing executable conflicts with signed update")
		}
	} else {
		if !os.IsNotExist(e) {
			return "", e
		}
		f, e := os.CreateTemp(filepath.Dir(exe), ".nova-install-")
		if e != nil {
			return "", e
		}
		defer os.Remove(f.Name())
		_, e = f.Write(b)
		if e == nil {
			e = f.Sync()
		}
		ce := f.Close()
		if e == nil {
			e = ce
		}
		if e != nil {
			return "", e
		}
		if e = os.Rename(f.Name(), dest); e != nil {
			return "", e
		}
	}
	_ = os.Remove(p)
	return dest, nil
}

// Runs in the supervisor after the child and its job have exited. Never overwrite the running build.
func updateHandoff(p, exe string, mutex *uintptr) bool {
	var req updateRequest
	path := p + ".update"
	e := readUpdateJSON(path, &req)
	_ = os.Remove(path)
	if e != nil {
		return false
	}
	target, e := installUpdateTarget(req, exe)
	if e != nil {
		recoveryLog("Update rejected: " + e.Error())
		msg("NOVA update failed: " + e.Error() + ". Start the previous build.")
		return false
	}
	hash, e := fileSHA(exe)
	if e != nil {
		msg(e.Error())
		return false
	}
	history := updateHistory{Current: filepath.Base(target), Previous: filepath.Base(exe), PreviousSHA: hash}
	if e = writeUpdateJSON(updateHistoryPath(), history); e != nil {
		msg(e.Error())
		return false
	}
	entry, present, e := startupEntry()
	if e != nil {
		msg(e.Error())
		return false
	}
	changed := present && strings.EqualFold(strings.Trim(entry, `"`), exe)
	if changed {
		if _, e = hidden("reg.exe", "add", `HKCU\`+runKey, "/v", "NOVA Bridge", "/t", "REG_SZ", "/d", `"`+target+`"`, "/f"); e != nil {
			msg(e.Error())
			return false
		}
	}
	releaseSupervisorMutex(mutex)
	if e = exec.Command(target).Start(); e != nil {
		if changed {
			_, _ = hidden("reg.exe", "add", `HKCU\`+runKey, "/v", "NOVA Bridge", "/t", "REG_SZ", "/d", entry, "/f")
		}
		recoveryLog("Update start failed: " + e.Error())
		msg("New build could not start; opening previous build.")
		_ = exec.Command(exe).Start()
	} else {
		recoveryLog("Bridge handoff: " + filepath.Base(target))
	}
	return true
}
