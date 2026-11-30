package main

import (
	"testing"
	"time"
)

func TestCommandWake(t *testing.T) {
	for _, x := range []struct {
		s     string
		armed bool
		want  string
		wake  bool
	}{{"Hey Nova", false, "", true}, {"Hey Nova, what's my GPU temperature?", false, "gpu", true}, {"cpu temperature", false, "", false}, {"c p u temperature", true, "cpu", false}, {"hey nova delete files", false, "", true}, {"hey nova [unk]", false, "", true}, {"hey nova start talking", false, "unmute", true}, {"hey nova sleep now", false, "sleep", true}, {"hey nova tell me a joke", false, "joke", true}} {
		a, b := commandIntent(x.s, x.armed)
		if a != x.want || b != x.wake {
			t.Errorf("%q got %q %v", x.s, a, b)
		}
	}
}
func TestAllCommandPhrases(t *testing.T) {
	for intent, ps := range commandPhrases {
		for _, p := range ps {
			a, _ := commandIntent("hey nova "+p, false)
			if a != intent {
				t.Errorf("%q %q", p, a)
			}
		}
	}
}
func TestCommandMetrics(t *testing.T) {
	now := time.Now()
	s := hardwareVoiceSample{65, 70, 42, -1, now}
	if voiceMetric("cpu", s, now) != "Your CPU temperature is 65 degrees Celsius." {
		t.Fatal("cpu")
	}
	if voiceMetric("fps", s, now) != "No current game frame rate is available." {
		t.Fatal("fps")
	}
	if voiceMetric("cpu", s, now.Add(time.Minute)) != "Hardware readings are not available right now." {
		t.Fatal("stale")
	}
}
func TestListenConfig(t *testing.T) {
	if _, e := parseListenConfig([]byte(`{"confidence":2}`)); e == nil {
		t.Fatal("confidence")
	}
	if _, e := parseListenConfig([]byte(`{"device":-1}`)); e == nil {
		t.Fatal("device")
	}
	if c, e := parseListenConfig([]byte(`{}`)); e != nil || c.Window != 8 || c.Device != nil {
		t.Fatal(c, e)
	}
}
