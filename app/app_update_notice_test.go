package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDetectVersionChange(t *testing.T) {
	dir := t.TempDir()
	settings := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(settings, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(dir, lastVersionMarker)

	// Fresh install: no marker yet -> nothing to prompt, marker gets written.
	a := &App{settingsPath: settings}
	a.detectVersionChange()
	if got := a.GetPostUpdateVersion(); got != "" {
		t.Errorf("fresh install: prompt = %q, want empty", got)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("marker not written: %v", err)
	}

	// Relaunch on the same version -> still nothing.
	a.detectVersionChange()
	if got := a.GetPostUpdateVersion(); got != "" {
		t.Errorf("same version: prompt = %q, want empty", got)
	}

	// Relaunch after an update (marker holds a different version) -> the
	// previous version is reported and the marker is rewritten.
	if err := os.WriteFile(marker, []byte("0.0.1-test"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.detectVersionChange()
	if got := a.GetPostUpdateVersion(); got != "0.0.1-test" {
		t.Errorf("after update: prompt = %q, want 0.0.1-test", got)
	}
	raw, err := os.ReadFile(marker)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(raw)); got != VersionString() {
		t.Errorf("marker = %q, want current version %q", got, VersionString())
	}
}
