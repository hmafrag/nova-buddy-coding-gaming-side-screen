package main

import (
	"fmt"
	"strings"
)

func nativeClipID(lang, key string) (string, error) {
	if lang != "en" && lang != "da" {
		return "", fmt.Errorf("unsupported language")
	}
	switch key {
	case "test", "codex:success", "codex:waiting", "codex:error", "codex:warning", "claude:success", "claude:waiting", "claude:error", "claude:warning", "temp:both", "temp:cpu", "temp:gpu", "fps", "gaming:start", "gaming:end", "wake":
		return lang + "_" + strings.ReplaceAll(key, ":", "_"), nil
	}
	return "", fmt.Errorf("no native clip for %q", key)
}
