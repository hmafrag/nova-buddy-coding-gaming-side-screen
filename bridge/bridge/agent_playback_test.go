package main

import (
	"context"
	"reflect"
	"testing"
	"time"
)

func TestAgentPlaybackPrefetch(t *testing.T) {
	now := time.Unix(100, 0)
	var seq []string
	var elapsed []time.Duration
	start := now
	err := playAgentChunks(context.Background(), []string{"a", "b", "c"}, func(s string) (audioClip, error) {
		seq = append(seq, "prepare "+s)
		now = now.Add(time.Second)
		return audioClip{samples: 32000}, nil
	}, func(c audioClip) error {
		seq = append(seq, "send")
		elapsed = append(elapsed, now.Sub(start))
		return nil
	}, func() time.Time { return now }, func(d time.Duration) error { seq = append(seq, "wait"); now = now.Add(d); return nil })
	if err != nil || !reflect.DeepEqual(seq, []string{"prepare a", "send", "prepare b", "wait", "send", "prepare c", "wait", "send", "wait"}) {
		t.Fatal(seq, err)
	}
	if elapsed[1]-elapsed[0] != 2350*time.Millisecond {
		t.Fatal(elapsed)
	}
}
