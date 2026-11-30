package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestFPSDropReaction096(t *testing.T) {
	a := newAutonomous()
	c := personalityDefaults()
	v := VoiceConfig{Enabled: true, Volume: 80, SpeakGaming: true, SpeakAI: true}
	now := time.Unix(1_800_000_000, 0)
	s := autonomousSample{mode: "gaming", game: "g.exe", fps: 140, idleKnown: true}
	for i := 0; i < 10; i++ {
		a.observe(now, s)
		now = now.Add(4 * time.Second)
	}
	a.last = now.Add(-time.Minute)
	s.fps = 70
	a.observe(now, s)
	if a.dropFrom < 130 || a.dropFPS != 70 {
		t.Fatal(a.dropFrom, a.dropFPS)
	}
	if k := a.candidate(now, s, c, v); k != "fps_drop" {
		t.Fatal("candidate", k)
	}
	text := a.phrase(c, "happy", "fps_drop")
	if !strings.Contains(text, "70") || !strings.Contains(text, fmt.Sprint(a.dropFrom)) {
		t.Fatal(text)
	}
	a.commit(now, "fps_drop")
	s.fps = 40 // another drop soon after: rate limited
	a.observe(now.Add(20*time.Second), s)
	if k := a.candidate(now.Add(50*time.Second), s, c, v); k == "fps_drop" {
		t.Fatal("drop reaction must be rate limited")
	}
	// Small dips are not drops.
	b := newAutonomous()
	for i, f := range []int{144, 144, 144, 130, 120} {
		b.observe(now.Add(time.Duration(i)*4*time.Second), autonomousSample{mode: "gaming", fps: f, idleKnown: true})
	}
	if !b.dropAt.IsZero() {
		t.Fatal("false drop")
	}
}
func TestPersonalityTextLimits096(t *testing.T) {
	for k, bank := range autonomousTemplates {
		for _, l := range bank {
			s := fmt.Sprintf(l, 144, 61)
			if _, e := validateSpeech(s); e != nil || len(strings.Fields(s)) > 17 || strings.Contains(s, "%!") {
				t.Fatal(k, s, e)
			}
		}
	}
	for k, bank := range reactionVariants {
		for _, l := range bank {
			var s string
			if k == "temp:both" {
				s = fmt.Sprintf(l, 91, 84)
			} else {
				s = fmt.Sprintf(l, 91)
			}
			if !strings.Contains(s, "91") || strings.Contains(s, "%!") || len(strings.Fields(s)) > 17 {
				t.Fatal(k, s)
			}
		}
	}
	// Coding never gets the loud "energy" prefixes; gaming gets its own bank.
	c := personalityDefaults()
	for i := 0; i < 50; i++ {
		for _, p := range autoPrefixBank(c, "happy", "coding_ongoing") {
			if p == "Let's go! " || p == "Boom! " {
				t.Fatal("coding prefix", p)
			}
		}
	}
}
func TestQueueStatusParse096(t *testing.T) {
	st, ok := parseQueueStatus("home voice queue\r\nNOVA DYN QUEUE V2 free=3 ready=1 playing=0 done=17 chunk=224 audio=on\r\nnsh> ")
	if !ok || st.Free != 3 || st.Ready != 1 || st.Done != 17 || st.Chunk != 224 || st.Audio != "on" {
		t.Fatal(st, ok)
	}
	for _, bad := range []string{"NOVA DYN QUEUE V2 free=3 ready=1", "NOVA DYN QUEUE V2 free=x ready=1 playing=0 done=1 chunk=224 audio=on", "NOVA DYN READY V1"} {
		if _, ok := parseQueueStatus(bad); ok {
			t.Fatal("accepted", bad)
		}
	}
}
func TestFirmwareMuteError096(t *testing.T) {
	if firmwareVoiceError("NOVA ERROR: voice muted or volume 0\n") != errVoiceMuted {
		t.Fatal("native mute")
	}
	if firmwareVoiceError("NOVA ERROR: dynamic voice muted or volume 0\n") != errVoiceMuted {
		t.Fatal("dynamic mute")
	}
	// v0.9.5 firmware wording cannot tell busy from muted.
	if firmwareVoiceError("NOVA ERROR: dynamic voice invalid, busy, muted or timed out\n") != errVoiceRejected {
		t.Fatal("v1 ambiguous")
	}
	if firmwareVoiceError("NOVA DYN BEGIN\n") != nil {
		t.Fatal("ok reply")
	}
}
func TestMakeCommandsChunk096(t *testing.T) {
	data := make([]byte, 1000)
	c, e := makeCommands(2000, data, 224)
	if e != nil || len(c) != 2+5 || !strings.HasSuffix(c[1].ack, " 224") || len(c[1].text) > 511 {
		t.Fatal(len(c), e)
	}
	c, _ = makeCommands(2000, data)
	if len(c) != 2+42 {
		t.Fatal("v1 chunking changed", len(c))
	}
	c, _ = makeCommands(2000, data, 4096) // out of range falls back to V1
	if len(c) != 2+42 {
		t.Fatal(len(c))
	}
}
func TestCutAtSentence096(t *testing.T) {
	s := strings.Repeat("This is one complete sentence. ", 40)
	out := cutAtSentence(strings.TrimSpace(s), 900)
	if len([]rune(out)) > 900 || !strings.HasSuffix(out, ".") || strings.HasSuffix(out, "...") {
		t.Fatal(out[len(out)-20:])
	}
	if cutAtSentence("short.", 900) != "short." {
		t.Fatal("short")
	}
}
func TestPrepareSplitOn8Seconds096(t *testing.T) {
	calls := 0
	prep := func(s string) (audioClip, error) {
		calls++
		if len(s) > 40 {
			return audioClip{}, fmt.Errorf("Heart synthesis: Speech exceeds 8 seconds; use a shorter phrase.")
		}
		return audioClip{samples: len(s)}, nil
	}
	clips, e := prepareSplit("one two three four five six seven eight nine ten eleven twelve", prep, 0)
	if e != nil || len(clips) != 2 || clips[0].samples+clips[1].samples < 50 {
		t.Fatal(clips, e)
	}
	if _, e := prepareSplit("x", func(string) (audioClip, error) { return audioClip{}, errors.New("other") }, 0); e == nil {
		t.Fatal("other errors must surface")
	}
}

// fakeQueue simulates the v0.9.6 firmware: 4 slots, one playing at a time.
type fakeQueue struct {
	free, ready, playing, done int
	audio                      string
	sent                       []int
	maxAhead                   int
}

func (f *fakeQueue) step() {
	if f.playing == 1 {
		f.playing = 0
		f.done++
		f.free++
	}
	if f.ready > 0 {
		f.ready--
		f.playing = 1
	}
}
func TestPlayQueuedUploadsAheadAndWaitsForCompletion096(t *testing.T) {
	f := &fakeQueue{free: 4, audio: "on", done: 7}
	chunks := []string{"a", "b", "c", "d", "e", "f"}
	err := playQueued(context.Background(), chunks,
		func(s string) (audioClip, error) { return audioClip{samples: 1600}, nil },
		func(c audioClip) error {
			if f.free == 0 {
				return errVoiceRejected
			}
			f.free--
			f.ready++
			f.sent = append(f.sent, c.samples)
			if a := f.ready + f.playing; a > f.maxAhead {
				f.maxAhead = a
			}
			return nil
		},
		func() (dynQueueStatus, error) {
			return dynQueueStatus{Free: f.free, Ready: f.ready, Playing: f.playing, Done: f.done, Chunk: 224, Audio: f.audio}, nil
		},
		func(time.Duration) error { f.step(); return nil })
	if err != nil || len(f.sent) != 6 || f.done != 13 || f.maxAhead < 2 {
		t.Fatal(err, len(f.sent), f.done, f.maxAhead)
	}
}
func TestPlayQueuedStopsWhenMuted096(t *testing.T) {
	f := &fakeQueue{free: 4, audio: "muted"}
	err := playQueued(context.Background(), []string{"a"},
		func(string) (audioClip, error) { return audioClip{samples: 10}, nil },
		func(audioClip) error { t.Fatal("must not upload while muted"); return nil },
		func() (dynQueueStatus, error) { return dynQueueStatus{Free: f.free, Audio: f.audio}, nil },
		func(time.Duration) error { return nil })
	if !errors.Is(err, errVoiceMuted) {
		t.Fatal(err)
	}
}
func TestPlayQueuedReportsInterruption096(t *testing.T) {
	err := playQueued(context.Background(), []string{"a", "b"},
		func(string) (audioClip, error) { return audioClip{samples: 10}, nil },
		func(audioClip) error { return nil },
		func() (dynQueueStatus, error) { return dynQueueStatus{Free: 4, Audio: "on"}, nil }, // never plays
		func(time.Duration) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "interrupted") {
		t.Fatal(err)
	}
}
