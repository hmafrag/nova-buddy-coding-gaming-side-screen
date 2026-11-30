package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAgentCodex(t *testing.T) {
	now := time.Now()
	cases := []struct{ kind, payload, state, text string }{
		{"event_msg", `{"type":"task_started"}`, "start", "Codex received your task."},
		{"response_item", `{"type":"reasoning","content":[{"type":"text","text":"private"}]}`, "thinking", ""},
		{"response_item", `{"type":"message","role":"assistant","phase":"commentary","content":[{"type":"output_text","text":"I am checking the tests."}]}`, "coding", "I am checking the tests."},
		{"response_item", `{"type":"message","role":"user","content":[{"type":"input_text","text":"secret prompt"}]}`, "", ""},
		{"response_item", `{"type":"custom_tool_call","name":"exec_command","input":"rm"}`, "running", ""},
		{"response_item", `{"type":"function_call","name":"request_user_input","arguments":"{\"questions\":[{\"question\":\"Which option should we use?\"}]}"}`, "waiting", "Which option should we use?"},
		{"event_msg", `{"type":"task_complete","last_agent_message":"Tests passed."}`, "complete", "Tests passed."},
		{"response_item", `{"type":"custom_tool_call_output","output":"private"}`, "", ""},
	}
	for _, c := range cases {
		line := fmt.Sprintf(`{"timestamp":%q,"type":%q,"payload":%s}`, now.Format(time.RFC3339Nano), c.kind, c.payload)
		ev, _ := decodeAgentRecord("codex", []byte(line), now)
		if ev.State != c.state || ev.Text != c.text {
			t.Errorf("%s: state=%q text=%q", c.payload, ev.State, ev.Text)
		}
	}
}
func TestAgentClaude(t *testing.T) {
	now := time.Now()
	cases := []struct{ kind, msg, state, text string }{
		{"assistant", `{"role":"assistant","content":[{"type":"thinking","thinking":"private"}]}`, "thinking", ""},
		{"assistant", `{"role":"assistant","content":[{"type":"text","text":"I found the issue."}]}`, "coding", "I found the issue."},
		{"assistant", `{"role":"assistant","content":[{"type":"tool_use","name":"AskUserQuestion","input":{"questions":[{"question":"Which design?"}]}}]}`, "waiting", "Which design?"},
		{"assistant", `{"role":"assistant","stop_reason":"end_turn","content":[{"type":"text","text":"Done."}]}`, "complete", "Done."},
		{"user", `{"role":"user","content":[{"type":"tool_result","content":"private"}]}`, "", ""},
		{"user", `{"role":"user","content":"private prompt"}`, "start", "Claude received your task."},
	}
	for _, c := range cases {
		line := fmt.Sprintf(`{"timestamp":%q,"type":%q,"message":%s}`, now.Format(time.RFC3339Nano), c.kind, c.msg)
		ev, _ := decodeAgentRecord("claude", []byte(line), now)
		if ev.State != c.state || ev.Text != c.text {
			t.Errorf("%s: %v", c.msg, ev)
		}
	}
}
func TestAgentPrivacy(t *testing.T) {
	for _, s := range []string{"password: example", "Bearer abc"} {
		if agentExcerpt(s) != "" {
			t.Fatal("unsafe text was not filtered")
		}
	}
	// v0.9.6: code and URLs are removed and never spoken; the rest is still read.
	for s, banned := range map[string]string{"Use ```code```": "code", "See https://example.test/a now": "example", "Run ```\ntoken=abc\n``` then": "token"} {
		if x := agentExcerpt(s); strings.Contains(x, banned) {
			t.Fatalf("%q spoke %q", s, x)
		}
	}
	if x := agentExcerpt(strings.Repeat("Test ", 100)); len([]rune(x)) > 100 {
		t.Fatal("oversized clip")
	}
	now := time.Now()
	line := fmt.Sprintf(`{"timestamp":%q,"type":"event_msg","payload":{"type":"task_started"}}`, now.Add(-time.Hour).Format(time.RFC3339Nano))
	if e, _ := decodeAgentRecord("codex", []byte(line), now); e.State != "" {
		t.Fatal("stale event")
	}
}
func TestAgentQuota(t *testing.T) {
	now := time.Now()
	raw := json.RawMessage(fmt.Sprintf(`{"primary":{"used_percent":21,"window_minutes":300,"resets_at":%d},"secondary":{"used_percent":50,"window_minutes":10080,"resets_at":%d}}`, now.Add(time.Hour).Unix(), now.Add(24*time.Hour).Unix()))
	q := sessionQuota(raw, now, now)
	if q["5h"].Value != 79 || q["week"].Value != 50 || q["5h"].Reset.IsZero() {
		t.Fatal(q)
	}
	if len(sessionQuota(json.RawMessage(`{"limit_id":"other","primary":{"used_percent":0,"window_minutes":300}}`), now, now)) != 0 {
		t.Fatal("foreign quota accepted")
	}
}
func TestAgentTail(t *testing.T) {
	p := filepath.Join(t.TempDir(), "session.jsonl")
	os.WriteFile(p, []byte("old\n"), 0600)
	c := agentCursor{offset: 4}
	var got []string
	appendTo := func(s string) {
		f, e := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0600)
		if e != nil {
			t.Fatal(e)
		}
		f.WriteString(s)
		f.Close()
	}
	read := func() {
		if e := c.read(p, func(b []byte) { got = append(got, string(b)) }); e != nil {
			t.Fatal(e)
		}
	}
	appendTo("new")
	read()
	if len(got) != 0 {
		t.Fatal(got)
	}
	appendTo("\n")
	read()
	read()
	appendTo(strings.Repeat("x", 300000) + "\nlast\n")
	read()
	if strings.Join(got, ",") != "new,last" {
		t.Fatal("old, duplicate or oversized record")
	}
}

func TestAgentLimitNotSuccess(t *testing.T) {
	now := time.Now()
	var turn agentTurn
	run := func(kind, payload string) agentEvent {
		line := fmt.Sprintf(`{"timestamp":%q,"type":%q,"payload":%s}`, now.Format(time.RFC3339Nano), kind, payload)
		e, _ := decodeAgentRecord("codex", []byte(line), now)
		return turn.accept(e)
	}
	if e := run("event_msg", `{"type":"task_started"}`); e.State != "thinking" {
		t.Fatal(e)
	}
	if e := run("event_msg", `{"type":"error","message":"You've hit your usage limit. Upgrade your plan or add credits to continue, or try again at 2:10 PM."}`); e.State != "warning" || !strings.Contains(e.Text, "usage limit") {
		t.Fatal(e)
	}
	if e := run("event_msg", `{"type":"task_complete","last_agent_message":"Done."}`); e.State != "" {
		t.Fatal("false success", e)
	}
	if e := run("event_msg", `{"type":"task_complete"}`); e.State != "" {
		t.Fatal("duplicate completion", e)
	}
	run("event_msg", `{"type":"task_started"}`)
	if e := run("event_msg", `{"type":"task_complete"}`); e.State != "idle" {
		t.Fatal("empty completion", e)
	}
	run("event_msg", `{"type":"task_started"}`)
	if e := run("response_item", `{"type":"message","role":"assistant","phase":"final_answer","content":[{"type":"output_text","text":"Tests passed."}]}`); e.State != "coding" {
		t.Fatal(e)
	}
	if e := run("event_msg", `{"type":"task_complete"}`); e.State != "success" {
		t.Fatal(e)
	}
	if e := run("event_msg", `{"type":"task_complete"}`); e.State != "" {
		t.Fatal(e)
	}
	run("event_msg", `{"type":"task_started"}`)
	if e := run("event_msg", `{"type":"task_complete","last_agent_message":"You've hit your usage limit."}`); e.State != "warning" {
		t.Fatal(e)
	}
}

func TestAgentFinalQuestionNotSuccess(t *testing.T) {
	now := time.Now()
	var turn agentTurn
	turn.accept(agentEvent{"codex", "start", "Codex received your task.", now})
	if e := turn.accept(agentEvent{"codex", "final", "Which option?", now}); e.State != "waiting" {
		t.Fatal(e)
	}
	if e := turn.accept(agentEvent{"codex", "complete", "", now}); e.State != "" {
		t.Fatal(e)
	}
}
