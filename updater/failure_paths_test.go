//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestVerifySignedManifestRequiresExplicitUnsignedOptIn(t *testing.T) {
	l := NewLogger(t.TempDir())
	defer l.Close()
	cfg := Config{ManifestURL: "https://example.com/m.json"}
	if err := verifySignedManifest(cfg, l); err == nil {
		t.Fatal("missing public_key must fail closed by default")
	}
	cfg.AllowUnsignedManifest = true
	if err := verifySignedManifest(cfg, l); err != nil {
		t.Fatalf("explicit unsigned opt-in rejected: %v", err)
	}
}

func TestLoadConfigUnsignedOptIn(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "updater.json")
	if err := os.WriteFile(path, []byte(`{"app_id":"{00000000-0000-0000-0000-000000000000}"}`), 0644); err != nil {
		t.Fatal(err)
	}
	c, err := loadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.AllowUnsignedManifest {
		t.Fatal("allow_unsigned_manifest must default to false")
	}
	if err := os.WriteFile(path, []byte(`{"allow_unsigned_manifest":true}`), 0644); err != nil {
		t.Fatal(err)
	}
	c, err = loadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if !c.AllowUnsignedManifest {
		t.Fatal("allow_unsigned_manifest=true not parsed")
	}
}

func TestProcessTargetAllowedRequiresFullPath(t *testing.T) {
	names := []string{"snishaper.exe"}
	if processTargetAllowed("snishaper.exe", "", names, "") {
		t.Fatal("empty image path must never authorize termination")
	}
	if processTargetAllowed("snishaper.exe", `C:\Program Files\Snishaper\snishaper.exe`, names, "") {
		t.Fatal("empty install dir must never authorize termination")
	}
	if !processTargetAllowed("snishaper.exe", `C:\Program Files\Snishaper\snishaper.exe`, names, `C:\Program Files\Snishaper`) {
		t.Fatal("owned process inside install dir should be a target")
	}
	if processTargetAllowed("snishaper.exe", `C:\Other\snishaper.exe`, names, `C:\Program Files\Snishaper`) {
		t.Fatal("same-named process outside install dir must not be a target")
	}
	if processTargetAllowed("unrelated.exe", `C:\Program Files\Snishaper\unrelated.exe`, names, `C:\Program Files\Snishaper`) {
		t.Fatal("unlisted process name must not be a target")
	}
}

func TestCleanupStaleWorkDirsIsBounded(t *testing.T) {
	base := t.TempDir()
	l := NewLogger(t.TempDir())
	defer l.Close()
	old := filepath.Join(base, "updater-work-old")
	fresh := filepath.Join(base, "updater-work-fresh")
	current := filepath.Join(base, "updater-work-current")
	unrelated := filepath.Join(base, "my-notes")
	for _, p := range []string{old, fresh, current, unrelated} {
		if err := os.MkdirAll(p, 0755); err != nil {
			t.Fatal(err)
		}
	}
	past := time.Now().Add(-8 * 24 * time.Hour)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	cleanupStaleWorkDirs(base, current, l)
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("stale updater work directory should be removed")
	}
	for _, p := range []string{fresh, current, unrelated} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("%s must be preserved: %v", p, err)
		}
	}
}

func TestRetryCleanupHelpers(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "payload.txt")
	if err := os.WriteFile(p, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := removeFileWithRetry(p); err != nil {
		t.Fatal(err)
	}
	if err := removeFileWithRetry(p); err != nil {
		t.Fatalf("missing resume file must not be an error: %v", err)
	}
	if err := removeAllWithRetry(dir); err != nil {
		t.Fatal(err)
	}
}

func TestPostInstallExitCode(t *testing.T) {
	err := fmt.Errorf("%w: relaunch failed", errPostInstall)
	if got := exitCode(err); got != 18 {
		t.Fatalf("post-install exit code = %d, want 18", got)
	}
	if !strings.Contains(err.Error(), "relaunch failed") {
		t.Fatalf("error lost actionable detail: %v", err)
	}
}
