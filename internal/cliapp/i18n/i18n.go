package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"
)

//go:embed locales/*.json
var localeFiles embed.FS

// Language mirrors the choices in frontend/src/pages/Welcome.tsx.
type Language struct {
	ID    string
	Label string
	Sub   string
}

var Languages = []Language{
	{ID: "zh", Label: "简体中文", Sub: "Chinese"},
	{ID: "en", Label: "English", Sub: "英语"},
	{ID: "ru", Label: "Русский", Sub: "俄语"},
}

// Catalog resolves dot-separated i18n keys against the embedded locale files.
type Catalog struct {
	lang string
	tree map[string]any
}

func Load(lang string) *Catalog {
	if lang != "zh" && lang != "en" && lang != "ru" {
		lang = "zh"
	}
	data, err := localeFiles.ReadFile("locales/" + lang + ".json")
	if err != nil {
		return &Catalog{lang: "zh", tree: map[string]any{}}
	}
	var tree map[string]any
	if err := json.Unmarshal(data, &tree); err != nil {
		return &Catalog{lang: "zh", tree: map[string]any{}}
	}
	return &Catalog{lang: lang, tree: tree}
}

func (c *Catalog) Lang() string { return c.lang }

// T resolves key in the catalog and substitutes {param} placeholders.
// Missing keys return the key itself, matching the WebView I18nContext.
func (c *Catalog) T(key string, params ...map[string]any) string {
	var cur any = c.tree
	for _, part := range strings.Split(key, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return key
		}
		cur, ok = m[part]
		if !ok {
			return key
		}
	}
	s, ok := cur.(string)
	if !ok {
		return key
	}
	if len(params) > 0 && params[0] != nil {
		for k, v := range params[0] {
			s = strings.ReplaceAll(s, "{"+k+"}", fmt.Sprint(v))
		}
	}
	return CleanDisplay(s)
}

// CleanDisplay strips decorative symbols and emoji from locale copy so the
// terminal renderer stays plain-text while the embedded JSON files remain
// byte-identical to the WebView locales.
func CleanDisplay(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if isDecorative(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func isDecorative(r rune) bool {
	switch r {
	case '\u00a9', '\u00b7', '\u2022', '\u2026', '\u200d', '\u20e3':
		return true
	}
	return (r >= 0x2190 && r <= 0x21FF) ||
		(r >= 0x2500 && r <= 0x25FF) ||
		(r >= 0x2600 && r <= 0x27BF) ||
		(r >= 0x1F000 && r <= 0x1FAFF) ||
		(r >= 0xFE00 && r <= 0xFE0F)
}

// LocaleJSON returns the embedded copy of a locale file for parity checks.
func LocaleJSON(lang string) ([]byte, error) {
	return localeFiles.ReadFile("locales/" + lang + ".json")
}
