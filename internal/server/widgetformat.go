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
// puts the strings in place. The separators and the scales of compact counts come from the locale
// files.

// staleAfter is how old the last good figures may be, after a failed fetch, before the widget says
// it has no data instead.
const staleAfter = 5 * time.Minute

// formatField translates a widget's field and formats its value for locale. A compact count's
// scale is shown as its unit, small after the number ("284" "K"), as "%" is.
func formatField(f widgets.Field, locale string) api.WidgetField {
	value, scale := formatNumber(f.Value, f.Unit, locale)
	out := api.WidgetField{
		Label: fieldLabel(f, locale),
		Value: value,
		Unit:  scale + unitText(f.Unit),
	}
	if f.Total > 0 { // "9" with "/10" after it: running of all
		total, totalScale := formatNumber(f.Total, widgets.Count, locale)
		out.Unit += "/" + total + totalScale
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

// formatNumber writes a figure the way the page shows it, as the number and the scale that goes
// after it: a count in full below 10 000 and compact from there ("48" and "K", "1.2" and "M"),
// with at most three digits, as a percentage: one decimal below 10 and none from 10 up, since
// "12.05%" or "283.7K" says no more than "12%" or "284K" at a glance. Milliseconds follow the same
// rule below 1000 and show four digits from there ("1250"). The page budgets a figure's width for
// that (docs/design.md §7).
func formatNumber(v float64, unit widgets.Unit, locale string) (number, scale string) {
	decimal := i18n.T(locale, "number.decimal")
	if unit != widgets.Count {
		return threeDigits(math.Round(v*10), math.Round(v), decimal), ""
	}
	n := math.Round(v)
	if n < 10_000 {
		return strconv.Itoa(int(n)), "" // no thousands separator below 10 000, in any locale
	}
	// Tenths are worked out from n, not from the quotient, so 9 950 000 is exactly 99.5 tenths of
	// a million, which rounds to "10".
	s := countScale(n)
	return threeDigits(math.Round(n/(s.size/10)), math.Round(n/s.size), decimal), i18n.T(locale, s.key)
}

type scale struct {
	size float64
	key  string // its text in the locale files
}

// countScales are the compact forms of a count, smallest first.
var countScales = []scale{
	{1e3, "number.thousand"},
	{1e6, "number.million"},
	{1e9, "number.billion"},
}

// countScale is the scale a count is shown in: the smallest in which it shows below 1000 after
// rounding (999 500 is "1.0M", not "1000K"), or the largest, past which the number grows.
func countScale(n float64) scale {
	for _, s := range countScales {
		if math.Round(n/s.size) < 1000 {
			return s
		}
	}
	return countScales[len(countScales)-1]
}

// threeDigits writes a figure, given it rounded to tenths and to a whole number: one decimal below
// 10 ("9,9"), none from 10 up ("10", "999"). Each form is chosen by the value as it will be shown,
// after rounding: 9.96% shows as "10", not "10,0".
func threeDigits(tenths, whole float64, decimal string) string {
	if tenths < 100 {
		return strings.Replace(strconv.FormatFloat(tenths/10, 'f', 1, 64), ".", decimal, 1)
	}
	return strconv.Itoa(int(whole))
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
