package main

import (
	"encoding/hex"
	"fmt"
	"hash/fnv"
	"strings"
	"testing"
	"time"
)

func fixtureMirror() string {
	p := make([]byte, mirrorW*2)
	p[1] = 0xf8
	p[2] = 0xe0
	p[3] = 0x07
	p[4] = 0x1f
	h := fnv.New32a()
	var b strings.Builder
	b.WriteString("echo\r\n" + mirrorBegin + "\r\n")
	for y := 0; y < mirrorH; y++ {
		h.Write(p)
		fmt.Fprintf(&b, "%s%02d %s\r\n", mirrorRow, y, hex.EncodeToString(p))
	}
	fmt.Fprintf(&b, "%s%08x\r\n", mirrorEnd, h.Sum32())
	return b.String()
}
func TestMirrorPixels(t *testing.T) {
	b, e := parseMirror(fixtureMirror())
	if e != nil || len(b) != mirrorW*mirrorH*4 {
		t.Fatal(e)
	}
	if hex.EncodeToString(b[:12]) != "0000ff0000ff0000ff000000" {
		t.Fatal(hex.EncodeToString(b[:12]))
	}
}
func TestMirrorBadChecksum(t *testing.T) {
	s := strings.Replace(fixtureMirror(), "00f8", "00f0", 1)
	if _, e := parseMirror(s); e == nil {
		t.Fatal("tamper accepted")
	}
}
func TestMirrorMissingRows(t *testing.T) {
	s := fixtureMirror()
	lines := strings.Split(s, "\n")
	if _, e := parseMirror(strings.Join(append(lines[:3], lines[4:]...), "\n")); e == nil {
		t.Fatal("missing row accepted")
	}
}
func TestMirrorBounds(t *testing.T) {
	for _, s := range []string{strings.Repeat("x", mirrorLimit+1), mirrorBegin, strings.Replace(fixtureMirror(), "ROW 00", "ROW 99", 1)} {
		if _, e := parseMirror(s); e == nil {
			t.Fatal("invalid frame accepted")
		}
	}
}
func TestMirrorFresh(t *testing.T) {
	n := time.Now()
	if !mirrorFresh(n, n) || mirrorFresh(n, n.Add(-16*time.Second)) || mirrorFresh(n, time.Time{}) || mirrorFresh(n, n.Add(time.Second)) {
		t.Fatal("invalid freshness")
	}
}

func TestMirrorFastScheduling(t *testing.T) {
	for _, c := range []struct{ elapsed, want time.Duration }{
		{0, time.Second}, {100 * time.Millisecond, 900 * time.Millisecond},
		{650 * time.Millisecond, 350 * time.Millisecond}, {time.Second, 500 * time.Millisecond},
		{3 * time.Second, 1500 * time.Millisecond},
	} {
		if got := mirrorNextDelay(c.elapsed, 0); got != c.want {
			t.Errorf("elapsed %v: got %v want %v", c.elapsed, got, c.want)
		}
	}
}
func TestMirrorFailureBackoff(t *testing.T) {
	for i, want := range []time.Duration{2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second, 16 * time.Second} {
		if got := mirrorNextDelay(time.Second, i+1); got != want {
			t.Errorf("failure %d: %v", i+1, got)
		}
	}
	if mirrorNextDelay(100*time.Millisecond, 0) != 900*time.Millisecond {
		t.Fatal("normal cadence not restored")
	}
}

func streamFixture(base string, rows []string, pixels []byte) string {
	return mirrorBeginV2 + base + "\r\n" + strings.Join(rows, "\r\n") + "\r\n" + fmt.Sprintf("%s%08x\r\n", mirrorEnd, mirrorHash(pixels))
}
func TestStreamFullAndDelta(t *testing.T) {
	p := make([]byte, mirrorW*mirrorH*2)
	var rows []string
	for y := 0; y < mirrorH; y++ {
		rows = append(rows, fmt.Sprintf("%s%02d R 780000", mirrorRow, y))
	}
	raw := streamFixture("full", rows, p)
	got, e := parseMirrorV2(raw, nil)
	if e != nil || len(got) != len(p) || mirrorHash(got) != mirrorHash(p) {
		t.Fatal(e)
	}
	if len(raw) >= len(fixtureMirror())/10 {
		t.Fatal("solid frame not compact")
	}
	base := fmt.Sprintf("%08x", mirrorHash(p))
	for x := 0; x < mirrorW; x++ {
		p[2*x] = 0x1f
	}
	d := streamFixture(base, []string{mirrorRow + "00 R 781f00"}, p)
	out, e := parseMirrorV2(d, got)
	if e != nil || mirrorHash(out) != mirrorHash(p) || got[0] != 0 {
		t.Fatal(e)
	}
	if _, e = parseMirrorV2(d, nil); e == nil {
		t.Fatal("missing base accepted")
	}
	if _, e = parseMirrorV2(d, out); e == nil {
		t.Fatal("wrong base accepted")
	}
	unchanged := streamFixture(fmt.Sprintf("%08x", mirrorHash(out)), nil, out)
	if _, e = parseMirrorV2(unchanged, out); e != nil {
		t.Fatal(e)
	}
}
func TestStreamRejectMalformed(t *testing.T) {
	p := make([]byte, mirrorW*mirrorH*2)
	base := fmt.Sprintf("%08x", mirrorHash(p))
	for _, rows := range [][]string{{mirrorRow + "00 R 000000"}, {mirrorRow + "00 R 790000"}, {mirrorRow + "00 R 770000"}, {mirrorRow + "00 R 780000", mirrorRow + "00 R 780000"}, {mirrorRow + "68 R 780000"}, {mirrorRow + "00 H 00"}, {mirrorRow + "00 X 780000"}, {mirrorRow + "00 R 780001"}} {
		if _, e := parseMirrorV2(streamFixture(base, rows, p), p); e == nil {
			t.Fatalf("accepted %v", rows)
		}
	}
	if _, e := parseMirrorV2(streamFixture("full", nil, p), nil); e == nil {
		t.Fatal("incomplete full")
	}
}
func TestStreamScheduling(t *testing.T) {
	if mirrorStreamDelay(20*time.Millisecond, 0) != 180*time.Millisecond || mirrorStreamDelay(time.Second, 0) != 250*time.Millisecond || mirrorStreamDelay(0, 2) != 4*time.Second {
		t.Fatal("bad scheduling")
	}
}
