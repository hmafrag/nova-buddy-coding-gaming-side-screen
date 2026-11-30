package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestClaudeQuota095(t *testing.T) {
	now := time.Now()
	raw := []byte(fmt.Sprintf(`{"updated_at":%q,"rate_limits":{"five_hour":{"used_percentage":23.5,"resets_at":%d},"seven_day":{"used_percentage":60,"resets_at":%d}}}`, now.Format(time.RFC3339Nano), now.Add(time.Hour).Unix(), now.Add(24*time.Hour).Unix()))
	q := parseClaudeQuota(raw, now)
	if q["5h"].Value != 76 || q["week"].Value != 40 {
		t.Fatal(q)
	}
	var a, b quotaState
	if got := dualQuotaWithClaude(&a, &b, q, now); got != "-1,-1,60,1440" {
		t.Fatal(got)
	}
	// v0.9.6: readings persist while idle, until each window's own reset.
	if q := parseClaudeQuota(raw, now.Add(16*time.Minute)); q["5h"].Value != 76 || q["week"].Value != 40 {
		t.Fatal("idle reading dropped", q)
	}
	if q := parseClaudeQuota(raw, now.Add(61*time.Minute)); len(q) != 1 || q["week"].Value != 40 {
		t.Fatal("5h must expire at its reset", q)
	}
	if len(parseClaudeQuota(raw, now.Add(25*time.Hour))) != 0 {
		t.Fatal("expired")
	}
	if len(parseClaudeQuota([]byte(`{"rate_limits":{"five_hour":{"used_percentage":0}}}`), now)) != 0 {
		t.Fatal("invalid")
	}
}
func TestClaudeLimit095(t *testing.T) {
	now := time.Now()
	msg := fmt.Sprintf(`{"timestamp":%q,"type":"assistant","isApiErrorMessage":true,"message":{"role":"assistant","content":[{"type":"text","text":"You've hit your limit"}]}}`, now.Format(time.RFC3339Nano))
	ev, _ := decodeAgentRecord("claude", []byte(msg), now)
	if ev.State != "warning" {
		t.Fatal(ev)
	}
}
func TestNarration095(t *testing.T) {
	s := strings.Repeat("I am checking the current project. ", 30)
	chunks := narrationChunks(s)
	if len(chunks) < 2 || len(chunks) > 20 { // v0.9.6: up to 900 characters, complete sentences
		t.Fatal(chunks)
	}
	for _, p := range chunks {
		if len([]rune(p)) > narrationChunkMax || p == "" {
			t.Fatal(p)
		}
	}
	if len(narrationChunks("password: secret")) != 0 {
		t.Fatal("sensitive text")
	}
}
func TestLowFPS095(t *testing.T) {
	s := "ProcessID,SwapChainAddress,MsBetweenPresents\n" + strings.Repeat("8,a,10\n", 99) + "8,a,50\n"
	f, l, e := presentedFPSStats(strings.NewReader(s), 8)
	if e != nil || f != 96 || l != 20 {
		t.Fatal(f, l, e)
	}
	_, l, e = presentedFPSStats(strings.NewReader("ProcessID,SwapChainAddress,MsBetweenPresents\n"+strings.Repeat("8,a,10\n", 3)), 8)
	if e != nil || l != -1 {
		t.Fatal(l, e)
	}
}
func TestClaudeMissingWindow095(t *testing.T) {
	now := time.Now()
	b, _ := json.Marshal(claudeQuotaReport{Updated: now})
	if len(parseClaudeQuota(b, now)) != 0 {
		t.Fatal("made up quota")
	}
}

func TestClaudeCallbackFix2(t *testing.T) {
	now := time.Now()
	if claudeCallbackStatus(nil, now) != "no statusline callback recorded" {
		t.Fatal("missing")
	}
	raw := []byte(fmt.Sprintf(`{"updated_at":%q,"five_hour_present":true,"five_hour_valid":true,"quota_write_ok":false}`, now.Format(time.RFC3339Nano)))
	if claudeCallbackStatus(raw, now) != "quota file write failed" {
		t.Fatal(claudeCallbackStatus(raw, now))
	}
	if claudeCallbackStatus(raw, now.Add(time.Hour)) != "callback stale" {
		t.Fatal("stale")
	}
}
