package pages

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"snishaper/internal/cliapp/i18n"
)

var (
	keyCallRe   = regexp.MustCompile(`(?:\.T|label)\(\s*(?:"([a-z0-9_.]+)"|(?:h|host|t|c)\s*,\s*"([a-z0-9_.]+)")`)
	symRe       = regexp.MustCompile(`[\x{00A9}\x{00B7}\x{2022}\x{2026}\x{2190}-\x{21FF}\x{2500}-\x{25FF}\x{2600}-\x{27BF}\x{1F000}-\x{1FAFF}]`)
	hardColorRe = regexp.MustCompile(`\[(white|aqua|yellow|gray|green|red|black|blue|cyan|magenta)(?::[^\]]*)?\]|\[#[0-9a-fA-F]{3,6}`)
)

// TestKeysMatchFrontendLocales ensures every i18n key referenced by a TUI
// page exists in all three embedded locale files, matching the WebView.
func TestKeysMatchFrontendLocales(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	cats := map[string]*i18n.Catalog{"zh": i18n.Load("zh"), "en": i18n.Load("en"), "ru": i18n.Load("ru")}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range keyCallRe.FindAllStringSubmatch(string(data), -1) {
			key := m[1]
			if key == "" {
				key = m[2]
			}
			if key == "" {
				continue
			}
			for lang, cat := range cats {
				if got := cat.T(key); got == key {
					t.Errorf("%s: missing %s key %q", f, lang, key)
				}
			}
		}
	}
}

// TestPageStringsHaveNoSymbols enforces the plain-text TUI requirement.
func TestPageStringsHaveNoSymbols(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(data), "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "//") {
				continue
			}
			if symRe.MatchString(line) {
				t.Errorf("%s: decorative symbol in %q", f, line)
			}
			if hardColorRe.MatchString(line) {
				t.Errorf("%s: hardcoded colour tag breaks light mode in %q", f, line)
			}
		}
	}
}
