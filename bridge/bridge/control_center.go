package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

const centerBundleLimit = 1024 * 1024

var centerFiles = []string{"voice.json", "microphone.json", "reactions.json", "games.json", "personality.json", "visuals.json"}

type centerBundle struct {
	Version int                        `json:"version"`
	Files   map[string]json.RawMessage `json:"files"`
}

func validateCenterFile(n string, b []byte) ([]byte, error) {
	if len(b) > 65536 {
		return nil, fmt.Errorf("%s is too large", n)
	}
	t := bytes.TrimSpace(bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf}))
	if n != "games.json" && (len(t) == 0 || t[0] != '{') {
		return nil, fmt.Errorf("%s must be a JSON object", n)
	}
	var value any
	var e error
	switch n {
	case "voice.json":
		value, e = parseVoiceConfig(t)
	case "microphone.json":
		value, e = parseListenConfig(t)
	case "reactions.json":
		value, e = parseReactionConfig(t)
	case "games.json":
		value, e = parseCustomGames(b)
	case "personality.json":
		value, e = parsePersonality(t)
	case "visuals.json":
		value, e = parseVisual(t)
	default:
		return nil, fmt.Errorf("Unsupported settings file: %s", n)
	}
	if e != nil {
		return nil, fmt.Errorf("%s: %w", n, e)
	}
	return encodeSettings(value), nil
}
func parseCenterBundle(b []byte) (map[string][]byte, error) {
	if len(b) > centerBundleLimit {
		return nil, fmt.Errorf("Settings bundle exceeds 1 MiB")
	}
	var x centerBundle
	if e := json.Unmarshal(b, &x); e != nil {
		return nil, e
	}
	if x.Version != 1 || len(x.Files) == 0 || len(x.Files) > len(centerFiles) {
		return nil, fmt.Errorf("Invalid NOVA settings bundle")
	}
	result := map[string][]byte{}
	for n, raw := range x.Files {
		v, e := validateCenterFile(n, raw)
		if e != nil {
			return nil, e
		}
		result[n] = v
	}
	return result, nil
}
func exportCenterSettings(root string) ([]byte, error) {
	x := centerBundle{Version: 1, Files: map[string]json.RawMessage{}}
	for _, n := range centerFiles {
		p := filepath.Join(root, n)
		i, e := os.Stat(p)
		if os.IsNotExist(e) {
			continue
		}
		if e != nil {
			return nil, e
		}
		if !i.Mode().IsRegular() || i.Size() > 65536 {
			return nil, fmt.Errorf("Invalid settings file %s", n)
		}
		b, e := os.ReadFile(p)
		if e != nil {
			return nil, e
		}
		v, e := validateCenterFile(n, b)
		if e != nil {
			return nil, e
		}
		x.Files[n] = v
	}
	if len(x.Files) == 0 {
		return nil, fmt.Errorf("No saved configuration yet; save settings first")
	}
	return json.MarshalIndent(x, "", "  ")
}
