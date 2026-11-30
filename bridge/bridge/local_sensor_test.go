package main

import (
	"fmt"
	"testing"
	"time"
)

func TestLocal(t *testing.T) {
	now := time.Now().UTC()
	stamp := now.Format(time.RFC3339Nano)
	for _, c := range []struct {
		body     string
		cpu, gpu int
		bad      bool
	}{
		{`"CPU":42,"GPU":51`, 42, 51, false},
		{`"CPU":0,"GPU":null`, 0, -1, false},
		{`"CPU":-1,"GPU":151`, -1, -1, false},
		{`"GPU":44`, -1, 44, false},
		{`"CPU":42,"Error":"failure"`, -1, -1, true},
		{`"CPU":"42"`, -1, -1, true},
	} {
		a, b, e := decodeLocal([]byte(fmt.Sprintf(`{%s,"UpdatedAt":%q}`, c.body, stamp)), now)
		if a != c.cpu || b != c.gpu || (e != nil) != c.bad {
			t.Fatalf("%s: %d %d %v", c.body, a, b, e)
		}
	}
	for _, dt := range []time.Duration{-11 * time.Second, 3 * time.Second} {
		_, _, e := decodeLocal([]byte(fmt.Sprintf(`{"CPU":42,"UpdatedAt":%q}`, now.Add(dt).Format(time.RFC3339Nano))), now)
		if e == nil {
			t.Fatal("accepted invalid time")
		}
	}
}
