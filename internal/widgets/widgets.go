// Package widgets fetches the figures a tile's widget shows, one file per kind of app. A widget
// returns raw fields; the server keeps them (internal/live), translates the labels and formats the
// numbers for the viewer, so a widget knows nothing about the page. See docs/widgets/README.md.
package widgets

import (
	"context"
	"net/http"
	"time"

	"github.com/tomczykhubert/porch/internal/config"
)

// Timeout bounds one fetch: an app that does not answer shows as unavailable, never as a page
// that waits.
const Timeout = 5 * time.Second

// Unit says how a figure is formatted.
type Unit string

const (
	Count   Unit = "count"
	Percent Unit = "percent"
	Ms      Unit = "ms"
	// Age is how long ago Field.At was, worked out when the answer is formatted, so a kept answer
	// still ages; Value is not used.
	Age Unit = "age"
	// Bytes is a size, shown in binary steps (KiB, MiB, ...).
	Bytes Unit = "bytes"
	// Kcal is energy in kilocalories, shown as a count is, with its symbol after it.
	Kcal Unit = "kcal"
)

// needsAttention is the i18n key of the words read to screen readers for a figure past its
// threshold, a recipe's or a handwritten widget's: one phrase for all, as a figure's label already
// says what it is.
const needsAttention = "widget.needs_attention"

// Field is one figure, before the server translates and formats it.
type Field struct {
	Label     string // i18n key, e.g. "widget.immich.photos"
	LabelArg  string // put in place of {n} in the translated label ("queries, {n} h")
	Value     float64
	At        time.Time // for Age: the instant the age counts from
	Total     float64   // shown after the value as "/Total" when not 0 (9 of 10 guests running)
	Unit      Unit
	Bar       bool   // show Value/100 as a bar (percentages of a whole)
	Warn      bool   // past the figure's threshold
	WarnWords string // i18n key of the words read to screen readers when Warn
}

// Widget fetches its fields. secrets holds the config's secrets by name, already resolved.
type Widget interface {
	Fetch(ctx context.Context, client *http.Client, secrets map[string]string) ([]Field, error)
	// Placeholder is the fields without values, shown until the first fetch has answered.
	Placeholder() []Field
}

// New returns the widget for a config entry; ok is false for a type this build does not know.
func New(w config.Widget) (Widget, bool) {
	switch {
	case w.Immich != nil:
		return immich{url: string(w.Immich.URL)}, true
	case w.Proxmox != nil:
		return proxmox{url: string(w.Proxmox.URL)}, true
	case w.AdGuard != nil:
		return adguard{url: string(w.AdGuard.URL)}, true
	case w.Alertmanager != nil:
		return alertmanager{url: string(w.Alertmanager.URL), filter: w.Alertmanager.Filter, shown: w.Alertmanager.Fields}, true
	case w.PBS != nil:
		return newPBS(*w.PBS), true
	case w.Backrest != nil:
		return backrest{url: string(w.Backrest.URL), shown: w.Backrest.Fields}, true
	case w.Jellyfin != nil:
		return jellyfin{url: string(w.Jellyfin.URL), shown: w.Jellyfin.Fields}, true
	case w.Seerr != nil:
		return recipeWidget{recipe: seerr, url: string(w.Seerr.URL), shown: w.Seerr.Fields}, true
	case w.Sonarr != nil:
		return recipeWidget{recipe: sonarr, url: string(w.Sonarr.URL), shown: w.Sonarr.Fields}, true
	case w.Radarr != nil:
		return recipeWidget{recipe: radarr, url: string(w.Radarr.URL), shown: w.Radarr.Fields}, true
	case w.Bazarr != nil:
		return recipeWidget{recipe: bazarr, url: string(w.Bazarr.URL), shown: w.Bazarr.Fields}, true
	case w.Paperless != nil:
		return recipeWidget{recipe: paperless, url: string(w.Paperless.URL), shown: w.Paperless.Fields}, true
	case w.Cleanuparr != nil:
		return recipeWidget{recipe: cleanuparr, url: string(w.Cleanuparr.URL), shown: w.Cleanuparr.Fields}, true
	case w.SparkyFitness != nil:
		return recipeWidget{recipe: sparkyfitness, url: string(w.SparkyFitness.URL), shown: w.SparkyFitness.Fields}, true
	}
	return nil, false
}
