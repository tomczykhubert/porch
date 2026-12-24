// Package api holds the data shapes the server sends to the client. TypeScript types are
// generated from this package (see tygo.yaml); run `make generate` after changing it.
package api

// BootData is embedded in every page as JSON and read by the client before it renders.
type BootData struct {
	// Version of the running server, e.g. "v0.1.0" or "dev".
	Version string `json:"version"`
	// Locale is a BCP 47 tag, e.g. "en".
	Locale string `json:"locale"`
	// Weather is the last known reading, if any; the client shows it at once and refreshes it from
	// /api/weather.
	Weather *Weather `json:"weather,omitempty"`
	// Labels are the UI strings the client sets itself, in the page's locale, by i18n key.
	Labels map[string]string `json:"labels"`
	// Search is already limited to what the viewer may see.
	Search []SearchItem `json:"search"`
	// WebSearch is the palette's last row.
	WebSearch WebSearch `json:"webSearch"`
	// User is the viewer's opaque id, as /api/session answers it; the page leaves when the session
	// answers another one.
	User string `json:"user"`
	// ServiceWorker tells the client to register /sw.js (config key service_worker).
	ServiceWorker bool `json:"serviceWorker"`
}

// SearchItem is an entry the search palette can find: a tile, a shortcut, a hidden site or a tab.
type SearchItem struct {
	// Kind is "app" for tiles and shortcuts, "site" for hidden sites and "tab" for a tab of the
	// tab bar (its URL is the tab's fragment); the palette groups by it.
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	URL         string `json:"url"`
	// Without IconURL the row shows Initial on Color. With an icon file per theme it is the light
	// theme's, and IconDarkURL the dark theme's.
	IconURL     string `json:"iconUrl,omitempty"`
	IconDarkURL string `json:"iconDarkUrl,omitempty"`
	Initial     string `json:"initial"`
	Color       string `json:"color"`
	// Tab is the fragment of an app's tab ("#tab-home") when there is a tab bar, and Group the name
	// of its group: the preview pane says where the app is.
	Tab   string `json:"tab,omitempty"`
	Group string `json:"group,omitempty"`
	// OffPage marks an app whose tile is off the page (config key page: false): search finds it,
	// but a tab's preview does not list it.
	OffPage bool `json:"offPage,omitempty"`
	// WidgetKey and StatusKey are those of the app's tile, whose figures and status the preview pane
	// shows.
	WidgetKey string `json:"widgetKey,omitempty"`
	StatusKey string `json:"statusKey,omitempty"`
	// Status is set only for a monitored tile off the page: its last known state (up, down,
	// unknown), as a tile on the page carries it in its markup.
	Status string `json:"status,omitempty"`
	// WidgetPlaceholder is set only for a widget tile off the page, which the pane cannot copy: its
	// last known labels with dashes for the values, never figures.
	WidgetPlaceholder []WidgetField `json:"widgetPlaceholder,omitempty"`
	// WidgetMore marks a widget whose menu has figures its tile doesn't show: the preview pane asks
	// for them with /api/widgets?key=K&menu=1.
	WidgetMore bool `json:"widgetMore,omitempty"`
}

type WebSearch struct {
	// URL is the engine's search address with {query} where the typed text goes, encoded.
	URL string `json:"url"`
	// Label names the row in the page's locale, e.g. "Search with DuckDuckGo".
	Label string `json:"label"`
	// IconURL and IconDarkURL are as in SearchItem.
	IconURL     string `json:"iconUrl,omitempty"`
	IconDarkURL string `json:"iconDarkUrl,omitempty"`
	Initial     string `json:"initial"`
	Color       string `json:"color"`
}

// Widget is one tile's widget as the viewer sees it. /api/widgets answers a map of these by widget
// key.
type Widget struct {
	// State is "ok" (fresh figures), "pending" (the server is fetching them: ask again shortly) or
	// "unavailable" (the app failed and no figures are recent enough).
	State string `json:"state"`
	// Fields are set only when State is "ok"; the page has its own placeholders.
	Fields []WidgetField `json:"fields,omitempty"`
}

// WidgetField is one figure, formatted for the viewer's locale on the server.
type WidgetField struct {
	Label string `json:"label"` // e.g. "zdjęcia"
	Value string `json:"value"` // e.g. "48", "2,4"; "–" in the page's placeholder
	Unit  string `json:"unit"`  // after the value, small: "%", "ms", "/10", a count's scale ("tys.", "K"), a currency ("zł") or ""
	// Bar is the share of a whole (0–1) shown as a bar under the figure: a percentage of 100, or
	// another value of its own whole (spent of a budget); 0 when there is no whole.
	Bar *float64 `json:"bar,omitempty"`
	// Warn marks a figure past its widget's threshold; WarnText says so in words.
	Warn     bool   `json:"warn,omitempty"`
	WarnText string `json:"warnText,omitempty"`
}

// Session is the answer of /api/session: who the proxy says is looking, as an opaque id (never
// the user name).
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

// Notifications is the answer of /api/notifications: the messages of every source the viewer may
// see, newest first, and how each source's last read went.
type Notifications struct {
	Messages []Notification       `json:"messages"`
	Sources  []NotificationSource `json:"sources"`
}

// Notification is one message as plain text. It never names its ntfy topic, whose name can be the
// password to it.
type Notification struct {
	// Key names the message across its updates, so a browser can hide it; an update to priority 4 or 5
	// has another. It says nothing of the topic or the server.
	Key      string `json:"key"`
	Source   string `json:"source"`
	Time     int64  `json:"time"`     // Unix time, in seconds
	Title    string `json:"title"`    // the source's name when the message has none
	Message  string `json:"message"`  // may be empty
	Priority int    `json:"priority"` // ntfy's: 1 (lowest) to 5 (urgent), 3 when the sender set none
	// Expires is when ntfy forgets the message, in Unix time; left out when ntfy does not say.
	Expires int64    `json:"expires,omitempty"`
	Tags    []string `json:"tags,omitempty"`
	// Link is the http(s) address the message opens, if any.
	Link string `json:"link,omitempty"`
}

type NotificationSource struct {
	Name string `json:"name"`
	// State is "ok", "pending" (the server is reading it: ask again shortly) or "unavailable" (the
	// last read failed). Without "ok", its messages, if any, are from an earlier read.
	State string `json:"state"`
}
