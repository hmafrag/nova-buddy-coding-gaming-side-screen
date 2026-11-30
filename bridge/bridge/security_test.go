package main

import "testing"

func TestAutomaticUpdatePrivacy(t *testing.T) {
	c, _, _, _ := signedFixture(t)
	c.Automatic = true
	for _, s := range []string{c.Feed, "https://example.com/manifest.json", "https://github.com.evil.example/a/b", "https://github.com/a/b?secret=x"} {
		c.Feed = s
		if automaticUpdateAllowed(c) {
			t.Fatal("automatic check allowed", s)
		}
	}
	c.Feed = "https://github.com/example/NOVA"
	if !automaticUpdateAllowed(c) {
		t.Fatal("GitHub rejected")
	}
	c.Automatic = false
	if automaticUpdateAllowed(c) {
		t.Fatal("disabled check allowed")
	}
	c.Automatic = true
	c.Key = "bad"
	if automaticUpdateAllowed(c) {
		t.Fatal("invalid key accepted")
	}
}
