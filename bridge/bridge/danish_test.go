package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestSpeechLanguage096(t *testing.T) {
	for s, want := range map[string]string{
		"Jeg har rettet fejlen i filen, og testene kører nu.": "da",
		"Det er klaret. Vil du have mig til at bygge den?":    "da",
		"Hej chef": "da", // two Danish-only words
		"I fixed the bug in the file and the tests now pass.": "en",
		"Build succeeded. 158 tests passed.":                  "en",
		"Opgaven er færdig.":                                  "da",
		"":                                                    "en",
	} {
		if got := speechLanguage(s); got != want {
			t.Errorf("%q: got %s want %s", s, got, want)
		}
	}
}
func TestChunksPreferSentenceOverComma096(t *testing.T) {
	s := "Jeg har lige gennemgået koden, og det ser faktisk ret godt ud. Testene kører, og der er ingen fejl i build-processen, så vi kan fortsætte."
	c := narrationChunks(s)
	if len(c) != 2 || !strings.HasSuffix(c[0], "godt ud.") {
		t.Fatalf("%q", c)
	}
	// A long sentence without a full stop may still split, but at a comma.
	long := strings.Repeat("og det kører videre, ", 8)
	for _, p := range narrationChunks(long) {
		if len([]rune(p)) > narrationChunkMax {
			t.Fatal(p)
		}
	}
}
func TestPrepareSplitPrefersSentence096(t *testing.T) {
	var got []string
	prep := func(s string) (audioClip, error) {
		if len([]rune(s)) > 60 {
			return audioClip{}, fmt.Errorf("Speech exceeds 8 seconds; use a shorter phrase.")
		}
		got = append(got, s)
		return audioClip{samples: 1}, nil
	}
	_, e := prepareSplit("Det er en lang første sætning her. Og så kommer der en anden sætning bagefter.", prep, 0)
	if e != nil || len(got) != 2 || got[0] != "Det er en lang første sætning her." {
		t.Fatalf("%q %v", got, e)
	}
}

// Every Danish line NOVA can say must be routed to the Danish voice.
func TestDanishLinesDetectedAsDanish096(t *testing.T) {
	var lines []string
	for _, b := range autonomousLinesDA {
		lines = append(lines, b...)
	}
	for _, l := range autonomousTemplatesDA["fps_drop"] {
		lines = append(lines, fmt.Sprintf(l, 140, 60))
	}
	for k, b := range reactionVariantsDA {
		for _, l := range b {
			if k == "temp:both" {
				lines = append(lines, fmt.Sprintf(l, 91, 84))
			} else {
				lines = append(lines, fmt.Sprintf(l, 91))
			}
		}
	}
	for _, l := range lines {
		if speechLanguage(l) != "da" {
			t.Errorf("not detected as Danish: %q", l)
		}
	}
	// And NOVA's English lines must stay English.
	for _, b := range autonomousLines {
		for _, l := range b {
			if speechLanguage(l) != "en" {
				t.Errorf("English line detected as Danish: %q", l)
			}
		}
	}
}
func TestDanishBanks096(t *testing.T) {
	for k, bank := range autonomousLinesDA {
		if _, ok := autonomousLines[k]; !ok {
			t.Fatal("unknown key", k)
		}
		for _, l := range bank {
			if _, e := validateSpeech(l); e != nil || len(strings.Fields(l)) > 17 {
				t.Fatal(k, l, e)
			}
		}
	}
	for k := range autonomousLines {
		if len(autonomousLinesDA[k]) == 0 {
			t.Fatal("missing Danish bank", k)
		}
	}
	for _, l := range autonomousTemplatesDA["fps_drop"] {
		s := fmt.Sprintf(l, 144, 61)
		if strings.Contains(s, "%!") || !strings.Contains(s, "61") {
			t.Fatal(s)
		}
	}
	for _, key := range []string{"temp:cpu", "temp:gpu", "temp:both", "fps"} {
		s := reactionSpeechLang(utterance{key, "warning", false}, 91, 84, 33, "da")
		if s == "" || strings.Contains(s, "%!") || (!strings.Contains(s, "91") && !strings.Contains(s, "84") && !strings.Contains(s, "33")) {
			t.Fatal(key, s)
		}
	}
	if reactionSpeechLang(utterance{"temp:gpu", "warning", false}, 50, -1, 0, "da") != "" {
		t.Fatal("missing reading must stay silent")
	}
}
func TestAutonomousDanishPhrase096(t *testing.T) {
	a := newAutonomous()
	a.lang = "da"
	s := a.phrase(personalityDefaults(), "happy", "coding_ongoing")
	found := false
	for _, l := range autonomousLinesDA["coding_ongoing"] {
		found = found || l == s
	}
	if !found {
		t.Fatal("not a Danish line:", s)
	}
	a.dropFrom, a.dropFPS = 140, 60
	if s := a.phrase(personalityDefaults(), "happy", "fps_drop"); !strings.Contains(s, "60") || speechLanguage(s) != "da" && !strings.Contains(s, "FPS") {
		t.Fatal(s)
	}
}
