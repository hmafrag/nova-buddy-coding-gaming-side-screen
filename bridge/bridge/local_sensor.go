package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"
)

type LocalSample struct {
	CPU       *int
	GPU       *int
	UpdatedAt time.Time
	Error     string
}

func readLocalSensors(path string, now time.Time) (int, int, error) {
	f, e := os.Open(path)
	if e != nil {
		return -1, -1, fmt.Errorf("no local sample")
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 4097))
	if e != nil || len(b) > 4096 {
		return -1, -1, fmt.Errorf("invalid sample")
	}
	return decodeLocal(b, now)
}
func decodeLocal(b []byte, now time.Time) (int, int, error) {
	var s LocalSample
	if json.Unmarshal(b, &s) != nil || s.UpdatedAt.IsZero() {
		return -1, -1, fmt.Errorf("invalid sample")
	}
	if d := now.Sub(s.UpdatedAt); d > 10*time.Second || d < -2*time.Second {
		return -1, -1, fmt.Errorf("stale sample")
	}
	if s.Error != "" {
		return -1, -1, fmt.Errorf("sensor helper reports an error (see sensor.log)")
	}
	valid := func(v *int) int {
		if v == nil || *v < 0 || *v > 150 {
			return -1
		}
		return *v
	}
	return valid(s.CPU), valid(s.GPU), nil
}
