//go:build windows

package main

import (
	"os"
	"path/filepath"
	"time"
)

// claudeWrapperGuard keeps claudeCode.claudeProcessWrapper in the VS Code user
// settings so new Claude sessions keep reporting 5H/Week usage. It only adds
// the line when it is missing. Opt out: create "claude-wrapper-guard.off" in
// the NOVA Bridge data folder.
func claudeWrapperGuard() {
	defer wg.Done()
	exe, e := os.Executable()
	if e != nil {
		return
	}
	wrapper := filepath.Join(filepath.Dir(exe), "NOVA-Claude-Wrapper.exe")
	settings := filepath.Join(os.Getenv("APPDATA"), "Code", "User", "settings.json")
	check := func() {
		if _, e := os.Stat(filepath.Join(root, "claude-wrapper-guard.off")); e == nil {
			return
		}
		if _, e := os.Stat(wrapper); e != nil {
			return
		}
		st, e := os.Stat(settings)
		if e != nil || st.Size() > 1<<20 {
			return // VS Code not set up for this user, or an unexpected file
		}
		old, e := os.ReadFile(settings)
		if e != nil {
			return
		}
		next, changed := ensureClaudeWrapper(old, wrapper)
		if !changed {
			return
		}
		_ = os.MkdirAll(filepath.Join(root, "settings-backup"), 0700)
		_ = os.WriteFile(filepath.Join(root, "settings-backup", "vscode-settings-"+time.Now().Format("20060102-150405")+".json"), old, 0600)
		tmp := settings + ".nova-tmp"
		if e := os.WriteFile(tmp, next, st.Mode().Perm()); e != nil {
			return
		}
		if e := os.Rename(tmp, settings); e != nil {
			_ = os.Remove(tmp)
			modeLog("CLAUDE WRAPPER restore failed: " + e.Error())
			return
		}
		modeLog("CLAUDE WRAPPER setting was missing in VS Code settings; restored (usage tracking)")
	}
	check()
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			check()
		}
	}
}
