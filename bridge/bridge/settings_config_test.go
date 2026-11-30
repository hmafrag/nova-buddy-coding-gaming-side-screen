package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSettingsGameRows(t *testing.T) {
	m, e := parseGameRows("hl.exe = Counter Strike\r\n Foo.EXE= Test\n")
	if e != nil || len(m) != 2 || m["foo.exe"] != "Test" {
		t.Fatal(m, e)
	}
	for _, s := range []string{"no equals", "foo.exe=x\nFOO.exe=y", "../foo.exe = z", "foo.exe = "} {
		if _, e := parseGameRows(s); e == nil {
			t.Fatal(s)
		}
	}
}
func TestSettingsSave(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "voice.json")
	os.WriteFile(p, []byte("old"), 0600)
	os.WriteFile(filepath.Join(d, "codex-path.txt"), []byte("old path"), 0600)
	b := filepath.Join(d, "backup")
	if e := saveSettingsFiles(d, b, map[string][]byte{"voice.json": []byte("new"), "codex-path.txt": nil, "microphone.json": []byte("mic")}); e != nil {
		t.Fatal(e)
	}
	for p, w := range map[string]string{p: "new", filepath.Join(b, "voice.json"): "old", filepath.Join(b, "codex-path.txt"): "old path", filepath.Join(d, "microphone.json"): "mic"} {
		v, e := os.ReadFile(p)
		if e != nil || string(v) != w {
			t.Fatal(p, string(v), e)
		}
	}
	if _, e := os.Stat(filepath.Join(d, "codex-path.txt")); !os.IsNotExist(e) {
		t.Fatal(e)
	}
}
func TestSettingsPreflight(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "voice.json")
	os.WriteFile(p, []byte("old"), 0600)
	os.Mkdir(filepath.Join(d, "bad"), 0700)
	if e := saveSettingsFiles(d, filepath.Join(d, "backup"), map[string][]byte{"voice.json": []byte("new"), "bad": []byte("x")}); e == nil {
		t.Fatal("expected error")
	}
	b, _ := os.ReadFile(p)
	if string(b) != "old" {
		t.Fatal(string(b))
	}
}
func TestSettingsMicrophoneIdentity(t *testing.T) {
	c, e := parseListenConfig([]byte(`{"device":42,"device_name":"Buds4 Pro","device_host_api":"Windows WDM-KS"}`))
	if e != nil || c.DeviceName != "Buds4 Pro" || *c.Device != 42 {
		t.Fatal(c, e)
	}
	if _, e = parseListenConfig([]byte(`{"device":42,"device_name":"Buds4 Pro"}`)); e == nil {
		t.Fatal("partial identity")
	}
}

func TestCustomGamesLegacyEmpty(t *testing.T) {
	for _, v := range []string{"", " \r\n", "\ufeff", "\ufeff  \r\n", "null", "{}"} {
		g, e := parseCustomGames([]byte(v))
		if e != nil || len(g) != 0 || g == nil {
			t.Fatal(v, g, e)
		}
	}
}
func TestCustomGamesBOM(t *testing.T) {
	g, e := parseCustomGames([]byte("\ufeff" + `{"HL.EXE":"Counter-Strike"}`))
	if e != nil || g["hl.exe"] != "Counter-Strike" {
		t.Fatal(g, e)
	}
}
func TestCustomGamesCorruptionPreserved(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "games.json")
	raw := []byte(`{"hl.exe":`)
	if e := os.WriteFile(p, raw, 0600); e != nil {
		t.Fatal(e)
	}
	_, e := parseCustomGames(raw)
	if e == nil || includeGamesFile(e, false) || !includeGamesFile(e, true) {
		t.Fatal(e)
	}
	if e := saveSettingsFiles(d, filepath.Join(d, "backup"), map[string][]byte{"voice.json": []byte("{}")}); e != nil {
		t.Fatal(e)
	}
	b, _ := os.ReadFile(p)
	if string(b) != string(raw) {
		t.Fatal(string(b))
	}
	if e := saveSettingsFiles(d, filepath.Join(d, "replacement-backup"), map[string][]byte{"games.json": encodeSettings(map[string]string{})}); e != nil {
		t.Fatal(e)
	}
	b, _ = os.ReadFile(filepath.Join(d, "replacement-backup", "games.json"))
	if string(b) != string(raw) {
		t.Fatal(string(b))
	}
}
