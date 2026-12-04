package main

import (
	"bytes"
	"encoding/json"
)

// v1.0.2: Claude 5H/Week usage reaches NOVA only when the VS Code extension
// starts Claude through NOVA-Claude-Wrapper.exe (setting
// claudeCode.claudeProcessWrapper). Other tools that rewrite settings.json
// have dropped that line, which silently stopped the usage readings.
const claudeWrapperKey = `"claudeCode.claudeProcessWrapper"`

// ensureClaudeWrapper returns settings.json content that contains the wrapper
// setting. Existing content (comments, other keys, a user's own wrapper value)
// is kept as it is: the key is only inserted when it is absent.
func ensureClaudeWrapper(content []byte, wrapper string) ([]byte, bool) {
	if bytes.Contains(content, []byte(claudeWrapperKey)) {
		return content, false
	}
	value, _ := json.Marshal(wrapper)
	body := bytes.TrimSpace(bytes.TrimPrefix(content, []byte("\xef\xbb\xbf")))
	if len(body) == 0 {
		return []byte("{\n    " + claudeWrapperKey + ": " + string(value) + "\n}\n"), true
	}
	i := bytes.IndexByte(content, '{')
	if i < 0 || bytes.IndexByte(body, '{') != 0 {
		return content, false // not a settings object we understand; leave it alone
	}
	rest := bytes.TrimSpace(content[i+1:])
	sep := ","
	if len(rest) > 0 && rest[0] == '}' {
		sep = "" // empty object
	}
	out := make([]byte, 0, len(content)+len(wrapper)+64)
	out = append(out, content[:i+1]...)
	out = append(out, "\n    "+claudeWrapperKey+": "+string(value)+sep...)
	out = append(out, content[i+1:]...)
	return out, true
}
