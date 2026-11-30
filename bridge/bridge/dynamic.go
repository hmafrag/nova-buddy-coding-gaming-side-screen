package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var errVoiceRejected = errors.New("Display voice busy, muted or unavailable")
var errDynamicUnsupported = errors.New("dynamic voice firmware not detected; load v0.4.4a")

type audioClip struct {
	samples int
	data    []byte
}

func parseClip(b []byte) (audioClip, error) {
	if len(b) < 5 || len(b) > 64004 {
		return audioClip{}, fmt.Errorf("invalid audio file size")
	}
	n := int(binary.LittleEndian.Uint32(b))
	if n < 1 || n > 128000 || len(b)-4 != (n+1)/2 {
		return audioClip{}, fmt.Errorf("invalid audio sample count")
	}
	return audioClip{n, b[4:]}, nil
}
func validateSpeech(s string) (string, error) {
	s = strings.TrimSpace(s)
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) < 1 || utf8.RuneCountInString(s) > 160 {
		return "", fmt.Errorf("Enter 1 to 160 characters in English")
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return "", fmt.Errorf("Use a single line of text")
		}
	}
	return s, nil
}

var errVoiceMuted = errors.New("Display is muted or its volume is 0")

// firmwareVoiceError maps a firmware refusal; v0.9.6 firmware names mute explicitly.
func firmwareVoiceError(out string) error {
	i := strings.Index(out, "NOVA ERROR:")
	if i < 0 {
		return nil
	}
	if strings.Contains(out[i:], "muted") && !strings.Contains(out[i:], "busy, muted") {
		return errVoiceMuted
	}
	return errVoiceRejected
}

// dynQueueStatus is the v0.9.6 "home voice queue" reply.
type dynQueueStatus struct {
	Free, Ready, Playing, Done, Chunk int
	Audio                             string
}

func parseQueueStatus(out string) (dynQueueStatus, bool) {
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimSpace(l)
		if !strings.HasPrefix(l, "NOVA DYN QUEUE V2 ") {
			continue
		}
		s := dynQueueStatus{Done: -1, Chunk: -1}
		seen := 0
		for _, f := range strings.Fields(l[len("NOVA DYN QUEUE V2 "):]) {
			k, v, ok := strings.Cut(f, "=")
			if !ok {
				continue
			}
			if k == "audio" {
				s.Audio = v
				seen++
				continue
			}
			var n int
			if _, e := fmt.Sscanf(v, "%d", &n); e != nil || n < 0 {
				return dynQueueStatus{}, false
			}
			switch k {
			case "free":
				s.Free = n
			case "ready":
				s.Ready = n
			case "playing":
				s.Playing = n
			case "done":
				s.Done = n
			case "chunk":
				s.Chunk = n
			default:
				continue
			}
			seen++
		}
		if seen == 6 {
			return s, true
		}
	}
	return dynQueueStatus{}, false
}

// prepareSplit synthesizes text, halving it at a word boundary when Heart reports
// the 8-second clip limit, so no sentence fragment is dropped.
func prepareSplit(text string, prepare func(string) (audioClip, error), depth int) ([]audioClip, error) {
	clip, e := prepare(text)
	if e == nil {
		return []audioClip{clip}, nil
	}
	if depth >= 2 || !strings.Contains(e.Error(), "exceeds 8 seconds") {
		return nil, e
	}
	r := []rune(text)
	mid := len(r) / 2
	cut := -1
	// v0.9.6: prefer a sentence end, then a comma, then any space nearest the
	// middle, so an over-long clip is not cut mid-phrase.
	for _, marks := range []string{".!?", ",;:", ""} {
		for d := 0; d < mid && cut < 0; d++ {
			for _, i := range []int{mid + d, mid - d} {
				if i <= 0 || i >= len(r) || r[i] != ' ' {
					continue
				}
				if marks == "" || strings.ContainsRune(marks, r[i-1]) {
					cut = i
					break
				}
			}
		}
		if cut > 0 {
			break
		}
	}
	if cut <= 0 {
		return nil, e
	}
	a, e := prepareSplit(strings.TrimSpace(string(r[:cut])), prepare, depth+1)
	if e != nil {
		return nil, e
	}
	b, e := prepareSplit(strings.TrimSpace(string(r[cut:])), prepare, depth+1)
	if e != nil {
		return nil, e
	}
	return append(a, b...), nil
}

// playQueued streams narration through the v0.9.6 firmware queue: the next
// sentence is synthesized and uploaded while the current one plays, and the
// call returns only after the firmware reports every clip finished.
func playQueued(ctx context.Context, chunks []string, prepare func(string) (audioClip, error), send func(audioClip) error, query func() (dynQueueStatus, error), wait func(time.Duration) error) error {
	st, e := query()
	if e != nil {
		return e
	}
	base := st.Done
	sent := 0
	var total time.Duration
	pending := []audioClip{}
	for i := 0; i < len(chunks) || len(pending) > 0; {
		if e = ctx.Err(); e != nil {
			return e
		}
		if len(pending) == 0 {
			clips, e := prepareSplit(chunks[i], prepare, 0)
			i++
			if e != nil {
				return e
			}
			pending = clips
		}
		for {
			if st, e = query(); e != nil {
				return e
			}
			if st.Audio != "on" {
				return errVoiceMuted
			}
			if st.Free > 0 {
				break
			}
			if e = wait(150 * time.Millisecond); e != nil {
				return e
			}
		}
		if e = send(pending[0]); e != nil {
			return e
		}
		total += time.Duration(pending[0].samples) * time.Second / 16000
		pending = pending[1:]
		sent++
	}
	// Completion: firmware done counter, bounded by the audio length plus margin.
	deadline := 5*time.Second + total
	for waited := time.Duration(0); waited < deadline; waited += 200 * time.Millisecond {
		if st, e = query(); e != nil {
			return e
		}
		if st.Done-base >= sent || (st.Ready == 0 && st.Playing == 0) {
			if st.Done-base < sent {
				return fmt.Errorf("narration interrupted on display (%d of %d clips played)", st.Done-base, sent)
			}
			return nil
		}
		if e = wait(200 * time.Millisecond); e != nil {
			return e
		}
	}
	return fmt.Errorf("narration completion not confirmed by display")
}

// Match complete acknowledgements, never an echoed command or a partial number.
func voiceReply(out, ack string) (bool, error) {
	if e := firmwareVoiceError(out); e != nil {
		return false, e
	}
	lines := strings.Split(out, "\n")
	for _, l := range lines[:len(lines)-1] {
		if strings.HasSuffix(strings.TrimSpace(l), ack) {
			return true, nil
		}
	}
	return false, nil
}

// Only the existing serial owner invokes this. No second COM handle.
func transferClip(ctx context.Context, c audioClip, exchange func(string, string) error, chunk ...int) error {
	cmds, e := makeCommands(c.samples, c.data, chunk...)
	if e != nil {
		return e
	}
	begun := false
	committed := false
	defer func() {
		if begun && !committed {
			_ = exchange("home voice abort", "NOVA DYN ABORT")
		}
	}()
	for i, p := range cmds {
		if e = ctx.Err(); e != nil {
			return e
		}
		if e = exchange(p.text, p.ack); e != nil {
			if i == 0 && (errors.Is(e, errVoiceRejected) || errors.Is(e, errVoiceMuted)) {
				return e
			}
			if i == 0 {
				begun = true
			} // begin may have been accepted; clean up
			return fmt.Errorf("dynamic packet %d: %v", i, e) // do not replay uncertain transfer
		}
		begun = true
	}
	committed = true
	return nil
}

// v0.9.6: hardware warnings keep the measured value but vary the wording, so the
// gaming personality does not repeat one sentence. The first variant is the original.
var reactionVariants = map[string][]string{
	"temp:cpu":  {"Your CPU temperature is %d degrees Celsius.", "CPU at %d degrees. It is getting spicy in there.", "Heads up, the CPU is at %d degrees.", "CPU %d degrees. Maybe give it some air."},
	"temp:gpu":  {"Your GPU temperature is %d degrees Celsius.", "GPU at %d degrees. That card is working overtime.", "Heads up, the graphics card is at %d degrees.", "GPU %d degrees. Somebody turn on a fan."},
	"temp:both": {"Your CPU %d degrees and your GPU %d degrees Celsius.", "CPU %d and GPU %d degrees. Your PC is sweating.", "Both are hot. CPU %d, GPU %d degrees."},
	"fps":       {"Your frame rate is down to %d FPS.", "Only %d FPS right now. Hang in there.", "Frame rate dropped to %d. Not ideal, champion.", "%d frames per second. The pixels are struggling."},
}

func reactionSpeech(p utterance, ct, gt, fps int) string {
	pick := func(args ...any) string {
		v := reactionVariants[p.key]
		return fmt.Sprintf(v[rand.Intn(len(v))], args...)
	}
	switch p.key {
	case "temp:cpu":
		if ct >= 0 {
			return pick(ct)
		}
	case "temp:gpu":
		if gt >= 0 {
			return pick(gt)
		}
	case "temp:both":
		if ct >= 0 && gt >= 0 {
			return pick(ct, gt)
		}
	case "fps":
		if fps >= 0 {
			return pick(fps)
		}
	}
	return ""
}

type hardwareVoiceSample struct {
	cpu, gpu, ram, fps int
	at                 time.Time
}

func hardwareSpeech(s hardwareVoiceSample, now time.Time) string {
	if s.at.IsZero() || now.Sub(s.at) > 15*time.Second {
		return "Hardware readings are not available right now."
	}
	parts := []string{}
	if s.cpu >= 0 {
		parts = append(parts, fmt.Sprintf("CPU %d degrees", s.cpu))
	}
	if s.gpu >= 0 {
		parts = append(parts, fmt.Sprintf("GPU %d degrees", s.gpu))
	}
	if s.ram >= 0 {
		parts = append(parts, fmt.Sprintf("RAM %d percent", s.ram))
	}
	if s.fps >= 0 {
		parts = append(parts, fmt.Sprintf("%d FPS", s.fps))
	}
	if len(parts) == 0 {
		return "Hardware readings are not available right now."
	}
	return strings.Join(parts, ". ") + "."
}
func codexSpeech(five, week int) string {
	parts := []string{}
	if five >= 0 {
		parts = append(parts, fmt.Sprintf("%d percent for five hours", five))
	}
	if week >= 0 {
		parts = append(parts, fmt.Sprintf("%d percent this week", week))
	}
	if len(parts) == 0 {
		return "Codex usage is not available right now."
	}
	return "Codex remaining: " + strings.Join(parts, " and ") + "."
}
