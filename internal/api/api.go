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
