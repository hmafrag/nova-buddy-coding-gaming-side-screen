package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Human-readable game rows; no JSON editing required in the UI.
func parseGameRows(text string) (map[string]string, error) {
	games := map[string]string{}
	for i, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		a, b, ok := strings.Cut(line, "=")
		a = strings.ToLower(strings.TrimSpace(a))
		b = strings.TrimSpace(b)
		if !ok || !strings.HasSuffix(a, ".exe") || len(a) <= 4 || strings.ContainsAny(a, `\/:*?"<>|`) || b == "" || len(a) > 260 || utf8.RuneCountInString(b) > 120 {
			return nil, fmt.Errorf("Games: row %d must be executable.exe = Game name", i+1)
		}
		if _, ok := games[a]; ok {
			return nil, fmt.Errorf("Games: duplicate executable on row %d", i+1)
		}
		games[a] = b
	}
	return games, nil
}

// Empty and BOM-only legacy game lists have no custom entries. Nonempty
// invalid data must be preserved unless the user explicitly replaces it.
func parseCustomGames(b []byte) (map[string]string, error) {
	b = []byte(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(string(b)), "\ufeff")))
	if len(b) == 0 {
		return map[string]string{}, nil
	}
	var custom map[string]string
	if err := json.Unmarshal(b, &custom); err != nil {
		return nil, err
	}
	if custom == nil {
		return map[string]string{}, nil
	}
	var rows []string
	for n, v := range custom {
		rows = append(rows, n+" = "+v)
	}
	return parseGameRows(strings.Join(rows, "\n"))
}

// Do not put an unreadable list into the write transaction without consent.
func includeGamesFile(loadErr error, replace bool) bool { return loadErr == nil || replace }

func encodeSettings(v any) []byte { b, _ := json.MarshalIndent(v, "", "  "); return append(b, '\n') }

// Stage and validate all writes before replacing any existing file. Preserve backups.
func saveSettingsFiles(root, backup string, files map[string][]byte) error {
	if err := os.MkdirAll(backup, 0700); err != nil {
		return err
	}
	old := map[string][]byte{}
	exists := map[string]bool{}
	temp := map[string]string{}
	defer func() {
		for _, p := range temp {
			_ = os.Remove(p)
		}
	}()
	for n, b := range files {
		if filepath.Base(n) != n || n == "." || n == ".." {
			return fmt.Errorf("invalid settings filename")
		}
		p := filepath.Join(root, n)
		orig, e := os.ReadFile(p)
		if e != nil && !os.IsNotExist(e) {
			return e
		}
		if e == nil {
			old[n] = orig
			exists[n] = true
			if e = os.WriteFile(filepath.Join(backup, n), orig, 0600); e != nil {
				return e
			}
		}
		if b == nil {
			continue
		}
		f, e := os.CreateTemp(root, ".settings-")
		if e != nil {
			return e
		}
		temp[n] = f.Name()
		_, e = f.Write(b)
		if e == nil {
			e = f.Sync()
		}
		ce := f.Close()
		if e != nil {
			return e
		}
		if ce != nil {
			return ce
		}
	}
	var changed []string
	for n, b := range files {
		p := filepath.Join(root, n)
		var e error
		if b == nil {
			e = os.Remove(p)
			if os.IsNotExist(e) {
				e = nil
			}
		} else {
			e = os.Rename(temp[n], p)
		}
		if e != nil {
			var rollback []string
			for _, x := range changed {
				q := filepath.Join(root, x)
				var re error
				if exists[x] {
					re = os.WriteFile(q, old[x], 0600)
				} else {
					re = os.Remove(q)
				}
				if re != nil && !os.IsNotExist(re) {
					rollback = append(rollback, x)
				}
			}
			if len(rollback) > 0 {
				return fmt.Errorf("save failed: %v; restore from %s: %v", e, backup, rollback)
			}
			return fmt.Errorf("save failed; previous settings restored: %w", e)
		}
		changed = append(changed, n)
	}
	return nil
}
