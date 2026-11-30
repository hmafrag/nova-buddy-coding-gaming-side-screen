package main

import (
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
)

// Presented FPS, not monitor refresh rate or generated/displayed FPS. Select the
// swap chain with the largest count of valid intervals instead of adding chains.
func presentedFPS(r io.Reader, pid uint32) (int, error) {
	f, _, e := presentedFPSStats(r, pid)
	return f, e
}
func presentedFPSStats(r io.Reader, pid uint32) (int, int, error) {
	c := csv.NewReader(r)
	c.FieldsPerRecord = -1
	header, e := c.Read()
	if e != nil {
		return -1, -1, e
	}
	idx := map[string]int{}
	for i, v := range header {
		idx[strings.ToLower(strings.TrimSpace(strings.TrimPrefix(v, "\ufeff")))] = i
	}
	p, pok := idx["processid"]
	s, sok := idx["swapchainaddress"]
	m, mok := idx["msbetweenpresents"]
	if !pok || !sok || !mok {
		return -1, -1, fmt.Errorf("PresentMon CSV columns missing")
	}
	type stat struct {
		n      int
		sum    float64
		frames []float64
	}
	groups := map[string]stat{}
	for {
		row, e := c.Read()
		if e == io.EOF {
			break
		}
		if e != nil {
			return -1, -1, e
		}
		if len(row) <= p || len(row) <= s || len(row) <= m {
			continue
		}
		id, e := strconv.ParseUint(strings.TrimSpace(row[p]), 10, 32)
		if e != nil || uint32(id) != pid {
			continue
		}
		v, e := strconv.ParseFloat(strings.TrimSpace(row[m]), 64)
		if e != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 || v > 5000 {
			continue
		}
		key := row[s]
		if key == "" {
			continue
		}
		a := groups[key]
		a.n++
		a.sum += v
		a.frames = append(a.frames, v)
		groups[key] = a
	}
	var best stat
	bestKey := ""
	for key, a := range groups {
		if a.n > best.n || (a.n == best.n && (bestKey == "" || key < bestKey)) {
			best = a
			bestKey = key
		}
	}
	if best.n < 3 || best.sum <= 0 {
		return -1, -1, fmt.Errorf("not enough game frames")
	}
	fps := int(math.Round(1000 * float64(best.n) / best.sum))
	if fps < 0 || fps > 9999 {
		return -1, -1, fmt.Errorf("FPS outside range")
	}
	low := -1
	if best.n >= 100 {
		sort.Float64s(best.frames)
		n := (best.n + 99) / 100
		var sum float64
		for _, v := range best.frames[best.n-n:] {
			sum += v
		}
		low = int(math.Round(1000 * float64(n) / sum))
	}
	return fps, low, nil
}

// staleFPSSession reports whether an ETW session name is a per-PID session left
// behind by an earlier Bridge ("NOVA-FPS-<digits>"). Nothing else is ever stopped.
func staleFPSSession(name string) bool {
	const prefix = "NOVA-FPS-"
	if !strings.HasPrefix(name, prefix) || len(name) == len(prefix) {
		return false
	}
	for _, r := range name[len(prefix):] {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
