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

// Widget figures are formatted on the server, for the viewer's locale: the client only puts the
// strings in place.

// staleAfter is how old the last good figures may be, after a failed fetch, before the widget says
// it has no data instead.
const staleAfter = 5 * time.Minute

// formatField shows a compact count's scale and an age's as the unit, small after the number
// ("284" "K", "26" "h"), as "%" is.
func formatField(f widgets.Field, now time.Time, locale string) api.WidgetField {
	var value, scale string
	if f.Unit == widgets.Age {
		value, scale = formatAge(f.At, now, locale)
	} else {
		value, scale = formatNumber(f.Value, f.Unit, locale)
	}
	out := api.WidgetField{
		Label: fieldLabel(f, locale),
		Value: value,
		Unit:  scale + unitText(f, locale),
	}
	if f.Total > 0 { // "9" with "/10" after it: running of all
		total, totalScale := formatNumber(f.Total, widgets.Count, locale)
		out.Unit += "/" + total + totalScale
	}
	if f.Bar {
		share := barShare(f)
		out.Bar = &share
	}
	if f.Warn {
		out.Warn, out.WarnText = true, i18n.T(locale, f.WarnWords)
	}
	return out
}

// barShare is a percentage's share of 100, or another value's share of its whole, from empty to
// full. With no whole (a budget not set), the bar is empty.
func barShare(f widgets.Field) float64 {
	whole := 100.0
	if f.Unit != widgets.Percent {
		whole = f.Whole
	}
	if whole <= 0 {
		return 0
	}
	return math.Round(math.Min(math.Max(f.Value/whole, 0), 1)*10000) / 10000
}

// placeholderField has a dash for the value and an empty bar, so the figure takes the same room
// when it comes.
func placeholderField(f widgets.Field, locale string) api.WidgetField {
	out := api.WidgetField{Label: fieldLabel(f, locale), Value: "–", Unit: unitText(f, locale)}
	if f.Bar {
		out.Bar = new(float64)
	}
	return out
}

// fieldLabel puts the label's argument in place of {n} ("queries, 24 h").
func fieldLabel(f widgets.Field, locale string) string {
	return strings.Replace(i18n.T(locale, f.Label), "{n}", f.LabelArg, 1)
}

// formatNumber writes a figure and its scale within the width the page budgets
// (docs/development/decisions/ui.md): three digits at most, and no decimal for a whole percentage
// ("5%", not "5.0%"), which an app that counts in whole percents sends. Milliseconds show four
// digits from 1000 rather than switch to seconds.
func formatNumber(v float64, unit widgets.Unit, locale string) (number, scale string) {
	decimal := i18n.T(locale, "number.decimal")
	switch unit {
	case widgets.Count, widgets.Kcal, widgets.Money:
		return formatCount(math.Round(v), locale, decimal)
	case widgets.Bytes:
		return formatBytes(math.Round(v), locale, decimal)
	case widgets.ByteRate:
		number, scale = formatBytes(math.Round(v), locale, decimal)
		return number, scale + i18n.T(locale, "rate.per_second")
	}
	tenths := math.Round(v * 10)
	if unit == widgets.Percent && math.Mod(tenths, 10) == 0 {
		return strconv.Itoa(int(tenths / 10)), ""
	}
	return threeDigits(tenths, math.Round(v), decimal), ""
}

// formatCount writes a count in full below 10 000, compact above. A count below 0 (kcal left past
// a goal) takes an ASCII minus, which every face draws at the width the figures budget for.
func formatCount(n float64, locale, decimal string) (number, scale string) {
	if n < 0 {
		number, scale = formatCount(-n, locale, decimal)
		return "-" + number, scale
	}
	if n < 10_000 {
		return strconv.Itoa(int(n)), "" // no thousands separator below 10 000, in any locale
	}
	s := scaleFor(n, countScales)
	return inScale(n, s, decimal), i18n.T(locale, s.key)
}

// formatBytes uses the smallest binary step in which the size shows below 1000 ("999 KiB"; 1000
// KiB is "1.0 MiB").
func formatBytes(n float64, locale, decimal string) (number, scale string) {
	if n < 1000 {
		return strconv.Itoa(int(n)), i18n.T(locale, "size.bytes")
	}
	s := scaleFor(n, byteScales)
	return inScale(n, s, decimal), i18n.T(locale, s.key)
}

// inScale writes n in scale s with three digits. Tenths are worked out from n, not from the
// quotient, so 9 950 000 is exactly 99.5 tenths of a million, which rounds to "10".
func inScale(n float64, s scale, decimal string) string {
	return threeDigits(math.Round(n/(s.size/10)), math.Round(n/s.size), decimal)
}

// formatAge writes days from two up: a daily backup's limit sits just past one day, where "25 h"
// says more than "1 day", and Polish "dni" fits every number from two up, so no plural rules are
// needed. It rounds down: rounding up would show a limit of 26 h as passed before it is. An instant
// after now (clocks that disagree) is 0 minutes old.
func formatAge(at, now time.Time, locale string) (number, unit string) {
	age := max(now.Sub(at), 0)
	switch {
	case age < time.Hour:
		return strconv.Itoa(int(age / time.Minute)), i18n.T(locale, "age.minutes")
	case age < 48*time.Hour:
		return strconv.Itoa(int(age / time.Hour)), i18n.T(locale, "age.hours")
	}
	return strconv.Itoa(int(age / (24 * time.Hour))), i18n.T(locale, "age.days")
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

// byteScales are the steps of a size above bytes, smallest first: binary, as restic and Backrest
// count, so a figure reads as in the app itself.
var byteScales = []scale{
	{1 << 10, "size.kib"},
	{1 << 20, "size.mib"},
	{1 << 30, "size.gib"},
	{1 << 40, "size.tib"},
}

// scaleFor is the smallest scale in which n shows below 1000 after rounding (999 500 is "1.0M", not
// "1000K"), or the largest.
func scaleFor(n float64, scales []scale) scale {
	for _, s := range scales {
		if math.Round(n/s.size) < 1000 {
			return s
		}
	}
	return scales[len(scales)-1]
}

// threeDigits takes the figure rounded to tenths and to a whole number: one decimal below 10, none
// from 10 up. The form follows the value as shown, after rounding: 9.96% is "10", not "10,0".
func threeDigits(tenths, whole float64, decimal string) string {
	if tenths < 100 {
		return strings.Replace(strconv.FormatFloat(tenths/10, 'f', 1, 64), ".", decimal, 1)
	}
	return strconv.Itoa(int(whole))
}

func unitText(f widgets.Field, locale string) string {
	switch f.Unit {
	case widgets.Percent:
		return "%"
	case widgets.Ms:
		return "ms"
	case widgets.Kcal:
		return i18n.T(locale, "unit.kcal")
	case widgets.Money:
		return currencyText(f.Currency, locale)
	}
	return ""
}

// currencyText is the currency's short symbol from the locale files (" zł"), or nothing for a
// currency without one: an ISO code is too wide for the figure's column.
func currencyText(code, locale string) string {
	key := "currency." + code
	if text := i18n.T(locale, key); text != key { // T gives back the key it has no text for
		return text
	}
	return ""
}

// widgetAnswer carries figures only when they are fresh.
func widgetAnswer(e live.Entry[[]widgets.Field], now time.Time, ttl time.Duration, locale string) api.Widget {
	out := api.Widget{State: widgetState(e, now, ttl)}
	if out.State == "ok" {
		for _, f := range e.Value {
			out.Fields = append(out.Fields, formatField(f, now, locale))
		}
	}
	return out
}

// widgetState never shows figures older than the store's ttl, so a page opened after a break never
// shows old figures as current. Only after a failure are the last good ones kept, for staleAfter.
func widgetState(e live.Entry[[]widgets.Field], now time.Time, ttl time.Duration) string {
	age := now.Sub(e.At)
	switch {
	case e.Has && age < ttl:
		return "ok"
	case e.Failed && e.Has && age <= staleAfter:
		return "ok"
	case e.Failed:
		return "unavailable"
	}
	return "pending"
}
