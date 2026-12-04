package main

import (
	"encoding/json"
	"strings"
	"testing"
)

const testWrapper = `C:\NOVA\Bridge\NOVA-Claude-Wrapper.exe`

func TestEnsureClaudeWrapperInserts(t *testing.T) {
	in := "{\n    \"workbench.startupEditor\": \"none\",\n        \"chatgpt.x\": false\n}"
	out, changed := ensureClaudeWrapper([]byte(in), testWrapper)
	if !changed {
		t.Fatal("expected a change")
	}
	var v map[string]any
	if e := json.Unmarshal(out, &v); e != nil {
		t.Fatalf("invalid JSON: %v\n%s", e, out)
	}
	if v["claudeCode.claudeProcessWrapper"] != testWrapper || v["chatgpt.x"] != false || v["workbench.startupEditor"] != "none" {
		t.Fatalf("unexpected content: %v", v)
	}
}

func TestEnsureClaudeWrapperEmptyAndBOM(t *testing.T) {
	for _, in := range []string{"", "{}", "\xef\xbb\xbf{ }\n"} {
		out, changed := ensureClaudeWrapper([]byte(in), testWrapper)
		var v map[string]any
		if !changed || json.Unmarshal([]byte(strings.TrimPrefix(string(out), "\xef\xbb\xbf")), &v) != nil || v["claudeCode.claudeProcessWrapper"] != testWrapper {
			t.Fatalf("%q -> %q", in, out)
		}
	}
}

func TestEnsureClaudeWrapperKeepsExisting(t *testing.T) {
	in := `{"claudeCode.claudeProcessWrapper": "D:\\other.exe"}`
	if out, changed := ensureClaudeWrapper([]byte(in), testWrapper); changed || string(out) != in {
		t.Fatal("an existing wrapper value must not be touched")
	}
	if _, changed := ensureClaudeWrapper([]byte("[1,2]"), testWrapper); changed {
		t.Fatal("non-object content must not be touched")
	}
}
