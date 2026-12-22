// Package widgets fetches the figures a tile's widget shows, one file per kind of app. A widget
// returns raw fields; the server translates and formats them. See docs/widgets/README.md.
package widgets

import (
	"context"
	"net/http"
	"time"

	"github.com/tomczykhubert/porch/internal/config"
)

// Timeout bounds one fetch, so a silent app shows as unavailable instead of holding the page.
const Timeout = 5 * time.Second

// Unit says how a figure is formatted.
type Unit string

const (
	Count   Unit = "count"
	Percent Unit = "percent"
	Ms      Unit = "ms"
	// Age is the time since Field.At, worked out at formatting so a kept answer still ages.
	Age Unit = "age"
	// Bytes is shown in binary steps (KiB, MiB, ...).
	Bytes Unit = "bytes"
	// ByteRate is bytes per second, in the steps of Bytes ("5.1 MiB/s").
	ByteRate Unit = "byte_rate"
	Kcal     Unit = "kcal"
	// Money is an amount in Field.Currency, as a count with the currency's symbol after it
	// ("52 tys. zł").
	Money Unit = "money"
)

// needsAttention is the i18n key of the screen-reader words for any figure past its threshold.
const needsAttention = "widget.needs_attention"

// Field is one figure, before the server translates and formats it.
type Field struct {
	Label     string // i18n key, e.g. "widget.immich.photos"
	LabelArg  string // put in place of {n} in the translated label ("queries, {n} h")
	Value     float64
	At        time.Time // for Age: the instant the age counts from
	Total     float64   // shown after the value as "/Total" when not 0 (9 of 10 guests running)
	Unit      Unit
	Currency  string  // for Money: the currency's code ("PLN"), the key of its symbol in the locale files
	Bar       bool    // show the value as a bar: a percentage of 100, anything else of Whole
	Whole     float64 // for a bar of anything but a percentage; 0 leaves the bar empty
	Warn      bool    // past the figure's threshold
	WarnWords string  // i18n key of the words read to screen readers when Warn
}

// Widget fetches its fields. secrets holds the config's secrets by name, already resolved.
type Widget interface {
	Fetch(ctx context.Context, client *http.Client, secrets map[string]string) ([]Field, error)
	// Placeholder is the fields without values, shown until the first fetch has answered.
	Placeholder() []Field
}

// New returns the widget for a config entry; ok is false for a type this build does not know.
func New(w config.Widget) (Widget, bool) {
	return newWidget(w, w.Fields())
}

// newWidget is the widget showing the figures shown, names from its menu; a type whose figures are
// fixed ignores them.
func newWidget(w config.Widget, shown []string) (Widget, bool) {
	switch {
	case w.Immich != nil:
		return immich{url: string(w.Immich.URL)}, true
	case w.Proxmox != nil:
		return proxmox{url: string(w.Proxmox.URL)}, true
	case w.AdGuard != nil:
		return adguard{url: string(w.AdGuard.URL)}, true
	case w.Alertmanager != nil:
		return alertmanager{url: string(w.Alertmanager.URL), filter: w.Alertmanager.Filter, shown: shown}, true
	case w.PBS != nil:
		return newPBS(*w.PBS, shown), true
	case w.Backrest != nil:
		return backrest{url: string(w.Backrest.URL), shown: shown}, true
	case w.Jellyfin != nil:
		return jellyfin{url: string(w.Jellyfin.URL), shown: shown}, true
	case w.Seerr != nil:
		return recipeWidget{recipe: seerr, url: string(w.Seerr.URL), shown: shown}, true
	case w.Sonarr != nil:
		return recipeWidget{recipe: sonarr, url: string(w.Sonarr.URL), shown: shown}, true
	case w.Radarr != nil:
		return recipeWidget{recipe: radarr, url: string(w.Radarr.URL), shown: shown}, true
	case w.Bazarr != nil:
		return recipeWidget{recipe: bazarr, url: string(w.Bazarr.URL), shown: shown}, true
	case w.Paperless != nil:
		return recipeWidget{recipe: paperless, url: string(w.Paperless.URL), shown: shown}, true
	case w.Cleanuparr != nil:
		return recipeWidget{recipe: cleanuparr, url: string(w.Cleanuparr.URL), shown: shown}, true
	case w.QBittorrent != nil:
		return recipeWidget{recipe: qbittorrent, url: string(w.QBittorrent.URL), shown: shown}, true
	case w.Aurral != nil:
		return recipeWidget{recipe: aurral, url: string(w.Aurral.URL), shown: shown}, true
	case w.SparkyFitness != nil:
		return recipeWidget{recipe: sparkyfitness, url: string(w.SparkyFitness.URL), shown: shown}, true
	case w.Sure != nil:
		return sure{url: string(w.Sure.URL), shown: shown}, true
	}
	return nil, false
}
