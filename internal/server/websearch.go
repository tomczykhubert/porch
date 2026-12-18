package server

import (
	"cmp"
	"net/url"
	"strings"

	"github.com/tomczykhubert/porch/internal/api"
	"github.com/tomczykhubert/porch/internal/config"
	"github.com/tomczykhubert/porch/internal/i18n"
)

// newWebSearch builds the palette's web search row from the config (docs/development/decisions/search.md): the
// engine's search address, and the row's label and icon, which follow the engine unless the
// config names them.
func newWebSearch(s config.Search, locale string, icon iconURL) api.WebSearch {
	engine := engineOf(s)
	name := cmp.Or(s.Name, engine.name)
	ic := iconFor(s.Icon, icon)
	return api.WebSearch{
		URL:         engine.url,
		Label:       strings.ReplaceAll(i18n.T(locale, "search.web"), "{engine}", name),
		IconURL:     ic.URL,
		IconDarkURL: ic.DarkURL,
		Initial:     initial(name),
		Color:       paletteColor(name, nil),
	}
}

// searchEngine is an engine's name and its search address with {query}.
type searchEngine struct {
	name, url string
}

// searchEngines are the presets of search.engine; the config schema lists the same names, plus
// "searxng" and "custom", which take their address from search.url.
var searchEngines = map[string]searchEngine{
	"google":     {"Google", "https://www.google.com/search?q={query}"},
	"duckduckgo": {"DuckDuckGo", "https://duckduckgo.com/?q={query}"},
	"bing":       {"Bing", "https://www.bing.com/search?q={query}"},
	"brave":      {"Brave Search", "https://search.brave.com/search?q={query}"},
	"startpage":  {"Startpage", "https://www.startpage.com/sp/search?query={query}"},
	"kagi":       {"Kagi", "https://kagi.com/search?q={query}"},
	"ecosia":     {"Ecosia", "https://www.ecosia.org/search?q={query}"},
}

// engineOf is the configured engine: a preset, a SearXNG instance at search.url, or a custom
// template, which is named after its host.
func engineOf(s config.Search) searchEngine {
	switch s.Engine {
	case "searxng":
		return searchEngine{"SearXNG", strings.TrimSuffix(s.URL, "/") + "/search?q={query}"}
	case "custom":
		u, err := url.Parse(s.URL)
		if err != nil {
			return searchEngine{s.URL, s.URL}
		}
		return searchEngine{u.Hostname(), s.URL}
	}
	return searchEngines[s.Engine]
}
