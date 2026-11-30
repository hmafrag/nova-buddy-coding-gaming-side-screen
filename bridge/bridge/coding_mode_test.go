package main

import "testing"

func TestActivityMode(t *testing.T) {
	for _, c := range []struct {
		gaming, editor bool
		want           string
	}{
		{false, false, "desktop"}, {false, true, "coding"}, {true, false, "gaming"}, {true, true, "gaming"},
	} {
		if got := selectActivityMode(c.gaming, c.editor); got != c.want {
			t.Errorf("mode(%t,%t)=%s, want %s", c.gaming, c.editor, got, c.want)
		}
	}
}
func TestEditorExecutable(t *testing.T) {
	for _, s := range []string{"Code.exe", "CODE.EXE", "Code - Insiders.exe"} {
		if !isVSCodeExecutable(s) {
			t.Errorf("missing editor %s", s)
		}
	}
	for _, s := range []string{"codex.exe", "code-tunnel.exe", "node.exe", "devenv.exe", "Code Helper.exe", "NOVA-Bridge.exe"} {
		if isVSCodeExecutable(s) {
			t.Errorf("helper mistaken for editor %s", s)
		}
	}
}
