//go:build linux

package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLinuxUpdateStageKeepsDownloadedArchive(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)

	downloadDir := filepath.Join(tmp, "snishaper-update")
	if err := os.MkdirAll(downloadDir, 0755); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(downloadDir, "bundle.tar.gz")
	if err := os.WriteFile(archive, []byte("bundle"), 0600); err != nil {
		t.Fatal(err)
	}

	base, _, err := prepareLinuxUpdateStage()
	if err != nil {
		t.Fatalf("prepareLinuxUpdateStage: %v", err)
	}
	if base == downloadDir {
		t.Fatal("applier staging dir must differ from the download dir")
	}
	if _, err := os.Stat(archive); err != nil {
		t.Fatalf("staging removed the downloaded archive before extraction: %v", err)
	}
}

func TestShQuote(t *testing.T) {
	if got := shQuote(`/opt/SniShaper's dir`); got != `'/opt/SniShaper'\''s dir'` {
		t.Fatalf("unexpected escaping: %s", got)
	}
	if got := shQuote("/opt/plain"); got != "'/opt/plain'" {
		t.Fatalf("plain path should stay quoted, got: %s", got)
	}
}

func TestBuildUpdateApplyScriptQuotesPaths(t *testing.T) {
	script := buildUpdateApplyScript(4242, "/tmp/s'stage", "/opt/a'pp", "/opt/a'pp/snishaper", "/tmp/s'base")
	// 未转义的单引号会截断 sh 字符串，必须转义
	if strings.Contains(script, "s'stage") || strings.Contains(script, "a'pp") || strings.Contains(script, "s'base") {
		t.Fatal("unescaped single quote in apply script")
	}
	if !strings.Contains(script, "4242") {
		t.Fatal("pid missing from apply script")
	}
	for _, want := range []string{"kill -0 4242", "tar -cf", "tar -xf", "--startup", "rm -rf"} {
		if !strings.Contains(script, want) {
			t.Fatalf("apply script missing %q", want)
		}
	}
}
