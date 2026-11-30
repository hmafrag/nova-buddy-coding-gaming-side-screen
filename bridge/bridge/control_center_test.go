package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCenterBundleRoundTrip(t *testing.T) {
	root := t.TempDir()
	values := map[string]any{"voice.json": voiceDefaults(), "microphone.json": listenDefaults(), "reactions.json": defaults(), "games.json": map[string]string{"hl.exe": "Counter-Strike"}, "personality.json": personalityDefaults(), "visuals.json": visualDefaults()}
	for n, v := range values {
		if e := os.WriteFile(filepath.Join(root, n), encodeSettings(v), 0600); e != nil {
			t.Fatal(e)
		}
	}
	for _, n := range []string{"memory-v1.json", "codex-path.txt", "voice-muted", "recovery.log"} {
		os.WriteFile(filepath.Join(root, n), []byte("private"), 0600)
	}
	b, e := exportCenterSettings(root)
	if e != nil {
		t.Fatal(e)
	}
	if strings.Contains(string(b), "private") {
		t.Fatal("private data exported")
	}
	files, e := parseCenterBundle(b)
	if e != nil || len(files) != 6 {
		t.Fatalf("%v %v", files, e)
	}
	if e = saveSettingsFiles(root, filepath.Join(root, "backup"), files); e != nil {
		t.Fatal(e)
	}
	if b, e = os.ReadFile(filepath.Join(root, "memory-v1.json")); e != nil || string(b) != "private" {
		t.Fatal("memory changed")
	}
}
func TestCenterBundleRejectsUnsafeNames(t *testing.T) {
	for _, n := range []string{"../voice.json", "memory-v1.json", "codex-path.txt", "voice-muted", "startup.json", "unknown.json"} {
		b, _ := json.Marshal(centerBundle{1, map[string]json.RawMessage{n: json.RawMessage(`{}`)}})
		if _, e := parseCenterBundle(b); e == nil {
			t.Fatal(n)
		}
	}
}
func TestCenterBundleInvalidValues(t *testing.T) {
	for _, b := range []string{`{"version":2,"files":{"voice.json":{}}}`, `{"version":1,"files":{}}`, `{"version":1,"files":{"visuals.json":{"theme":99}}}`, `{"version":1,"files":{"voice.json":{"volume":900}}}`, `{"version":1,"files":{"personality.json":null}}`, `{"version":1,"files":{"games.json":{"../x.exe":"bad"}}}`} {
		if _, e := parseCenterBundle([]byte(b)); e == nil {
			t.Fatal(b)
		}
	}
}
func TestCenterExportSkipsUnknownFields(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "voice.json"), []byte(`{"volume":41,"token":"private"}`), 0600)
	b, e := exportCenterSettings(root)
	if e != nil || strings.Contains(string(b), "private") {
		t.Fatalf("%s %v", b, e)
	}
	files, e := parseCenterBundle(b)
	v, e2 := parseVoiceConfig(files["voice.json"])
	if e != nil || e2 != nil || v.Volume != 41 {
		t.Fatal("voice setting lost")
	}
}
func TestCenterExportLegacyGames(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "games.json"), []byte(""), 0600)
	b, e := exportCenterSettings(root)
	if e != nil {
		t.Fatal(e)
	}
	f, e := parseCenterBundle(b)
	if e != nil || strings.TrimSpace(string(f["games.json"])) != "{}" {
		t.Fatal(string(b), e)
	}
}
func TestCenterBundleSize(t *testing.T) {
	if _, e := parseCenterBundle(make([]byte, centerBundleLimit+1)); e == nil {
		t.Fatal("oversize accepted")
	}
}
