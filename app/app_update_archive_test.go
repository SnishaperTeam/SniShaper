package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindStageRoot(t *testing.T) {
	dir := t.TempDir()
	empty := filepath.Join(dir, "empty")
	if err := os.MkdirAll(empty, 0755); err != nil {
		t.Fatal(err)
	}
	if got := findStageRoot(empty); got != "" {
		t.Errorf("empty stage = %q, want empty", got)
	}

	flat := filepath.Join(dir, "flat")
	if err := os.MkdirAll(flat, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(flat, "snishaper.exe"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if got := findStageRoot(flat); got != flat {
		t.Errorf("flat stage = %q, want %q", got, flat)
	}

	nested := filepath.Join(dir, "nested")
	inner := filepath.Join(nested, "SniShaper")
	if err := os.MkdirAll(inner, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inner, "snishaper.exe"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if got := findStageRoot(nested); got != inner {
		t.Errorf("single-dir stage = %q, want %q", got, inner)
	}
}
