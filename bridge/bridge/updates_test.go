package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func signedFixture(t *testing.T) (updateConfig, releaseInfo, []byte, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	b := append([]byte("MZ"), make([]byte, 2048)...)
	r := releaseInfo{"0.6.1-beta.1", "beta", "NOVA-Bridge-test.exe", fmt.Sprintf("%x", sha256.Sum256(b)), int64(len(b)), "Test notes", updateFirmware}
	c := updateConfig{Feed: filepath.Join(t.TempDir(), "beta.json"), Key: hex.EncodeToString(pub), Channel: "beta"}
	return c, r, b, priv
}
func signFixture(t *testing.T, r releaseInfo, key ed25519.PrivateKey) []byte {
	t.Helper()
	p, e := json.Marshal(r)
	if e != nil {
		t.Fatal(e)
	}
	b, e := json.Marshal(releaseEnvelope{base64.StdEncoding.EncodeToString(p), hex.EncodeToString(ed25519.Sign(key, p))})
	if e != nil {
		t.Fatal(e)
	}
	return b
}
func TestUpdateVersionOrdering(t *testing.T) {
	for _, x := range []struct {
		a, b string
		want bool
	}{{"0.6.1", "0.6.0", true}, {"0.6.1-beta.1", "0.6.0", true}, {"0.6.1", "0.6.1-beta.9", true}, {"0.6.1-beta.1", "0.6.1", false}, {"0.10.0", "0.9.9", true}, {"0.6.0", "0.6.0", false}, {"0.6.01", "0.6.0", false}, {"0.6.1-rc.1", "0.6.0", false}} {
		if newerVersion(x.a, x.b) != x.want {
			t.Fatal(x)
		}
	}
}
func TestUpdateSignedManifest(t *testing.T) {
	c, r, b, k := signedFixture(t)
	raw := signFixture(t, r, k)
	got, e := verifiedRelease(raw, c)
	if e != nil || got != r {
		t.Fatal(got, e)
	}
	if e = verifyPayload(b, got); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(c.Feed, raw, 0600); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(releaseLocation(c, r), b, 0600); e != nil {
		t.Fatal(e)
	}
	rr, _, e := checkRelease(context.Background(), c)
	if e != nil || rr != r {
		t.Fatal(e)
	}
	data, e := updateRead(context.Background(), releaseLocation(c, r), updateMaxEXE)
	if e != nil || !bytes.Equal(data, b) {
		t.Fatal(e)
	}
}
func TestUpdateWrongKeyAndTamper(t *testing.T) {
	c, r, _, k := signedFixture(t)
	raw := signFixture(t, r, k)
	var env releaseEnvelope
	_ = json.Unmarshal(raw, &env)
	p, _ := base64.StdEncoding.DecodeString(env.Payload)
	p[0] ^= 1
	env.Payload = base64.StdEncoding.EncodeToString(p)
	bad, _ := json.Marshal(env)
	if _, e := verifiedRelease(bad, c); e == nil {
		t.Fatal("tamper accepted")
	}
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	c.Key = hex.EncodeToString(pub)
	if _, e := verifiedRelease(raw, c); e == nil {
		t.Fatal("wrong key accepted")
	}
}
func TestUpdateInvalidMetadata(t *testing.T) {
	c, r, _, k := signedFixture(t)
	for _, mut := range []func(*releaseInfo){func(x *releaseInfo) { x.File = "../other.exe" }, func(x *releaseInfo) { x.File = "https://evil.example/x.exe" }, func(x *releaseInfo) { x.Size = updateMaxEXE + 1 }, func(x *releaseInfo) { x.Channel = "stable" }, func(x *releaseInfo) { x.Version = "0.6.1" }, func(x *releaseInfo) { x.Firmware = "0.7.0" }, func(x *releaseInfo) { x.SHA256 = "123" }} {
		x := r
		mut(&x)
		if _, e := verifiedRelease(signFixture(t, x, k), c); e == nil {
			t.Fatal("accepted", x)
		}
	}
}
func TestUpdatePayloadIntegrity(t *testing.T) {
	_, r, b, _ := signedFixture(t)
	b[4] ^= 1
	if verifyPayload(b, r) == nil {
		t.Fatal("modified exe accepted")
	}
	if verifyPayload(b[:100], r) == nil {
		t.Fatal("truncated exe accepted")
	}
	b[0] = 'X'
	r.SHA256 = fmt.Sprintf("%x", sha256.Sum256(b))
	if verifyPayload(b, r) == nil {
		t.Fatal("non exe accepted")
	}
}
func TestUpdateTransportValidation(t *testing.T) {
	c, r, _, _ := signedFixture(t)
	for _, s := range []string{"http://example.org/stable.json", "https://user@example.org/stable.json", "https://example.org/stable.json#x", "relative.json"} {
		c.Feed = s
		if validateUpdateConfig(c) == nil {
			t.Fatal(s)
		}
	}
	c.Feed = "https://updates.example.org/releases/beta.json"
	if e := validateUpdateConfig(c); e != nil {
		t.Fatal(e)
	}
	if got := releaseLocation(c, r); got != "https://updates.example.org/releases/NOVA-Bridge-test.exe" {
		t.Fatal(got)
	}
	if _, e := readBounded(bytes.NewReader([]byte("abcd")), 3); e == nil {
		t.Fatal("oversize accepted")
	}
}
func TestUpdateJSONReplace(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	for _, v := range []string{"first", "second"} {
		if e := writeUpdateJSON(p, v); e != nil {
			t.Fatal(e)
		}
		b, e := os.ReadFile(p)
		if e != nil || string(b) != `"`+v+`"` {
			t.Fatal(string(b), e)
		}
	}
}
