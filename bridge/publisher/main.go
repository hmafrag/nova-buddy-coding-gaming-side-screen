// Offline publisher utility. Keep the generated private key outside the web root.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

func fail(e any) { fmt.Fprintln(os.Stderr, e); os.Exit(1) }
func writeNew(p string, b []byte) {
	f, e := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		fail(e)
	}
	if _, e = f.Write(b); e != nil {
		f.Close()
		fail(e)
	}
	if e = f.Close(); e != nil {
		fail(e)
	}
}
func readKey(path string) (ed25519.PrivateKey, error) {
	b, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	k, e := hex.DecodeString(strings.TrimSpace(string(b)))
	if e != nil || len(k) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("invalid private key")
	}
	derived := ed25519.NewKeyFromSeed(k[:ed25519.SeedSize])
	if !derived.Equal(ed25519.PrivateKey(k)) {
		return nil, fmt.Errorf("inconsistent private key")
	}
	return derived, nil
}
func verifyRelease(pubPath, manifestPath, exePath string) error {
	pubRaw, e := os.ReadFile(pubPath)
	if e != nil {
		return e
	}
	pub, e := hex.DecodeString(strings.TrimSpace(string(pubRaw)))
	if e != nil || len(pub) != ed25519.PublicKeySize {
		return fmt.Errorf("invalid public key")
	}
	raw, e := os.ReadFile(manifestPath)
	if e != nil {
		return e
	}
	if len(raw) > 128*1024 {
		return fmt.Errorf("oversized manifest")
	}
	var env struct {
		Payload   string `json:"payload"`
		Signature string `json:"signature"`
	}
	if e = json.Unmarshal(raw, &env); e != nil {
		return e
	}
	payload, e := base64.StdEncoding.DecodeString(env.Payload)
	if e != nil {
		return e
	}
	sig, e := hex.DecodeString(env.Signature)
	if e != nil || !ed25519.Verify(pub, payload, sig) {
		return fmt.Errorf("invalid release signature")
	}
	var r struct {
		Version  string `json:"version"`
		Channel  string `json:"channel"`
		File     string `json:"file"`
		SHA256   string `json:"sha256"`
		Size     int64  `json:"size"`
		Firmware string `json:"firmware"`
	}
	if e = json.Unmarshal(payload, &r); e != nil {
		return e
	}
	if !regexp.MustCompile(`^NOVA-Bridge-[A-Za-z0-9.-]{1,90}\.exe$`).MatchString(r.File) || r.File != filepath.Base(exePath) || r.Firmware != "0.6.1" || r.Size < 1024 || r.Size > 64*1024*1024 {
		return fmt.Errorf("invalid metadata")
	}
	if !regexp.MustCompile(`^(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})(?:-beta\.(0|[1-9][0-9]{0,5}))?$`).MatchString(r.Version) || !(r.Channel == "stable" && !strings.Contains(r.Version, "-beta.") || r.Channel == "beta" && strings.Contains(r.Version, "-beta.")) {
		return fmt.Errorf("invalid version/channel")
	}
	st, e := os.Stat(exePath)
	if e != nil {
		return e
	}
	if !st.Mode().IsRegular() || st.Size() != r.Size {
		return fmt.Errorf("size mismatch")
	}
	b, e := os.ReadFile(exePath)
	if e != nil {
		return e
	}
	if int64(len(b)) != r.Size || string(b[:2]) != "MZ" || fmt.Sprintf("%x", sha256.Sum256(b)) != r.SHA256 {
		return fmt.Errorf("payload mismatch")
	}
	fmt.Printf("Verified %s (%s), SHA-256 %s\n", r.Version, r.Channel, r.SHA256)
	return nil
}
func main() {
	a := os.Args
	if len(a) == 3 && a[1] == "pubkey" {
		k, e := readKey(a[2])
		if e != nil {
			fail(e)
		}
		fmt.Println(hex.EncodeToString(k.Public().(ed25519.PublicKey)))
		return
	}
	if len(a) == 5 && a[1] == "verify" {
		if e := verifyRelease(a[2], a[3], a[4]); e != nil {
			fail(e)
		}
		return
	}
	if len(a) == 3 && a[1] == "keygen" {
		pub, priv, e := ed25519.GenerateKey(rand.Reader)
		if e != nil {
			fail(e)
		}
		writeNew(a[2], []byte(hex.EncodeToString(priv)))
		fmt.Println(hex.EncodeToString(pub))
		return
	}
	if len(a) != 8 || a[1] != "sign" {
		fail("Usage: NOVA-Publisher keygen PRIVATE_KEY\nNOVA-Publisher sign PRIVATE_KEY VERSION CHANNEL EXE NOTES_TXT MANIFEST_JSON\nNOVA-Publisher pubkey PRIVATE_KEY\nNOVA-Publisher verify PUBLIC_KEY MANIFEST_JSON EXE")
	}
	v, c, p := a[3], a[4], a[5]
	if !regexp.MustCompile(`^(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})(?:-beta\.(0|[1-9][0-9]{0,5}))?$`).MatchString(v) || !(c == "stable" && !strings.Contains(v, "-beta.") || c == "beta" && strings.Contains(v, "-beta.")) {
		fail("invalid version/channel")
	}
	if !regexp.MustCompile(`^NOVA-Bridge-[A-Za-z0-9.-]{1,90}\.exe$`).MatchString(filepath.Base(p)) {
		fail("invalid executable name")
	}
	priv, e := readKey(a[2])
	if e != nil {
		fail(e)
	}
	i, e := os.Stat(p)
	if e != nil || i.Size() < 1024 || i.Size() > 64*1024*1024 {
		fail("invalid file size")
	}
	b, e := os.ReadFile(p)
	if e != nil {
		fail(e)
	}
	if string(b[:2]) != "MZ" {
		fail("not a Windows executable")
	}
	notes, e := os.ReadFile(a[6])
	if e != nil || len(notes) > 12000 {
		fail("invalid notes")
	}
	payload, e := json.Marshal(map[string]any{"version": v, "channel": c, "file": filepath.Base(p), "sha256": fmt.Sprintf("%x", sha256.Sum256(b)), "size": len(b), "notes": string(notes), "firmware": "0.6.1"})
	if e != nil {
		fail(e)
	}
	env, e := json.MarshalIndent(map[string]string{"payload": base64.StdEncoding.EncodeToString(payload), "signature": hex.EncodeToString(ed25519.Sign(priv, payload))}, "", "  ")
	if e != nil {
		fail(e)
	}
	writeNew(a[7], env)
	fmt.Println("Signed manifest:", a[7])
}
