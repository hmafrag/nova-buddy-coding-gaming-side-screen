package main

import (
	"context"
	"encoding/binary"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestDynamicClip(t *testing.T) {
	b := make([]byte, 7)
	binary.LittleEndian.PutUint32(b, 5)
	c, e := parseClip(b)
	if e != nil || c.samples != 5 || len(c.data) != 3 {
		t.Fatal(c, e)
	}
	for _, v := range [][]byte{nil, {}, make([]byte, 4), b[:6], append(b, 0), make([]byte, 64005)} {
		if _, e := parseClip(v); e == nil {
			t.Fatal("bad clip accepted")
		}
	}
}
func TestDynamicText(t *testing.T) {
	for _, s := range []string{"", "   ", strings.Repeat("a", 161), "a\nb", "a\x00b"} {
		if _, e := validateSpeech(s); e == nil {
			t.Fatal("accepted invalid text")
		}
	}
	if s, e := validateSpeech("  Hello, boss!  "); e != nil || s != "Hello, boss!" {
		t.Fatal(s, e)
	}
}
func TestDynamicAck(t *testing.T) {
	for _, s := range []string{"home voice data 0 0123\n", "NOVA DYN DATA 24", "NOVA DYN DATA 240\n"} {
		if ok, _ := voiceReply(s, "NOVA DYN DATA 24"); ok {
			t.Fatal(s)
		}
	}
	if ok, e := voiceReply("nsh> \x1b[KNOVA DYN DATA 24\r\n", "NOVA DYN DATA 24"); !ok || e != nil {
		t.Fatal(ok, e)
	}
	if _, e := voiceReply("NOVA ERROR: dynamic voice invalid\n", "NOVA DYN DATA 24"); !errors.Is(e, errVoiceRejected) {
		t.Fatal(e)
	}
}
func TestDynamicTransfer(t *testing.T) {
	c := audioClip{50, make([]byte, 25)}
	var got []string
	e := transferClip(context.Background(), c, func(cmd, ack string) error { got = append(got, cmd); return nil })
	if e != nil || len(got) != 4 || got[3] != "home voice commit" {
		t.Fatal(got, e)
	}
}
func TestDynamicBusyNoAbort(t *testing.T) {
	n := 0
	e := transferClip(context.Background(), audioClip{2, []byte{0}}, func(cmd, ack string) error { n++; return errVoiceRejected })
	if !errors.Is(e, errVoiceRejected) || n != 1 {
		t.Fatal(n, e)
	}
}
func TestDynamicAbortOnFailure(t *testing.T) {
	var got []string
	e := transferClip(context.Background(), audioClip{2, []byte{0}}, func(cmd, ack string) error {
		got = append(got, cmd)
		if strings.HasPrefix(cmd, "home voice data") {
			return errVoiceRejected
		}
		return nil
	})
	if e == nil || errors.Is(e, errVoiceRejected) || len(got) != 3 || got[2] != "home voice abort" {
		t.Fatal(got, e)
	}
}
func TestDynamicCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var got []string
	e := transferClip(ctx, audioClip{2, []byte{0}}, func(cmd, ack string) error { got = append(got, cmd); cancel(); return nil })
	if !errors.Is(e, context.Canceled) || len(got) != 2 || got[1] != "home voice abort" {
		t.Fatal(got, e)
	}
}
func TestDynamicReadings(t *testing.T) {
	p := utterance{"temp:gpu", "warning", false}
	if s := reactionSpeech(p, 50, 87, 0); !strings.Contains(s, "87") {
		t.Fatal(s)
	}
	if s := reactionSpeech(p, 50, -1, 0); s != "" {
		t.Fatal(s)
	}
	if s := codexSpeech(-1, 37); !strings.Contains(s, "37") || strings.Contains(s, "-1") {
		t.Fatal(s)
	}
	now := time.Now()
	if s := hardwareSpeech(hardwareVoiceSample{51, -1, 60, 144, now}, now); strings.Contains(s, "GPU") || !strings.Contains(s, "144 FPS") {
		t.Fatal(s)
	}
	if s := hardwareSpeech(hardwareVoiceSample{51, 70, 60, 144, now.Add(-time.Minute)}, now); strings.Contains(s, "51") {
		t.Fatal(s)
	}
}
