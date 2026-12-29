package i18n

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"testing"
)

func TestEmbeddedLocalesMatchFrontend(t *testing.T) {
	for _, lang := range []string{"zh", "en", "ru"} {
		got, err := LocaleJSON(lang)
		if err != nil {
			t.Fatalf("LocaleJSON(%q): %v", lang, err)
		}
		want, err := os.ReadFile(filepath.Join("..", "..", "..", "frontend", "src", "i18n", "locales", lang+".json"))
		if err != nil {
			t.Fatalf("read frontend %s: %v", lang, err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("locale %s differs from frontend/src/i18n/locales/%s.json", lang, lang)
		}
	}
}

func TestLocaleKeyTreesMatch(t *testing.T) {
	var zh map[string]any
	if err := json.Unmarshal(mustLocale(t, "zh"), &zh); err != nil {
		t.Fatal(err)
	}
	for _, lang := range []string{"en", "ru"} {
		var other map[string]any
		if err := json.Unmarshal(mustLocale(t, lang), &other); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(flatten(zh), flatten(other)) {
			t.Errorf("locale %s key tree differs from zh", lang)
		}
	}
}

func TestTResolvesKeysParamsAndMissing(t *testing.T) {
	cat := Load("zh")
	if got := cat.T("dashboard.title"); got != "主页" {
		t.Errorf("dashboard.title = %q", got)
	}
	if got := cat.T("subscriptions.node_count", map[string]any{"count": 3}); got != "3 个节点" {
		t.Errorf("subscriptions.node_count = %q", got)
	}
	if got := cat.T("does.not.exist"); got != "does.not.exist" {
		t.Errorf("missing key = %q", got)
	}
	if got := Load("en").T("dashboard.title"); got != "Home" {
		t.Errorf("en dashboard.title = %q", got)
	}
	if got := Load("ru").T("dashboard.title"); got == "dashboard.title" || got == "主页" {
		t.Errorf("ru dashboard.title = %q", got)
	}
	if got := Load("xx").Lang(); got != "zh" {
		t.Errorf("unknown language = %q", got)
	}
}

func flatten(m map[string]any) map[string]string {
	out := map[string]string{}
	var walk func(map[string]any, string)
	walk = func(cur map[string]any, prefix string) {
		for k, v := range cur {
			key := k
			if prefix != "" {
				key = prefix + "." + k
			}
			if sub, ok := v.(map[string]any); ok {
				walk(sub, key)
			} else {
				out[key] = "present"
			}
		}
	}
	walk(m, "")
	return out
}

// TestAllTSXKeysResolve proves the embedded catalogs cover every literal
// t('...') / t("...") key across all frontend pages and components.
func TestAllTSXKeysResolve(t *testing.T) {
	patterns := []string{
		filepath.Join("..", "..", "..", "frontend", "src", "pages", "*.tsx"),
		filepath.Join("..", "..", "..", "frontend", "src", "components", "*.tsx"),
		filepath.Join("..", "..", "..", "frontend", "src", "App.tsx"),
	}
	var files []string
	for _, pattern := range patterns {
		matched, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, matched...)
	}
	re := regexp.MustCompile(`\bt\(\s*['"]([a-zA-Z0-9_.]+)['"]`)
	cats := []*Catalog{Load("zh"), Load("en"), Load("ru")}
	count := 0
	for _, f := range files {
		if filepath.Ext(f) != ".tsx" || filepath.Base(f) == "Dashboard.test.tsx" {
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range re.FindAllStringSubmatch(string(data), -1) {
			key := m[1]
			count++
			for _, cat := range cats {
				if got := cat.T(key); got == key {
					t.Errorf("%s: missing key %q in %s", filepath.Base(f), key, cat.Lang())
				}
			}
		}
	}
	if count == 0 {
		t.Fatal("no TSX keys found")
	}
	t.Logf("verified %d TSX key references across 3 locales", count)
}

var placeholderRe = regexp.MustCompile(`\{([A-Za-z0-9_]+)\}`)

func placeholders(s string) map[string]bool {
	out := map[string]bool{}
	for _, m := range placeholderRe.FindAllStringSubmatch(s, -1) {
		out[m[1]] = true
	}
	return out
}

func TestLocalePlaceholdersMatchAcrossLanguages(t *testing.T) {
	load := func(lang string) map[string]any {
		var tree map[string]any
		if err := json.Unmarshal(mustLocale(t, lang), &tree); err != nil {
			t.Fatal(err)
		}
		return tree
	}
	zhTree := load("zh")
	others := map[string]map[string]any{"en": load("en"), "ru": load("ru")}
	var walk func(lang string, tree map[string]any, m map[string]any, prefix string)
	walk = func(lang string, tree map[string]any, m map[string]any, prefix string) {
		for k, v := range m {
			key := k
			if prefix != "" {
				key = prefix + "." + k
			}
			switch val := v.(type) {
			case map[string]any:
				sub, ok := tree[k].(map[string]any)
				if !ok {
					t.Errorf("%s: missing subtree %s", lang, key)
					continue
				}
				walk(lang, sub, val, key)
			case string:
				want, ok := tree[k].(string)
				if !ok {
					t.Errorf("%s: missing key %s", lang, key)
					continue
				}
				if !reflect.DeepEqual(placeholders(val), placeholders(want)) {
					t.Errorf("%s: placeholder mismatch at %s: %q vs %q", lang, key, want, val)
				}
			}
		}
	}
	for lang, tree := range others {
		walk(lang, tree, zhTree, "")
	}
}

func TestTuiMessagesCompleteAndPlain(t *testing.T) {
	for key, zh := range messages["zh"] {
		for _, lang := range []string{"en", "ru"} {
			val, ok := messages[lang][key]
			if !ok || val == "" {
				t.Errorf("messages[%s] missing %q", lang, key)
				continue
			}
			if !reflect.DeepEqual(placeholders(zh), placeholders(val)) {
				t.Errorf("messages[%s][%s] placeholder mismatch", lang, key)
			}
		}
		for _, lang := range []string{"zh", "en", "ru"} {
			if val := messages[lang][key]; CleanDisplay(val) != val {
				t.Errorf("messages[%s][%s] contains decorative symbol: %q", lang, key, val)
			}
		}
	}
}

func TestCleanDisplayStripsDecorativeSymbols(t *testing.T) {
	in := "a → b ↓ c ↑ d · e • f © g … h ❤️"
	got := CleanDisplay(in)
	for _, r := range got {
		if isDecorative(r) {
			t.Fatalf("CleanDisplay left decorative rune %q in %q", r, got)
		}
	}
	if got != "a  b  c  d  e  f  g  h " {
		t.Fatalf("CleanDisplay = %q", got)
	}
}

func mustLocale(t *testing.T, lang string) []byte {
	t.Helper()
	b, err := LocaleJSON(lang)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
