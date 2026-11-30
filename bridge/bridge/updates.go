package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const updateVersion = "0.9.0-beta.3"
const updateFirmware = "0.6.1"
const updateMaxEXE = 64 * 1024 * 1024
const updateMaxManifest = 128 * 1024

type updateConfig struct {
	Feed      string `json:"feed"`
	Key       string `json:"public_key"`
	Channel   string `json:"channel"`
	Automatic bool   `json:"automatic"`
}
type releaseInfo struct {
	Version  string `json:"version"`
	Channel  string `json:"channel"`
	File     string `json:"file"`
	SHA256   string `json:"sha256"`
	Size     int64  `json:"size"`
	Notes    string `json:"notes"`
	Firmware string `json:"firmware"`
}
type releaseEnvelope struct {
	Payload   string `json:"payload"`
	Signature string `json:"signature"`
}

var versionPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})(?:-beta\.(0|[1-9][0-9]{0,5}))?$`)
var releaseFilePattern = regexp.MustCompile(`^NOVA-Bridge-[A-Za-z0-9.-]{1,90}\.exe$`)
var hashPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

func versionParts(s string) ([4]int, error) {
	var a [4]int
	m := versionPattern.FindStringSubmatch(s)
	if m == nil {
		return a, fmt.Errorf("invalid version %q", s)
	}
	for i := 0; i < 3; i++ {
		a[i], _ = strconv.Atoi(m[i+1])
	}
	a[3] = 1000000
	if m[4] != "" {
		a[3], _ = strconv.Atoi(m[4])
	}
	return a, nil
}
func newerVersion(a, b string) bool {
	x, e := versionParts(a)
	y, f := versionParts(b)
	if e != nil || f != nil {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}
func updateURL(s string) (*url.URL, error) {
	u, e := url.Parse(s)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return nil, fmt.Errorf("feed must be HTTPS or an absolute local manifest path")
	}
	return u, nil
}

// Automatic network checks are restricted to explicitly configured GitHub repositories.
// Local fixtures and custom HTTPS manifests remain available for manual checks.
func automaticUpdateAllowed(c updateConfig) bool {
	return c.Automatic && githubRepository(c.Feed) != "" && validateUpdateConfig(c) == nil
}
func validateUpdateConfig(c updateConfig) error {
	if c.Channel != "stable" && c.Channel != "beta" {
		return fmt.Errorf("select Stable or Beta")
	}
	k, e := hex.DecodeString(c.Key)
	if e != nil || len(k) != ed25519.PublicKeySize {
		return fmt.Errorf("public key must be 64 hexadecimal characters")
	}
	if filepath.IsAbs(c.Feed) && !strings.HasPrefix(c.Feed, `\\`) {
		return nil
	}
	_, e = updateURL(c.Feed)
	return e
}
func verifiedRelease(raw []byte, c updateConfig) (releaseInfo, error) {
	var r releaseInfo
	if e := validateUpdateConfig(c); e != nil {
		return r, e
	}
	if len(raw) > updateMaxManifest {
		return r, fmt.Errorf("manifest too large")
	}
	var env releaseEnvelope
	if e := json.Unmarshal(raw, &env); e != nil {
		return r, e
	}
	p, e := base64.StdEncoding.DecodeString(env.Payload)
	if e != nil {
		return r, e
	}
	s, e := hex.DecodeString(env.Signature)
	k, _ := hex.DecodeString(c.Key)
	if e != nil || !ed25519.Verify(k, p, s) {
		return r, fmt.Errorf("release signature is invalid")
	}
	if e = json.Unmarshal(p, &r); e != nil {
		return r, e
	}
	if _, e = versionParts(r.Version); e != nil {
		return r, e
	}
	if r.Channel != c.Channel || (r.Channel == "stable" && strings.Contains(r.Version, "-beta.")) || (r.Channel == "beta" && !strings.Contains(r.Version, "-beta.")) {
		return r, fmt.Errorf("release channel mismatch")
	}
	if !releaseFilePattern.MatchString(r.File) || !hashPattern.MatchString(r.SHA256) || r.Size < 1024 || r.Size > updateMaxEXE || len(r.Notes) > 12000 || r.Firmware != updateFirmware {
		return r, fmt.Errorf("unsupported release metadata or firmware requirement")
	}
	return r, nil
}

// Public GitHub repository URLs are expanded into dedicated channel release tags.
var githubRepoPath = regexp.MustCompile(`^/[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9_.-]+/?$`)
var githubAssetPath = regexp.MustCompile(`^(/[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9_.-]+)/releases/download/nova-(stable|beta)/[A-Za-z0-9.-]+$`)

func githubRepository(s string) string {
	u, e := updateURL(s)
	if e != nil || u.Host != "github.com" || u.RawQuery != "" || u.RawPath != "" || !githubRepoPath.MatchString(u.Path) {
		return ""
	}
	path := strings.TrimSuffix(u.Path, "/")
	name := filepath.Base(path)
	if name == "." || name == ".." || strings.HasSuffix(name, ".git") {
		return ""
	}
	return "https://github.com" + path
}
func manifestLocation(c updateConfig) string {
	if repo := githubRepository(c.Feed); repo != "" {
		return repo + "/releases/download/nova-" + c.Channel + "/manifest.json"
	}
	return c.Feed
}
func updateRedirect(req *http.Request, via []*http.Request) error {
	if len(via) == 0 || len(via) > 4 {
		return fmt.Errorf("invalid update redirect chain")
	}
	first := via[0].URL
	if first.Scheme != "https" || first.Host != "github.com" || first.RawPath != "" || !githubAssetPath.MatchString(first.Path) {
		return fmt.Errorf("update redirects are not permitted")
	}
	target := req.URL
	if target.Scheme != "https" || target.User != nil || target.Fragment != "" {
		return fmt.Errorf("unsafe GitHub redirect")
	}
	switch target.Host {
	case "release-assets.githubusercontent.com", "objects.githubusercontent.com":
		// CDN URLs contain expiring signed query parameters. Content is verified separately.
		return nil
	default:
		return fmt.Errorf("untrusted GitHub redirect destination")
	}
}
func updateClient() *http.Client {
	return &http.Client{Timeout: 45 * time.Second, CheckRedirect: updateRedirect}
}
func readBounded(r io.Reader, max int64) ([]byte, error) {
	b, e := io.ReadAll(io.LimitReader(r, max+1))
	if e == nil && int64(len(b)) > max {
		e = fmt.Errorf("update exceeds size limit")
	}
	return b, e
}
func updateRead(ctx context.Context, location string, max int64) ([]byte, error) {
	if filepath.IsAbs(location) && !strings.HasPrefix(location, `\\`) {
		f, e := os.Open(location)
		if e != nil {
			return nil, e
		}
		defer f.Close()
		i, e := f.Stat()
		if e != nil || !i.Mode().IsRegular() {
			return nil, fmt.Errorf("not a regular update file")
		}
		return readBounded(f, max)
	}
	if _, e := updateURL(location); e != nil {
		return nil, e
	}
	req, e := http.NewRequestWithContext(ctx, "GET", location, nil)
	if e != nil {
		return nil, e
	}
	resp, e := updateClient().Do(req)
	if e != nil {
		return nil, e
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("update server HTTP %d", resp.StatusCode)
	}
	return readBounded(resp.Body, max)
}
func releaseLocation(c updateConfig, r releaseInfo) string {
	if filepath.IsAbs(c.Feed) {
		return filepath.Join(filepath.Dir(c.Feed), r.File)
	}
	u, _ := url.Parse(manifestLocation(c))
	return u.ResolveReference(&url.URL{Path: r.File}).String()
}
func checkRelease(ctx context.Context, c updateConfig) (releaseInfo, []byte, error) {
	if e := validateUpdateConfig(c); e != nil {
		return releaseInfo{}, nil, e
	}
	b, e := updateRead(ctx, manifestLocation(c), updateMaxManifest)
	if e != nil {
		return releaseInfo{}, nil, e
	}
	r, e := verifiedRelease(b, c)
	return r, b, e
}
func verifyPayload(b []byte, r releaseInfo) error {
	if int64(len(b)) != r.Size || fmt.Sprintf("%x", sha256.Sum256(b)) != r.SHA256 {
		return fmt.Errorf("update file size or SHA-256 mismatch")
	}
	if !bytes.HasPrefix(b, []byte("MZ")) {
		return fmt.Errorf("not a Windows executable")
	}
	return nil
}
func fileSHA(p string) (string, error) {
	f, e := os.Open(p)
	if e != nil {
		return "", e
	}
	defer f.Close()
	i, e := f.Stat()
	if e != nil || !i.Mode().IsRegular() || i.Size() > updateMaxEXE {
		return "", fmt.Errorf("invalid executable")
	}
	h := sha256.New()
	if _, e = io.Copy(h, io.LimitReader(f, updateMaxEXE+1)); e != nil {
		return "", e
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func writeUpdateJSON(path string, v any) error {
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".update-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}
