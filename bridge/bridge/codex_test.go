package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestQuotaZeroAndFull(t *testing.T) {
	var r Result
	if e := json.Unmarshal([]byte(`{"rateLimitsByLimitId":{"codex":{"primary":{"usedPercent":0,"windowDurationMins":300},"secondary":{"usedPercent":100,"windowDurationMins":10080}}}}`), &r); e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	s := quotaState{}
	s.update(quotaReadings(r, now), now, "ok")
	a, b, _, _ := s.read(now)
	if a != 100 || b != 0 {
		t.Fatal(a, b)
	}
	s.failure("temporary offline")
	a, b, _, _ = s.read(now.Add(5 * time.Minute))
	if a != 100 || b != 0 {
		t.Fatal(a, b)
	}
	a, b, _, _ = s.read(now.Add(15 * time.Minute))
	if a != -1 || b != -1 {
		t.Fatal(a, b)
	}
}
func TestQuotaResetAndMissing(t *testing.T) {
	now := time.Unix(1000, 0)
	var r Result
	json.Unmarshal([]byte(`{"rateLimits":{"primary":{"usedPercent":70,"windowDurationMins":300,"resetsAt":1030},"secondary":{"windowDurationMins":10080}}}`), &r)
	s := quotaState{}
	s.update(quotaReadings(r, now), now, "ok")
	a, b, _, _ := s.read(now)
	if a != 30 || b != -1 {
		t.Fatal(a, b)
	}
	a, _, _, _ = s.read(now.Add(30 * time.Second))
	if a != -1 {
		t.Fatal(a)
	}
	if len(quotaReadings(r, now.Add(time.Minute))) != 0 {
		t.Fatal("expired quota accepted")
	}
}
func TestQuotaWrongWindow(t *testing.T) {
	var r Result
	json.Unmarshal([]byte(`{"rateLimits":{"primary":{"usedPercent":5,"windowDurationMins":60},"secondary":{"usedPercent":101,"windowDurationMins":10080}}}`), &r)
	if len(quotaReadings(r, time.Now())) != 0 {
		t.Fatal("invalid quota")
	}
}
func TestQuotaRPC(t *testing.T) {
	var b bytes.Buffer
	r, e := rpc(&b, strings.NewReader("{\"id\":1,\"result\":{}}\n{\"method\":\"notice\"}\n{\"id\":2,\"result\":{\"rateLimits\":{\"primary\":{\"usedPercent\":20,\"windowDurationMins\":300}}}}\n"))
	if e != nil || quotaReadings(r, time.Now())["5h"].Value != 80 || !strings.Contains(b.String(), "account/rateLimits/read") || strings.Contains(b.String(), "turn/start") {
		t.Fatal(e, b.String())
	}
}
func TestQuotaRPCError(t *testing.T) {
	var b bytes.Buffer
	_, e := rpc(&b, strings.NewReader("{\"id\":1,\"result\":{}}\n{\"id\":2,\"error\":{\"code\":-1}}\n"))
	if e == nil {
		t.Fatal("accepted error")
	}
}
