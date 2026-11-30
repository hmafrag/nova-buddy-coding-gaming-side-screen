package main

import (
	"encoding/hex"
	"fmt"
	"hash/fnv"
	"strconv"
	"strings"
	"time"
)

const mirrorW, mirrorH = 120, 68
const mirrorLimit = 45000
const mirrorBegin = "NOVA MIRROR BEGIN V1 120 68"
const mirrorRow = "NOVA MIRROR ROW "
const mirrorEnd = "NOVA MIRROR END "

// Only complete, ordered, checksum-verified frames are displayed. Input is bounded.
func parseMirror(raw string) ([]byte, error) {
	if len(raw) > mirrorLimit {
		return nil, fmt.Errorf("mirror response too large")
	}
	start := false
	row := 0
	pixels := make([]byte, 0, mirrorW*mirrorH*2)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if !start {
			if strings.HasSuffix(line, mirrorBegin) {
				start = true
			}
			continue
		}
		if strings.HasPrefix(line, mirrorRow) {
			p := strings.Split(strings.TrimPrefix(line, mirrorRow), " ")
			if len(p) != 2 || row >= mirrorH || p[0] != fmt.Sprintf("%02d", row) || len(p[1]) != mirrorW*4 {
				return nil, fmt.Errorf("invalid mirror row")
			}
			b, e := hex.DecodeString(p[1])
			if e != nil {
				return nil, e
			}
			pixels = append(pixels, b...)
			row++
		} else if strings.HasPrefix(line, mirrorEnd) {
			s := strings.TrimPrefix(line, mirrorEnd)
			if len(s) != 8 || row != mirrorH {
				return nil, fmt.Errorf("incomplete frame")
			}
			expected, e := strconv.ParseUint(s, 16, 32)
			if e != nil {
				return nil, e
			}
			h := fnv.New32a()
			_, _ = h.Write(pixels)
			if uint32(expected) != h.Sum32() {
				return nil, fmt.Errorf("mirror checksum mismatch")
			}
			return mirrorBGRA(pixels), nil
		} else if strings.HasPrefix(line, "NOVA MIRROR") || strings.Contains(line, "NOVA ERROR:") {
			return nil, fmt.Errorf("invalid mirror response")
		}
	}
	return nil, fmt.Errorf("incomplete frame")
}
func mirrorBGRA(pixels []byte) []byte {
	out := make([]byte, mirrorW*mirrorH*4)
	for i := 0; i < len(pixels)/2; i++ {
		v := uint16(pixels[2*i]) | uint16(pixels[2*i+1])<<8
		r, g, b := byte(v>>11), byte(v>>5&63), byte(v&31)
		out[4*i] = b<<3 | b>>2
		out[4*i+1] = g<<2 | g>>4
		out[4*i+2] = r<<3 | r>>2
	}
	return out
}
func mirrorFresh(now, at time.Time) bool {
	return !at.IsZero() && !now.Before(at) && now.Sub(at) <= 15*time.Second
}

// Keep the serial worker available to touch, voice and metrics between captures.
// A slow transfer gets a proportionately longer gap; failures back off.
const mirrorTargetPeriod = time.Second
const mirrorMinGap = 350 * time.Millisecond

func mirrorNextDelay(elapsed time.Duration, failures int) time.Duration {
	if failures > 0 {
		if failures > 4 {
			failures = 4
		}
		return time.Duration(1<<failures) * time.Second
	}
	if elapsed < 0 {
		elapsed = 0
	}
	gap := elapsed / 2
	if gap < mirrorMinGap {
		gap = mirrorMinGap
	}
	if remaining := mirrorTargetPeriod - elapsed; remaining > gap {
		gap = remaining
	}
	return gap
}

const mirrorBeginV2 = "NOVA MIRROR BEGIN V2 120 68 "

func mirrorHash(b []byte) uint32 { h := fnv.New32a(); h.Write(b); return h.Sum32() }

// Delta rows only apply to the exact previously verified base. Full frames must supply every row.
func parseMirrorV2(raw string, previous []byte) ([]byte, error) {
	bad := func() ([]byte, error) { return nil, fmt.Errorf("invalid compressed mirror frame") }
	if len(raw) > mirrorLimit {
		return bad()
	}
	var pixels []byte
	last := -1
	rows := 0
	full := false
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if pixels == nil {
			i := strings.Index(line, mirrorBeginV2)
			if i < 0 {
				continue
			}
			base := line[i+len(mirrorBeginV2):]
			full = base == "full"
			if full {
				pixels = make([]byte, mirrorW*mirrorH*2)
			} else {
				if len(previous) != mirrorW*mirrorH*2 || base != fmt.Sprintf("%08x", mirrorHash(previous)) {
					return bad()
				}
				pixels = append([]byte(nil), previous...)
			}
			continue
		}
		if strings.HasPrefix(line, mirrorRow) {
			p := strings.Split(strings.TrimPrefix(line, mirrorRow), " ")
			if len(p) != 3 || len(p[0]) != 2 {
				return bad()
			}
			y, e := strconv.Atoi(p[0])
			if e != nil || y <= last || y >= mirrorH || y < 0 || p[0] != fmt.Sprintf("%02d", y) {
				return bad()
			}
			last = y
			rows++
			if len(p[2]) > mirrorW*4 {
				return bad()
			}
			b, e := hex.DecodeString(p[2])
			if e != nil {
				return bad()
			}
			dst := pixels[y*mirrorW*2 : (y+1)*mirrorW*2]
			switch p[1] {
			case "H":
				if len(b) != len(dst) {
					return bad()
				}
				copy(dst, b)
			case "R":
				if len(b)%3 != 0 {
					return bad()
				}
				x := 0
				for i := 0; i < len(b); i += 3 {
					n := int(b[i])
					if n == 0 || x+n > mirrorW {
						return bad()
					}
					for j := 0; j < n; j++ {
						dst[2*x] = b[i+1]
						dst[2*x+1] = b[i+2]
						x++
					}
				}
				if x != mirrorW {
					return bad()
				}
			default:
				return bad()
			}
		} else if strings.HasPrefix(line, mirrorEnd) {
			if full && rows != mirrorH {
				return bad()
			}
			if strings.TrimPrefix(line, mirrorEnd) != fmt.Sprintf("%08x", mirrorHash(pixels)) {
				return bad()
			}
			return pixels, nil
		} else if strings.HasPrefix(line, "NOVA MIRROR") || strings.Contains(line, "NOVA ERROR:") {
			return bad()
		}
	}
	return bad()
}
func mirrorStreamDelay(elapsed time.Duration, failures int) time.Duration {
	if failures > 0 {
		return mirrorNextDelay(elapsed, failures)
	}
	gap := elapsed / 4
	if gap < 60*time.Millisecond {
		gap = 60 * time.Millisecond
	}
	if remaining := 200*time.Millisecond - elapsed; remaining > gap {
		gap = remaining
	}
	return gap
}
