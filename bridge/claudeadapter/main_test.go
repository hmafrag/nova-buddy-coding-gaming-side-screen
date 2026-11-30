package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestQuotaOnly(t *testing.T) {
	now := time.Now()
	u := 22.5
	r := now.Add(time.Hour).Unix()
	w := validWindow(&window{&u, &r}, now)
	if remaining(w) != "77%" {
		t.Fatal(w)
	}
	if validWindow(&window{&u, nil}, now) != nil {
		t.Fatal("missing reset")
	}
	dir := t.TempDir()
	if e := writeJSON(dir, "q.json", report{now, rate{Five: w}}); e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(filepath.Join(dir, "q.json"))
	if e != nil || !json.Valid(b) {
		t.Fatal(e)
	}
}
