package main

import "strings"

// A visible editor window, rather than a running helper process, owns coding mode.
func isVSCodeExecutable(name string) bool {
	return strings.EqualFold(name, "Code.exe") || strings.EqualFold(name, "Code - Insiders.exe")
}

func selectActivityMode(gaming, editorOpen bool) string {
	if gaming {
		return "gaming"
	}
	if editorOpen {
		return "coding"
	}
	return "desktop"
}
