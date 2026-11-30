//go:build windows

package main

import (
	"syscall"
	"time"
)

type touchLink struct {
	next    time.Time
	replies replySelector
	last    string
}

func (t *touchLink) tick(h syscall.Handle) {
	if time.Now().Before(t.next) {
		return
	}
	t.next = time.Now().Add(time.Second)
	listenMu.Lock()
	mode := listenMode
	listenMu.Unlock()
	active := "0"
	if mode != "off" {
		active = "1"
	}
	if _, err := drain(h, 120*time.Millisecond); err != nil {
		return
	}
	if err := write(h, "home buddyui poll "+active+"\n"); err != nil {
		return
	}
	deadline := time.Now().Add(650 * time.Millisecond)
	raw := ""
	for time.Now().Before(deadline) {
		b, err := drain(h, 150*time.Millisecond)
		if err != nil {
			return
		}
		raw += b
		if len(raw) > 16384 {
			return
		}
		if n, ok := touchEvent(raw); ok {
			t.handle(n)
			return
		}
	}
}
func (t *touchLink) handle(n int) {
	select {
	case <-stop:
		return
	default:
	}
	switch n {
	case 1:
		// Deliberate touch starts a single command window, restores wake mode when it was enabled.
		listenMu.Lock()
		if listenMode != "once" {
			resume := listenMode == "wake"
			listenerStartLocked("once")
			if resume {
				touchResumeGeneration = listenGeneration
			}
		}
		listenMu.Unlock()
	case 2:
		listenerToggle()
	case 3:
		if e := executeVoiceCommand("joke", &t.replies, &t.last); e != nil {
			recoveryLog("Touch joke: " + e.Error())
		}
	case 4:
		if e := executeVoiceCommand("surprise", &t.replies, &t.last); e != nil {
			recoveryLog("Touch talk: " + e.Error())
		}
	case touchStop:
		stopSpeaking()
		recoveryLog("Touch stop: message stopped by a tap on NOVA")
	}
}
