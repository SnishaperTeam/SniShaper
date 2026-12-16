//go:build windows

package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func TestReadInstalledMissingKey(t *testing.T) {
	// 开发机可能装着 SniShaper；此时兜底键有真实数据，跳过而不是误报。
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Snishaper`, registry.QUERY_VALUE|windows.KEY_WOW64_64KEY); err == nil {
		_ = k.Close()
		t.Skip("Snishaper install registry key present on this machine")
	}
	info := readInstalled(Config{AppID: "{00000000-0000-0000-0000-000000000000}"})
	if info.Version != "" || info.Dir != "" {
		t.Fatalf("unexpected installed info: %+v", info)
	}
}

func TestLoadConfigMinimal(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "updater.json")
	pub := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1}, ed25519.PublicKeySize))
	manifestURL := "https://example.com/m.json"
	doc := fmt.Sprintf(`{"app_id":"{00000000-0000-0000-0000-000000000000}","manifest_url":%q,"public_key":%q}`, manifestURL, pub)
	if err := os.WriteFile(path, []byte(doc), 0644); err != nil {
		t.Fatal(err)
	}
	c, err := loadConfig(path)
	if err != nil {
		t.Fatalf("minimal config rejected: %v", err)
	}
	if c.AppID != "{00000000-0000-0000-0000-000000000000}" {
		t.Fatalf("app_id = %q", c.AppID)
	}
	if c.ManifestURL != manifestURL || c.PublicKey != pub {
		t.Fatalf("manifest/public key not parsed: %+v", c)
	}
	if c.MaxExtractBytes <= 0 {
		t.Fatalf("max_extract_bytes default missing: %d", c.MaxExtractBytes)
	}

	if err := os.WriteFile(path, []byte(`{"max_extract_bytes":100}`), 0644); err != nil {
		t.Fatal(err)
	}
	c, err = loadConfig(path)
	if err != nil {
		t.Fatalf("default app_id must be accepted: %v", err)
	}
	if c.AppID != "{3F2E4DA1-5C8B-4ECD-BDC4-426A5965F8D4}" {
		t.Fatalf("app_id default missing: %q", c.AppID)
	}
}

func TestVerifyManifestSignature(t *testing.T) {
	seed := bytes.Repeat([]byte{7}, ed25519.SeedSize)
	key := ed25519.NewKeyFromSeed(seed)
	pub := base64.StdEncoding.EncodeToString(key.Public().(ed25519.PublicKey))
	manifest := []byte(`{"version":"1.30.1"}`)
	sig := ed25519.Sign(key, manifest)

	if err := verifyManifestSignature(pub, manifest, []byte(base64.StdEncoding.EncodeToString(sig))); err != nil {
		t.Fatalf("valid base64 signature rejected: %v", err)
	}
	if err := verifyManifestSignature(pub, manifest, sig); err != nil {
		t.Fatalf("valid raw signature rejected: %v", err)
	}
	if err := verifyManifestSignature(pub, []byte(`{"version":"1.30.2"}`), sig); err == nil {
		t.Fatal("tampered manifest must fail verification")
	}
	if err := verifyManifestSignature(pub, manifest, []byte(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0}, ed25519.SignatureSize)))); err == nil {
		t.Fatal("mismatched signature must fail verification")
	}
}

func TestLoadConfigRejectsBadPublicKey(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "updater.json")
	for _, doc := range []string{
		`{"public_key":"xx","manifest_url":"https://example.com/m.json"}`,
		fmt.Sprintf(`{"public_key":%q,"manifest_url":"http://example.com/m.json"}`,
			base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1}, ed25519.PublicKeySize))),
	} {
		if err := os.WriteFile(path, []byte(doc), 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := loadConfig(path); err == nil {
			t.Errorf("bad signing config must be rejected: %s", doc)
		}
	}
}
