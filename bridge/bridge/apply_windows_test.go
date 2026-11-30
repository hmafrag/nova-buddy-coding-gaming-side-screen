//go:build windows

package main

import "testing"

func TestApplyVoiceAndVisualLive(t *testing.T) {
	original := currentVoiceConfig()
	defer applyVoiceConfig(original)
	v := original
	v.Volume = 42
	applyVoiceConfig(v)
	if currentVoiceConfig() != v {
		t.Fatal("voice not updated")
	}
	originalVisual := currentVisualConfig()
	defer applyVisualConfig(originalVisual)
	c := originalVisual
	c.Theme = 5
	applyVisualConfig(c)
	if currentVisualConfig() != c {
		t.Fatal("visual config not updated")
	}
}
