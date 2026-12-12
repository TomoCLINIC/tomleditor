package schema

import (
	"slices"
	"strings"
)

// Text is a text in several languages, keyed by BCP 47 language tag
// ("ja", "en", "pt-BR", ...).
type Text map[string]string

// Get returns the text for lang. It tries lang itself ("pt-BR"), then its
// base language ("pt"), then English, then the first language in
// alphabetical order. It returns "" if t is empty.
func (t Text) Get(lang string) string {
	if len(t) == 0 {
		return ""
	}
	for _, l := range []string{lang, baseLanguage(lang), "en"} {
		if s, ok := t[l]; ok && l != "" {
			return s
		}
	}
	keys := make([]string, 0, len(t))
	for k := range t {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return t[keys[0]]
}

func baseLanguage(lang string) string {
	base, _, _ := strings.Cut(lang, "-")
	return base
}

// Lookup returns the text for lang or its base language only, without
// falling back to other languages.
func (t Text) Lookup(lang string) (string, bool) {
	for _, l := range []string{lang, baseLanguage(lang)} {
		if s, ok := t[l]; ok && l != "" {
			return s, true
		}
	}
	return "", false
}
