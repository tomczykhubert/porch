// Package i18n holds the user interface's strings, one JSON file per locale in locales/. English
// is the fallback: a key missing in another locale shows in English, and a test makes sure no
// locale misses one.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"path"
	"strings"
)

// fallback is the locale used for keys a locale lacks.
const fallback = "en"

//go:embed locales/*.json
var files embed.FS

var catalogs = mustLoad()

func mustLoad() map[string]map[string]string {
	entries, err := files.ReadDir("locales")
	if err != nil {
		panic(err)
	}
	out := map[string]map[string]string{}
	for _, e := range entries {
		data, err := files.ReadFile("locales/" + e.Name())
		if err != nil {
			panic(err)
		}
		var messages map[string]string
		if err := json.Unmarshal(data, &messages); err != nil {
			panic(fmt.Sprintf("i18n: %s: %v", e.Name(), err))
		}
		out[strings.TrimSuffix(e.Name(), path.Ext(e.Name()))] = messages
	}
	return out
}

// T returns the string for key in locale, else in English, else the key itself (so a missing
// string shows up on the page instead of vanishing).
func T(locale, key string) string {
	if s, ok := catalogs[locale][key]; ok {
		return s
	}
	if s, ok := catalogs[fallback][key]; ok {
		return s
	}
	return key
}
