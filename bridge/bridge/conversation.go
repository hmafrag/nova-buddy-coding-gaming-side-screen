package main

import "time"

// A conversation owns a bounded listening window, paused during TTS/USB playback.
// Only a recognized wake or accepted command renews it; unrelated speech cannot.
type conversationWindow struct {
	until     time.Time
	remaining time.Duration
}

func (c *conversationWindow) active(now time.Time) bool {
	return !c.until.IsZero() && now.Before(c.until)
}
func (c *conversationWindow) renew(now time.Time, length time.Duration) {
	c.until = now.Add(length)
	c.remaining = 0
}
func (c *conversationWindow) end() { c.until = time.Time{}; c.remaining = 0 }
func (c *conversationWindow) expire(now time.Time) bool {
	if !c.until.IsZero() && !now.Before(c.until) {
		c.end()
		return true
	}
	return false
}
func (c *conversationWindow) pause(now time.Time) {
	if c.until.IsZero() {
		return
	}
	if c.active(now) {
		c.remaining = c.until.Sub(now)
	} else {
		c.remaining = 0
	}
	c.until = time.Time{}
}
func (c *conversationWindow) resume(now time.Time) bool {
	if c.remaining <= 0 {
		return c.active(now)
	}
	c.until = now.Add(c.remaining)
	c.remaining = 0
	return true
}
