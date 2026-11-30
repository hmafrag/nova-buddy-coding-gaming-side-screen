package main

import (
	"testing"
	"time"
)

func TestConversationFollowupAndExpiry(t *testing.T) {
	now := time.Unix(100, 0)
	var c conversationWindow
	span := 30 * time.Second
	if c.active(now) {
		t.Fatal("initially armed")
	}
	intent, _ := commandIntent("joke", c.active(now))
	if intent != "" {
		t.Fatal("unarmed command")
	}
	c.renew(now, span)
	c.pause(now)
	now = now.Add(45 * time.Second)
	if c.active(now) || !c.resume(now) {
		t.Fatal("speech pause")
	}
	now = now.Add(20 * time.Second)
	intent, _ = commandIntent("joke", c.active(now))
	if intent != "joke" {
		t.Fatal("followup")
	}
	c.renew(now, span)
	now = now.Add(29 * time.Second)
	if !c.active(now) {
		t.Fatal("renewal")
	}
	now = now.Add(time.Second)
	if !c.expire(now) || c.active(now) {
		t.Fatal("timeout")
	}
	intent, _ = commandIntent("joke", c.active(now))
	if intent != "" {
		t.Fatal("expired command")
	}
}
func TestConversationPausePreservesRemaining(t *testing.T) {
	now := time.Unix(100, 0)
	var c conversationWindow
	c.renew(now, 30*time.Second)
	c.pause(now.Add(20 * time.Second))
	now = now.Add(time.Minute)
	if !c.resume(now) || !c.active(now.Add(9*time.Second)) || c.active(now.Add(10*time.Second)) {
		t.Fatal("remaining window")
	}
}
func TestConversationEndDoesNotResume(t *testing.T) {
	now := time.Unix(100, 0)
	var c conversationWindow
	c.renew(now, 30*time.Second)
	if a, _ := commandIntent("goodbye nova", c.active(now)); a != "end" {
		t.Fatal(a)
	}
	c.end()
	c.pause(now)
	if c.resume(now.Add(time.Second)) {
		t.Fatal("ended conversation resumed")
	}
}
func TestConversationConfigAndJokeAliases(t *testing.T) {
	c, e := parseListenConfig([]byte(`{"device":42,"confidence":0.45,"command_window_seconds":15}`))
	if e != nil || c.Conversation != 30 || *c.Device != 42 || c.Window != 15 {
		t.Fatal(c, e)
	}
	if _, e := parseListenConfig([]byte(`{"conversation_seconds":121}`)); e == nil {
		t.Fatal("invalid window")
	}
	for _, p := range []string{"joke", "me a joke", "make me laugh", "say something funny"} {
		if a, _ := commandIntent(p, true); a != "joke" {
			t.Fatal(p, a)
		}
	}
	if a, _ := commandIntent("this is not a joke", true); a != "" {
		t.Fatal("unrecognized phrase accepted")
	}
}
