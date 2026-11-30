package main

import (
	"strings"
	"testing"
)

func TestSpeakableMarkdown096(t *testing.T) {
	in := "**Plapre 3 er nu NOVAs danske stemme:**\n" +
		"- **Stemme:** Heart klonet til dansk.\n" +
		"- Kører på [processoren](https://example.test/x) _uden_ GPU\n" +
		"1. Første punkt\n" +
		"## Næste skridt\n" +
		"| Model | Fart |\n|---|---|\n| Pico | 1.0 |\n" +
		"```go\nfmt.Println(\"x\")\n```\n" +
		"Se filen `danish.go` for detaljer → nu.\n" +
		"---\n"
	got := agentNarration(in)
	for _, bad := range []string{"*", "#", "|", "`", "http", "example", "Println", "---", "_", "→", "( )", " ."} {
		if strings.Contains(got, bad) {
			t.Errorf("spoken text contains %q: %q", bad, got)
		}
	}
	for _, want := range []string{"Plapre 3 er nu NOVAs danske stemme:", "Stemme: Heart klonet til dansk.", "Kører på processoren uden GPU.", "Første punkt.", "Næste skridt.", "Se filen for detaljer, nu."} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
	// snake_case inside a word is kept; only emphasis underscores vanish.
	if x := agentNarration("Kald _vigtig_ funktion load_engine nu."); x != "Kald vigtig funktion load_engine nu." {
		t.Fatal(x)
	}
	// Secrets outside code are still refused entirely.
	if agentNarration("**Note:** the password is hunter2") != "" {
		t.Fatal("secret spoken")
	}
}
