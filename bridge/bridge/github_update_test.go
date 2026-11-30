package main

import (
	"net/http"
	"testing"
)

func TestGitHubChannelURLs(t *testing.T) {
	c, r, _, _ := signedFixture(t)
	c.Feed = "https://github.com/example/NOVA-Buddy"
	for _, channel := range []string{"stable", "beta"} {
		c.Channel = channel
		base := c.Feed + "/releases/download/nova-" + channel + "/"
		if got := manifestLocation(c); got != base+"manifest.json" {
			t.Fatal(got)
		}
		if got := releaseLocation(c, r); got != base+r.File {
			t.Fatal(got)
		}
	}
	for _, s := range []string{"https://github.com.evil.example/a/b", "http://github.com/a/b", "https://github.com/a/b?x=1", "https://github.com/a/b.git", "https://github.com/a/b/extra", "https://github.com/a/.."} {
		if githubRepository(s) != "" {
			t.Fatal(s)
		}
	}
}
func TestGitHubRedirectPolicy(t *testing.T) {
	first, _ := http.NewRequest("GET", "https://github.com/example/NOVA-Buddy/releases/download/nova-stable/manifest.json", nil)
	for _, x := range []struct {
		url     string
		allowed bool
	}{
		{"https://release-assets.githubusercontent.com/signed?token=example", true},
		{"https://objects.githubusercontent.com/signed", true},
		{"http://release-assets.githubusercontent.com/signed", false},
		{"https://release-assets.githubusercontent.com.evil.example/signed", false},
		{"https://release-assets.githubusercontent.com:8443/signed", false},
		{"https://user@release-assets.githubusercontent.com/signed", false},
		{"https://github.com/other/repo", false},
	} {
		req, _ := http.NewRequest("GET", x.url, nil)
		if (updateRedirect(req, []*http.Request{first}) == nil) != x.allowed {
			t.Fatal(x)
		}
	}
	nonGit, _ := http.NewRequest("GET", "https://example.com/manifest.json", nil)
	target, _ := http.NewRequest("GET", "https://release-assets.githubusercontent.com/signed", nil)
	if updateRedirect(target, []*http.Request{nonGit}) == nil {
		t.Fatal("non-GitHub redirect accepted")
	}
	if updateRedirect(target, []*http.Request{first, first, first, first, first}) == nil {
		t.Fatal("unbounded redirects")
	}
}
