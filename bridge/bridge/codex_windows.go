//go:build windows

package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

var codexState = quotaState{info: "Starting"}
var codexRefresh = make(chan struct{}, 1)

func validCodexPath(p string) bool {
	if !filepath.IsAbs(p) || !strings.EqualFold(filepath.Base(p), "codex.exe") {
		return false
	}
	i, e := os.Stat(p)
	return e == nil && i.Mode().IsRegular()
}
func discoverCodex() (string, error) {
	// An optional explicit path is useful for nonstandard extension locations.
	if b, e := os.ReadFile(filepath.Join(root, "codex-path.txt")); e == nil {
		p := strings.Trim(strings.TrimSpace(strings.TrimPrefix(string(b), "\ufeff")), `"`)
		if validCodexPath(p) {
			return p, nil
		}
		return "", fmt.Errorf("codex-path.txt does not point to codex.exe")
	}
	// Same process-based discovery that worked for the previous manual test.
	out, _ := hidden("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", `Get-CimInstance Win32_Process -Filter "Name='codex.exe'" | Where-Object {$_.ExecutablePath} | ForEach-Object {$_.ExecutablePath}`)
	for _, line := range strings.Split(out, "\n") {
		p := strings.TrimSpace(line)
		if validCodexPath(p) {
			return p, nil
		}
	}
	home, _ := os.UserHomeDir()
	var candidates []string
	for _, base := range []string{filepath.Join(home, ".vscode", "extensions"), filepath.Join(home, ".vscode-insiders", "extensions")} {
		dirs, _ := filepath.Glob(filepath.Join(base, "openai.chatgpt-*"))
		for _, dir := range dirs {
			filepath.WalkDir(dir, func(p string, d os.DirEntry, e error) error {
				if e == nil && !d.IsDir() && validCodexPath(p) {
					candidates = append(candidates, p)
				}
				return nil
			})
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		a, ea := os.Stat(candidates[i])
		b, eb := os.Stat(candidates[j])
		return ea == nil && eb == nil && a.ModTime().After(b.ModTime())
	})
	if len(candidates) > 0 {
		return candidates[0], nil
	}
	if p, e := exec.LookPath("codex.exe"); e == nil && validCodexPath(p) {
		return p, nil
	}
	if b, e := os.ReadFile(filepath.Join(root, "codex-last-path.txt")); e == nil {
		p := strings.TrimSpace(string(b))
		if validCodexPath(p) {
			return p, nil
		}
	}
	return "", fmt.Errorf("Codex not found; open VS Code or set codex-path.txt")
}
func queryCodex(ctx context.Context, exe string) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "app-server")
	cmd.Dir, _ = os.UserHomeDir()
	cmd.Stderr = io.Discard
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	cmd.WaitDelay = 2 * time.Second
	in, e := cmd.StdinPipe()
	if e != nil {
		return Result{}, e
	}
	defer in.Close()
	out, e := cmd.StdoutPipe()
	if e != nil {
		return Result{}, e
	}
	defer out.Close()
	if e = cmd.Start(); e != nil {
		return Result{}, e
	}
	r, e := rpc(in, out)
	deadline := ctx.Err()
	in.Close()
	cancel()
	cmd.Wait()
	if deadline != nil {
		return Result{}, deadline
	}
	return r, e
}
func codexWorker() {
	defer wg.Done()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-stop:
			cancel()
		case <-ctx.Done():
		}
	}()
	for {
		if ctx.Err() != nil {
			return
		}
		delay := 5 * time.Minute
		p, e := discoverCodex()
		if e == nil {
			var r Result
			r, e = queryCodex(ctx, p)
			if e == nil {
				now := time.Now()
				_ = os.WriteFile(filepath.Join(root, "codex-last-path.txt"), []byte(p), 0600)
				v := quotaReadings(r, now)
				codexState.update(v, now, "Automatic / connected")
				if len(v) == 0 {
					codexState.failure("No matching 5h or weekly quota returned")
					delay = time.Minute
				}
			}
		}
		if e != nil {
			codexState.failure("Refresh failed: " + e.Error())
			delay = time.Minute
		}
		// Coalesce a queued manual refresh, with a minimum interval to avoid request bursts.
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		case <-codexRefresh:
			timer.Stop()
			if !wait(3 * time.Second) {
				return
			}
		}
	}
}
func codexStatus() string {
	a, b, info, last := preferredCodex(time.Now())
	stamp := "Never"
	if !last.IsZero() {
		stamp = last.Local().Format("2006-01-02 15:04:05")
	}
	return fmt.Sprintf("Codex automatic usage\n5h remaining: %s (reset: %s)\nWeekly remaining: %s (reset: %s)\nLast response: %s\n%s\nRefresh: every 5 minutes (retry after 1 minute)", quotaText(a), agentResetText("5h", time.Now()), quotaText(b), agentResetText("week", time.Now()), stamp, info)
}
