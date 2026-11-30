package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

type auditTransport func(*http.Request) (*http.Response, error)

func (f auditTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Exercise the actual HTTP client redirect path, signed manifest, and real built PE payload.
// Transport is injected, so this is not a live GitHub test.
func TestGitHubPublisherIntegration(t *testing.T) {
	dir := os.Getenv("NOVA_AUDIT_FIXTURE")
	if dir == "" {
		t.Skip("set NOVA_AUDIT_FIXTURE to publisher-created test assets")
	}
	key, err := os.ReadFile(filepath.Join(dir, "public.txt"))
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	exe, err := os.ReadFile(filepath.Join(dir, "NOVA-Bridge-stream-beta2.exe"))
	if err != nil {
		t.Fatal(err)
	}
	c := updateConfig{Feed: "https://github.com/example/NOVA-Downloads", Key: string(bytes.TrimSpace(key)), Channel: "beta"}
	base := c.Feed + "/releases/download/nova-beta/"
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	mode := "valid"
	seen := 0
	http.DefaultTransport = auditTransport(func(req *http.Request) (*http.Response, error) {
		seen++
		response := func(status int, data []byte, location string) *http.Response {
			h := make(http.Header)
			if location != "" {
				h.Set("Location", location)
			}
			return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(bytes.NewReader(data)), Request: req}
		}
		switch req.URL.String() {
		case base + "manifest.json":
			if mode == "404" {
				return response(404, nil, ""), nil
			}
			if mode == "evil" {
				return response(302, nil, "https://evil.example/manifest"), nil
			}
			return response(302, nil, "https://release-assets.githubusercontent.com/manifest?signature=test"), nil
		case base + "NOVA-Bridge-stream-beta2.exe":
			return response(302, nil, "https://objects.githubusercontent.com/asset?signature=test"), nil
		case "https://release-assets.githubusercontent.com/manifest?signature=test":
			return response(200, manifest, ""), nil
		case "https://objects.githubusercontent.com/asset?signature=test":
			if mode == "tamper" {
				bad := bytes.Clone(exe)
				bad[len(bad)-1] ^= 1
				return response(200, bad, ""), nil
			}
			return response(200, exe, ""), nil
		default:
			return nil, fmt.Errorf("unexpected request %s", req.URL)
		}
	})
	ctx := context.Background()
	r, _, err := checkRelease(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	if r.Version != "0.8.0-beta.2" || !newerVersion(r.Version, "0.8.0-beta.1") {
		t.Fatal(r)
	}
	payload, err := updateRead(ctx, releaseLocation(c, r), updateMaxEXE)
	if err != nil {
		t.Fatal(err)
	}
	if err = verifyPayload(payload, r); err != nil {
		t.Fatal(err)
	}
	if seen != 4 {
		t.Fatal(seen)
	}
	mode = "tamper"
	payload, err = updateRead(ctx, releaseLocation(c, r), updateMaxEXE)
	if err != nil || verifyPayload(payload, r) == nil {
		t.Fatal("tampered download not rejected", err)
	}
	for _, m := range []string{"evil", "404"} {
		mode = m
		if _, _, err = checkRelease(ctx, c); err == nil {
			t.Fatal("invalid transport accepted", m)
		}
	}
	mode = "valid"
	c.Key = string(bytes.Repeat([]byte("0"), 64))
	if _, _, err = checkRelease(ctx, c); err == nil {
		t.Fatal("wrong key accepted")
	}
}
