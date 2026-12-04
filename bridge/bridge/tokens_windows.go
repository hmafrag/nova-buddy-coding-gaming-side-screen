//go:build windows

package main

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var tokenTracker = newTokenLedger(time.Now())

func tokenHistoryPath() string { return filepath.Join(root, "token-history.json") }

// tokenWorker follows every Claude/Codex transcript written today and keeps the
// token ledger current. Only usage numbers are kept; nothing is written except
// one total per day.
func tokenWorker() {
	defer wg.Done()
	if b, e := os.ReadFile(tokenHistoryPath()); e == nil {
		tokenTracker.loadHistory(b, time.Now())
	}
	home, e := os.UserHomeDir()
	if e != nil {
		return
	}
	codexHome := os.Getenv("CODEX_HOME")
	if codexHome == "" {
		codexHome = filepath.Join(home, ".codex")
	}
	claudeHome := os.Getenv("CLAUDE_CONFIG_DIR")
	if claudeHome == "" {
		claudeHome = filepath.Join(home, ".claude")
	}
	roots := []struct{ source, path string }{{"codex", filepath.Join(codexHome, "sessions")}, {"claude", filepath.Join(claudeHome, "projects")}}
	var savedAt, loggedAt time.Time
	first := true
	for {
		now := time.Now()
		y, m, d := now.Date()
		midnight := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
		for _, r := range roots {
			filepath.WalkDir(r.path, func(path string, de fs.DirEntry, err error) error {
				select {
				case <-stop:
					return fs.SkipAll
				default:
				}
				if err != nil || de.IsDir() || de.Type()&os.ModeSymlink != 0 || !strings.EqualFold(filepath.Ext(path), ".jsonl") {
					return nil
				}
				if r.source == "codex" && !strings.HasPrefix(de.Name(), "rollout-") {
					return nil
				}
				info, err := de.Info()
				if err != nil || info.ModTime().Before(midnight) {
					return nil
				}
				readTokens(r.source, path, info.Size())
				return nil
			})
		}
		if first {
			s := tokenTracker.snapshot(time.Now())
			modeLog("TOKENS ready: today=" + humanTokens(s.Today) + " 7d=" + humanTokens(s.Week) + " (" + time.Since(now).Round(time.Millisecond).String() + ")")
			first = false
			loggedAt = time.Now()
		}
		if time.Since(loggedAt) >= 30*time.Minute {
			loggedAt = time.Now()
			s := tokenTracker.snapshot(loggedAt)
			modeLog("TOKENS today=" + humanTokens(s.Today) + " session=" + humanTokens(s.Session) + " prompt=" + humanTokens(s.Prompt))
		}
		if time.Since(savedAt) >= 5*time.Minute {
			savedAt = time.Now()
			tokenTracker.markDirty()
			saveTokenHistory()
		}
		if !wait(3 * time.Second) {
			saveTokenHistory()
			return
		}
	}
}

// readTokens reads what was appended to one transcript (at most 64 MiB per pass).
func readTokens(src, path string, size int64) {
	off := tokenTracker.offset(path)
	if size < off {
		tokenTracker.forget(path)
		off = 0
	}
	if size == off {
		return
	}
	f, e := os.Open(path)
	if e != nil {
		return
	}
	defer f.Close()
	if _, e = f.Seek(off, io.SeekStart); e != nil {
		return
	}
	n := size - off
	if n > 64<<20 {
		n = 64 << 20
	}
	buf := make([]byte, n)
	got, _ := io.ReadFull(f, buf)
	if got > 0 {
		tokenTracker.feed(src, path, buf[:got], time.Now())
	}
}

func saveTokenHistory() {
	if b, ok := tokenTracker.saveHistory(); ok {
		tmp := tokenHistoryPath() + ".tmp"
		if os.WriteFile(tmp, b, 0600) == nil {
			_ = os.Rename(tmp, tokenHistoryPath())
		}
	}
}
