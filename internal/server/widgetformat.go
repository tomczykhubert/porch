package server

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/tomczykhubert/porch/internal/api"
	"github.com/tomczykhubert/porch/internal/i18n"
	"github.com/tomczykhubert/porch/internal/live"
	"github.com/tomczykhubert/porch/internal/widgets"
)

// Widget figures are formatted here, on the server, for the viewer's locale, so the client only
// puts the strings in place. The separators and the compact suffixes come from the locale files.

// staleAfter is how old the last good figures may be, after a failed fetch, before the widget says
// it has no data instead.
const staleAfter = 5 * time.Minute

// formatField translates a widget's field and formats its value for locale.
func formatField(f widgets.Field, locale string) api.WidgetField {
	out := api.WidgetField{
		Label: fieldLabel(f, locale),
		Value: formatNumber(f.Value, f.Unit, locale),
		Unit:  unitText(f.Unit),
	}
	if f.Total > 0 { // "9" with "/10" after it: running of all
		out.Unit = "/" + formatNumber(f.Total, widgets.Count, locale)
	}
	if f.Bar {
		share := math.Round(math.Min(math.Max(f.Value/100, 0), 1)*10000) / 10000
		out.Bar = &share
	}
	if f.Warn {
		out.Warn, out.WarnText = true, i18n.T(locale, f.WarnWords)
	}
	return out
}

// placeholderField is a field in the page before its figure arrives: its label, a dash for the
// value and an empty bar, so the figure takes the same room when it comes.
func placeholderField(f widgets.Field, locale string) api.WidgetField {
	out := api.WidgetField{Label: fieldLabel(f, locale), Value: "–", Unit: unitText(f.Unit)}
	if f.Bar {
		out.Bar = new(float64)
	}
	return out
}

// fieldLabel translates a field's label and puts its argument in place of {n} ("queries, 24 h").
func fieldLabel(f widgets.Field, locale string) string {
	return strings.Replace(i18n.T(locale, f.Label), "{n}", f.LabelArg, 1)
}

// formatNumber writes a figure the way the page shows it: counts in full below 10 000 and compact
// above ("48,2 tys.", "1.2M"); other units with one decimal below 10 and none from 10 up, since
// "12.05%" says no more than "12%" at a glance.
func formatNumber(v float64, unit widgets.Unit, locale string) string {
	decimal := i18n.T(locale, "number.decimal")
	// Each form is chosen by the value as it will be shown, after rounding: 9.96% shows as "10",
	// not "10,0", and 999 960 as "1,0 mln", not "1000,0 tys.".
	if unit != widgets.Count {
		if tenths := math.Round(v*10) / 10; tenths < 10 {
			return oneDecimal(tenths, decimal)
		}
		return strconv.Itoa(int(math.Round(v)))
	}
	n := math.Round(v)
	switch thousands := math.Round(n/100) / 10; {
	case thousands >= 1000:
		return oneDecimal(math.Round(n/100_000)/10, decimal) + i18n.T(locale, "number.million")
	case n >= 10_000:
		return oneDecimal(thousands, decimal) + i18n.T(locale, "number.thousand")
	default:
		return strconv.Itoa(int(n)) // no thousands separator below 10 000, in any locale
	}
}

func oneDecimal(v float64, decimal string) string {
	return strings.Replace(strconv.FormatFloat(v, 'f', 1, 64), ".", decimal, 1)
}

func unitText(u widgets.Unit) string {
	switch u {
	case widgets.Percent:
		return "%"
	case widgets.Ms:
		return "ms"
	}
	return ""
}

// widgetAnswer is a widget as /api/widgets answers it: its state, and its figures only when fresh.
func widgetAnswer(e live.Entry[[]widgets.Field], now time.Time, locale string) api.Widget {
	out := api.Widget{State: widgetState(e, now)}
	if out.State == "ok" {
		for _, f := range e.Value {
			out.Fields = append(out.Fields, formatField(f, locale))
		}
	}
	return out
}

// widgetState says what a widget shows: its figures while they are fresh (younger than the
// store's TTL), "pending" while the fetch that Get started for older or missing figures runs, or
// "unavailable" when the app failed and there is no good value recent enough. Figures older than
// the TTL are never shown, so a page opened after a break never shows old figures as current; only
// after a failure are the last good ones kept, for staleAfter.
func widgetState(e live.Entry[[]widgets.Field], now time.Time) string {
	age := now.Sub(e.At)
	switch {
	case e.Has && age < widgetTTL:
		return "ok"
	case e.Failed && e.Has && age <= staleAfter:
		return "ok"
	case e.Failed:
		return "unavailable"
	}
	return "pending"
}
