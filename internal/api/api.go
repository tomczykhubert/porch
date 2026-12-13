// Package api holds the data shapes the server sends to the client. TypeScript types are
// generated from this package (see tygo.yaml); run `make generate` after changing it.
package api

// BootData is embedded in every page as JSON and read by the client before it renders.
type BootData struct {
	// Version of the running server, e.g. "v0.1.0" or "dev".
	Version string `json:"version"`
	// Locale is the BCP 47 tag of the UI language, e.g. "en".
	Locale string `json:"locale"`
	// Weather is the last known weather, if the config has a place and a reading exists yet; the
	// client shows it at once and refreshes it from /api/weather.
	Weather *Weather `json:"weather,omitempty"`
	// Labels are the UI strings the client sets itself, in the page's locale, by i18n key.
	Labels map[string]string `json:"labels"`
	// Search lists what the search palette can find, already limited to what the viewer may see.
	Search []SearchItem `json:"search"`
	// WebSearch is the palette's last row, which sends the typed text to the configured engine.
	WebSearch WebSearch `json:"webSearch"`
	// User is the viewer's opaque id, as /api/session answers it; the page leaves when the session
	// answers another one (a different account in the same browser).
	User string `json:"user"`
	// ServiceWorker tells the client to register /sw.js, which serves the page and its files from
	// the browser's own cache (config key service_worker).
	ServiceWorker bool `json:"serviceWorker"`
}

// SearchItem is an entry the search palette can find: a tile, a shortcut or a hidden site.
type SearchItem struct {
	// Kind is "app" for tiles and shortcuts and "site" for hidden sites; the palette groups by it.
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	URL         string `json:"url"`
	// IconURL is the icon's address; without one, the row shows Initial on Color. With an icon
	// file per theme it is the light theme's, and IconDarkURL the dark theme's.
	IconURL     string `json:"iconUrl,omitempty"`
	IconDarkURL string `json:"iconDarkUrl,omitempty"`
	Initial     string `json:"initial"`
	Color       string `json:"color"`
}

// WebSearch is the search palette's web search row.
type WebSearch struct {
	// URL is the engine's search address with {query} where the typed text goes, encoded.
	URL string `json:"url"`
	// Label names the row in the page's locale, e.g. "Search with DuckDuckGo".
	Label string `json:"label"`
	// IconURL is the configured icon's address; without one, the row shows Initial on Color. With
	// an icon file per theme it is the light theme's, and IconDarkURL the dark theme's.
	IconURL     string `json:"iconUrl,omitempty"`
	IconDarkURL string `json:"iconDarkUrl,omitempty"`
	Initial     string `json:"initial"`
	Color       string `json:"color"`
}

// Widget is one tile's widget as the viewer sees it: its figures, ready to show. /api/widgets
// answers a map of these by widget key.
type Widget struct {
	// State is "ok" (fresh figures), "pending" (none fresh: the server is fetching them, ask again
	// shortly) or "unavailable" (the app failed and the last figures are older than staleAfter in
	// internal/server, or there never were any).
	State string `json:"state"`
	// Fields are the figures, only when State is "ok"; the page has its own placeholders.
	Fields []WidgetField `json:"fields,omitempty"`
}

// WidgetField is one figure, formatted for the viewer's locale on the server.
type WidgetField struct {
	Label string `json:"label"` // e.g. "zdjęcia"
	Value string `json:"value"` // e.g. "48", "2,4"; "–" in the page's placeholder
	Unit  string `json:"unit"`  // after the value, small: "%", "ms", "/10", a count's scale ("tys.", "K") or ""
	// Bar is the share of a whole (0–1) shown as a bar under the figure, for percentages.
	Bar *float64 `json:"bar,omitempty"`
	// Warn marks a figure past its widget's threshold; WarnText says so in words.
	Warn     bool   `json:"warn,omitempty"`
	WarnText string `json:"warnText,omitempty"`
}

// Session is the answer of /api/session: who the proxy says is looking, as an opaque id (never
// the user name). The page compares it with the one it was rendered for.
type Session struct {
	User string `json:"user"`
}

// Statuses is the answer of /api/status: the state ("up", "down", "unknown") of each monitored
// tile the viewer can see, by its status key.
type Statuses map[string]string

// Weather is the weather on the clock card, served by /api/weather.
type Weather struct {
	Temperature float64 `json:"temperature"`
	// Icon names the weather icon: clear-day, clear-night, partly-cloudy-day, partly-cloudy-night,
	// cloudy, fog, drizzle, rain, snow, storm.
	Icon string `json:"icon"`
	// Description in the page's locale, e.g. "Light rain".
	Description string `json:"description"`
	// Place is the configured label, e.g. "Berlin"; may be empty.
	Place string `json:"place"`
}
