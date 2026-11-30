package main

import (
	"strings"
	"unicode"
)

// The display label is deliberately separate from the exact device identifier
// used by the microphone engine to match the selected device.
func displayMicName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "Not selected"
	}
	if i := strings.Index(strings.ToLower(name), "@system32"); i >= 0 {
		name = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(name[:i]), "("))
		if name == "" {
			return "Selected microphone"
		}
	}
	name = strings.Join(strings.FieldsFunc(name, unicode.IsSpace), " ")
	r := []rune(name)
	if len(r) > 65 {
		return string(r[:62]) + "..."
	}
	return name
}

func productVersion(v string) string {
	if i := strings.Index(v, "-beta."); i >= 0 {
		return v[:i] + " Beta"
	}
	return v
}
