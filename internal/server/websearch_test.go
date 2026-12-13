package server

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/tomczykhubert/porch/internal/api"
	"github.com/tomczykhubert/porch/internal/config"
)

// Every engine the config accepts (its schema's enum) gives a search address and a name.
func TestEveryAcceptedEngineHasAnAddress(t *testing.T) {
	search := config.Schema()["properties"].(map[string]any)["search"].(map[string]any)
	enum := search["properties"].(map[string]any)["engine"].(map[string]any)["enum"].([]any)
	for _, e := range enum {
		s := config.Search{Engine: e.(string), URL: "https://search.example.com/?q={query}"}
		if engine := engineOf(s); !strings.Contains(engine.url, "{query}") || engine.name == "" {
			t.Errorf("engine %s: %+v, want an address with {query} and a name", e, engine)
		}
	}
}

func TestWebSearchURLFollowsTheEngine(t *testing.T) {
	cases := []struct {
		search string // the config's search section
		want   string
	}{
		{"", "https://duckduckgo.com/?q={query}"}, // the default engine
		{"{ engine: google }", "https://www.google.com/search?q={query}"},
		{"{ engine: duckduckgo }", "https://duckduckgo.com/?q={query}"},
		{"{ engine: bing }", "https://www.bing.com/search?q={query}"},
		{"{ engine: brave }", "https://search.brave.com/search?q={query}"},
		{"{ engine: startpage }", "https://www.startpage.com/sp/search?query={query}"},
		{"{ engine: kagi }", "https://kagi.com/search?q={query}"},
		{"{ engine: ecosia }", "https://www.ecosia.org/search?q={query}"},
		{`{ engine: searxng, url: "https://searx.example.com" }`, "https://searx.example.com/search?q={query}"},
		{`{ engine: searxng, url: "https://example.com/searx/" }`, "https://example.com/searx/search?q={query}"},
		{`{ engine: custom, url: "https://find.example.com/?s={query}&lang=en" }`, "https://find.example.com/?s={query}&lang=en"},
	}
	for _, c := range cases {
		if got := webSearchOf(t, c.search, "en").URL; got != c.want {
			t.Errorf("search %s: URL %q, want %q", c.search, got, c.want)
		}
	}
}

func TestWebSearchRowIsNamedAfterTheEngine(t *testing.T) {
	cases := []struct {
		search, locale, label, initial string
	}{
		{"", "en", "Search with DuckDuckGo", "D"},
		{"{ engine: startpage }", "pl", "Szukaj w Startpage", "S"},
		{`{ engine: searxng, url: "https://searx.example.com" }`, "en", "Search with SearXNG", "S"},
		{`{ engine: google, name: Web }`, "en", "Search with Web", "W"},
		// A custom engine without a name is named after its host.
		{`{ engine: custom, url: "https://find.example.com/?s={query}" }`, "en", "Search with find.example.com", "F"},
	}
	for _, c := range cases {
		w := webSearchOf(t, c.search, c.locale)
		if w.Label != c.label || w.Initial != c.initial || w.Color == "" || w.IconURL != "" {
			t.Errorf("search %s in %s: %+v, want label %q and initial %q on a colour", c.search, c.locale, w, c.label, c.initial)
		}
	}
}

func TestWebSearchRowShowsTheConfiguredIcon(t *testing.T) {
	w := webSearchOf(t, "{ engine: kagi, icon: kagi.svg }", "en")
	if !strings.HasPrefix(w.IconURL, "/icons/kagi.svg") || w.IconDarkURL != "" {
		t.Errorf("IconURL = %q, IconDarkURL = %q, want the icon file's address alone", w.IconURL, w.IconDarkURL)
	}
	if b, _ := json.Marshal(w); strings.Contains(string(b), "iconDarkUrl") {
		t.Errorf("a plain icon sends iconDarkUrl: %s", b)
	}
}

func TestWebSearchRowShowsAFilePerTheme(t *testing.T) {
	w := webSearchOf(t, "{ engine: kagi, icon: { light: kagi-black.svg, dark: kagi-white.svg } }", "en")
	if w.IconURL != "/icons/kagi-black.svg?v=1" || w.IconDarkURL != "/icons/kagi-white.svg?v=1" {
		t.Errorf("IconURL = %q, IconDarkURL = %q, want the light and the dark file", w.IconURL, w.IconDarkURL)
	}
}

// webSearchOf builds the page for a config with the given search section and locale and returns
// the web search it gives the client. Every icon file exists.
func webSearchOf(t *testing.T, search, locale string) api.WebSearch {
	t.Helper()
	src := "version: 1\nlocale: " + locale + "\n"
	if search != "" {
		src += "search: " + search + "\n"
	}
	icon := func(name string) string { return "/icons/" + name + "?v=1" }
	return newPageView(mustConfig(t, src), "v1", icon, nil, nil).Boot.WebSearch
}
