package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

// store serializes quota writes off the stdout path; only the latest update matters.
type store struct {
	mu   sync.Mutex
	root string
	ch   chan map[string]*quotaWindow
	done chan struct{}
}

func newStore(root string) *store {
	s := &store{root: root, ch: make(chan map[string]*quotaWindow, 8), done: make(chan struct{})}
	go func() {
		defer close(s.done)
		for upd := range s.ch {
			now := time.Now()
			path := filepath.Join(s.root, "claude-quota.json")
			q := merge(readQuota(path), upd, now)
			ok := writeAtomic(s.root, "claude-quota.json", q) == nil
			_, five := q.Rate["five_hour"]
			_, week := q.Rate["seven_day"]
			_ = writeAtomic(s.root, "claude-adapter-status.json", map[string]any{
				"updated_at": now.UTC(), "source": "vscode-extension",
				"five_hour_present": five, "seven_day_present": week,
				"five_hour_valid": five, "seven_day_valid": week, "quota_write_ok": ok,
			})
		}
	}()
	return s
}
func (s *store) offer(u map[string]*quotaWindow) {
	select {
	case s.ch <- u:
	default: // never stall Claude's output for a quota write
	}
}
func (s *store) close() {
	close(s.ch)
	select {
	case <-s.done:
	case <-time.After(2 * time.Second):
	}
}

// teeOut copies Claude's stdout to ours first, then lets the tap observe it.
type teeOut struct {
	out io.Writer
	tap *lineTap
}

func (t teeOut) Write(p []byte) (int, error) {
	n, e := t.out.Write(p)
	if n > 0 {
		func() {
			defer func() { _ = recover() }() // observation must never break the session
			t.tap.Write(p[:n])
		}()
	}
	return n, e
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "NOVA Claude wrapper: missing Claude executable path")
		os.Exit(2)
	}
	cmd := exec.Command(os.Args[1], os.Args[2:]...)
	cmd.Stdin, cmd.Stderr = os.Stdin, os.Stderr
	var st *store
	if local := os.Getenv("LOCALAPPDATA"); local != "" && os.Getenv("NOVA_CLAUDE_WRAP_DISABLE") == "" {
		st = newStore(filepath.Join(local, "NOVA Bridge"))
	}
	tap := &lineTap{onLine: func(line []byte) {
		if st == nil {
			return
		}
		if u, ok := parseEvent(line, time.Now()); ok {
			st.offer(u)
		}
	}}
	cmd.Stdout = teeOut{os.Stdout, tap}
	if e := cmd.Start(); e != nil {
		fmt.Fprintln(os.Stderr, "NOVA Claude wrapper: cannot start Claude:", e)
		os.Exit(1)
	}
	bindChild(cmd.Process)
	e := cmd.Wait()
	if st != nil {
		st.close()
	}
	if cmd.ProcessState != nil {
		os.Exit(cmd.ProcessState.ExitCode())
	}
	if e != nil {
		os.Exit(1)
	}
}
