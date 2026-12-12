package i18n

import (
	"maps"
	"reflect"
	"slices"
	"testing"

	"github.com/tomczykhubert/porch/internal/config"
)

// Every locale has every English key, and no key English lacks.
func TestLocalesAreComplete(t *testing.T) {
	want := slices.Sorted(maps.Keys(catalogs[fallback]))
	if len(want) == 0 {
		t.Fatal("the English locale is empty")
	}
	for locale, messages := range catalogs {
		if got := slices.Sorted(maps.Keys(messages)); !reflect.DeepEqual(got, want) {
			t.Errorf("%s keys differ from %s:\n got  %v\n want %v", locale, fallback, got, want)
		}
		for k, v := range messages {
			if v == "" {
				t.Errorf("%s: %s is empty", locale, k)
			}
		}
	}
}

// The locales the config accepts (its schema's enum) are exactly the locale files.
func TestConfigAcceptsExactlyTheLocaleFiles(t *testing.T) {
	enum := config.Schema()["properties"].(map[string]any)["locale"].(map[string]any)["enum"].([]any)
	var accepted []string
	for _, v := range enum {
		accepted = append(accepted, v.(string))
	}
	slices.Sort(accepted)
	if files := slices.Sorted(maps.Keys(catalogs)); !reflect.DeepEqual(accepted, files) {
		t.Errorf("config accepts %v, locale files are %v", accepted, files)
	}
}

func TestTranslateFallsBackToEnglishThenToTheKey(t *testing.T) {
	if got := T("pl", "weather.drizzle"); got != "Mżawka" {
		t.Errorf("pl: %q", got)
	}
	if got := T("de", "weather.drizzle"); got != "Drizzle" {
		t.Errorf("unknown locale should fall back to English, got %q", got)
	}
	if got := T("pl", "no.such.key"); got != "no.such.key" {
		t.Errorf("a missing key should show itself, got %q", got)
	}
}
