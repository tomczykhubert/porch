package server

import (
	"testing"
	"time"

	"github.com/tomczykhubert/porch/internal/config"
	"github.com/tomczykhubert/porch/internal/live"
	"github.com/tomczykhubert/porch/internal/widgets"
)

// The scale comes apart from the number, to be shown as its unit.
func TestFormatNumber(t *testing.T) {
	const tys, mln, mld = "\u00a0tys.", "\u00a0mln", "\u00a0mld" // a no-break space, as in CLDR
	for _, tc := range []struct {
		value                    float64
		unit                     widgets.Unit
		pl, plScale, en, enScale string
	}{
		{193, widgets.Count, "193", "", "193", ""},
		{3527, widgets.Count, "3527", "", "3527", ""},
		{9_999, widgets.Count, "9999", "", "9999", ""},
		{9_999.6, widgets.Count, "10", tys, "10", "K"}, // rounds up to 10 000
		{12_345, widgets.Count, "12", tys, "12", "K"},
		{48_213, widgets.Count, "48", tys, "48", "K"},
		{99_499, widgets.Count, "99", tys, "99", "K"},
		{99_500, widgets.Count, "100", tys, "100", "K"},
		{283_660, widgets.Count, "284", tys, "284", "K"},
		{999_499, widgets.Count, "999", tys, "999", "K"},
		{999_500, widgets.Count, "1,0", mln, "1.0", "M"}, // a million, not "1000 tys."
		{1_234_567, widgets.Count, "1,2", mln, "1.2", "M"},
		{9_949_999, widgets.Count, "9,9", mln, "9.9", "M"},
		{9_950_000, widgets.Count, "10", mln, "10", "M"}, // rounds up to 10, so no decimal
		{999_499_999, widgets.Count, "999", mln, "999", "M"},
		{999_500_000, widgets.Count, "1,0", mld, "1.0", "B"},
		{48_213_000_000, widgets.Count, "48", mld, "48", "B"},
		{9.96, widgets.Percent, "10", "", "10", ""}, // rounds up to 10, so no decimal
		{2.4, widgets.Percent, "2,4", "", "2.4", ""},
		{0, widgets.Percent, "0", "", "0", ""},    // whole: no decimal
		{5, widgets.Percent, "5", "", "5", ""},    // whole: no decimal
		{2.04, widgets.Percent, "2", "", "2", ""}, // whole once rounded to tenths
		{0.04, widgets.Percent, "0", "", "0", ""}, // likewise
		{0.05, widgets.Percent, "0,1", "", "0.1", ""},
		{12.05, widgets.Percent, "12", "", "12", ""},
		{96.1, widgets.Percent, "96", "", "96", ""},
		{4.358, widgets.Ms, "4,4", "", "4.4", ""},
		{1250.4, widgets.Ms, "1250", "", "1250", ""}, // four digits from 1000 ms: no seconds
	} {
		if got, scale := formatNumber(tc.value, tc.unit, "pl"); got != tc.pl || scale != tc.plScale {
			t.Errorf("pl %v %s: %q %q, want %q %q", tc.value, tc.unit, got, scale, tc.pl, tc.plScale)
		}
		if got, scale := formatNumber(tc.value, tc.unit, "en"); got != tc.en || scale != tc.enScale {
			t.Errorf("en %v %s: %q %q, want %q %q", tc.value, tc.unit, got, scale, tc.en, tc.enScale)
		}
	}
}

// The page budgets a figure's width for three digits (docs/development/decisions/ui.md): no compact
// count up to 999 billion shows more, on either side of each boundary where its form changes.
func TestCompactCountHasAtMostThreeDigits(t *testing.T) {
	for v := 10_000.0; v < 999e9; v *= 10 {
		for _, near := range []float64{v, v * 0.99949, v * 0.9995, v * 1.0005, v * 9.9949, v * 9.995} {
			if near < 10_000 || near >= 999e9 { // in full below 10 000; past 999 billion, the guard
				continue
			}
			for _, locale := range []string{"pl", "en"} {
				number, scale := formatNumber(near, widgets.Count, locale)
				if digits(number) > 3 || scale == "" {
					t.Errorf("%s %v: %q %q, want at most three digits and a scale", locale, near, number, scale)
				}
			}
		}
	}
}

// A count below 0 takes an ASCII minus. Kcal is a count with its symbol after it, in every form.
func TestNegativeCountsAndKcal(t *testing.T) {
	const tys = "\u00a0tys."
	for _, tc := range []struct {
		value                  float64
		unit                   widgets.Unit
		pl, plUnit, en, enUnit string
	}{
		{-400, widgets.Count, "-400", "", "-400", ""},
		{-9_999, widgets.Count, "-9999", "", "-9999", ""},
		{-9_999.6, widgets.Count, "-10", tys, "-10", "K"}, // rounds to -10 000
		{-12_345, widgets.Count, "-12", tys, "-12", "K"},
		{-0.4, widgets.Count, "0", "", "0", ""}, // rounds to 0, which has no sign
		{1240, widgets.Kcal, "1240", " kcal", "1240", " kcal"},
		{-400, widgets.Kcal, "-400", " kcal", "-400", " kcal"},
		{-9_999, widgets.Kcal, "-9999", " kcal", "-9999", " kcal"},
		{-12_345, widgets.Kcal, "-12", tys + " kcal", "-12", "K kcal"},
		{0, widgets.Kcal, "0", " kcal", "0", " kcal"},
	} {
		for _, l := range []struct{ locale, value, unit string }{{"pl", tc.pl, tc.plUnit}, {"en", tc.en, tc.enUnit}} {
			got := formatField(widgets.Field{Label: "widget.sparkyfitness.net", Value: tc.value, Unit: tc.unit}, time.Time{}, l.locale)
			if got.Value != l.value || got.Unit != l.unit {
				t.Errorf("%s %v %s: %q %q, want %q %q", l.locale, tc.value, tc.unit, got.Value, got.Unit, l.value, l.unit)
			}
		}
	}
	if got := placeholderField(widgets.Field{Label: "widget.sparkyfitness.eaten", Unit: widgets.Kcal}, "pl"); got.Unit != " kcal" {
		t.Errorf("placeholder: %+v, want the unit kcal", got)
	}
}

// Bytes themselves are whole, and past TiB the number grows. The symbols are the same in every
// locale.
func TestFormatBytes(t *testing.T) {
	const kib, mib, gib, tib = 1 << 10, 1 << 20, 1 << 30, 1 << 40
	for _, tc := range []struct {
		name   string
		value  float64
		en, pl string
	}{
		{"nothing", 0, "0 B", "0 B"},
		{"bytes are whole", 5, "5 B", "5 B"},
		{"the most bytes below 1000", 999, "999 B", "999 B"},
		{"1000 bytes round to 1000: a KiB, not \"1000 B\"", 1000, "1.0 KiB", "1,0 KiB"},
		{"a byte short of a KiB", 1023, "1.0 KiB", "1,0 KiB"},
		{"a KiB", kib, "1.0 KiB", "1,0 KiB"},
		{"one and a half KiB", 1.5 * kib, "1.5 KiB", "1,5 KiB"},
		{"9.95 KiB round up to 10, so no decimal", 9.95 * kib, "10 KiB", "10 KiB"},
		{"the most KiB below 1000", 999.4 * kib, "999 KiB", "999 KiB"},
		{"999.5 KiB round to 1000: a MiB", 999.5 * kib, "1.0 MiB", "1,0 MiB"},
		{"the recorded Backrest's 30 days", 286_266_768, "273 MiB", "273 MiB"},
		{"1023.6 MiB: a GiB", 1023.6 * mib, "1.0 GiB", "1,0 GiB"},
		{"9.9 GiB", 9.9 * gib, "9.9 GiB", "9,9 GiB"},
		{"a TiB", tib, "1.0 TiB", "1,0 TiB"},
		{"past TiB the number grows", 1500 * tib, "1500 TiB", "1500 TiB"},
	} {
		for _, l := range []struct{ locale, want string }{{"en", tc.en}, {"pl", tc.pl}} {
			if number, scale := formatNumber(tc.value, widgets.Bytes, l.locale); number+scale != l.want {
				t.Errorf("%s, %s: %q %q, want %q", tc.name, l.locale, number, scale, l.want)
			}
		}
	}
	f := widgets.Field{Label: "widget.backrest.added", Value: 286_266_768, Unit: widgets.Bytes}
	if got := formatField(f, time.Time{}, "pl"); got.Value != "273" || got.Unit != " MiB" || got.Label != "dodane, 30 dni" {
		t.Errorf("field: %+v, want 273 with the unit MiB", got)
	}
	if got := placeholderField(f, "en"); got.Value != "–" || got.Unit != "" {
		t.Errorf("placeholder: %+v, want a dash without a unit", got)
	}
}

// A rate is a size per second, in the steps TestFormatBytes checks.
func TestFormatByteRate(t *testing.T) {
	for _, tc := range []struct {
		name   string
		value  float64
		en, pl string
	}{
		{"nothing moving", 0, "0 B/s", "0 B/s"},
		{"the most bytes below 1000", 999, "999 B/s", "999 B/s"},
		{"the sample's download", 5_400_000, "5.1 MiB/s", "5,1 MiB/s"},
	} {
		for _, l := range []struct{ locale, want string }{{"en", tc.en}, {"pl", tc.pl}} {
			got := formatField(widgets.Field{Label: "widget.qbittorrent.download", Value: tc.value, Unit: widgets.ByteRate}, time.Time{}, l.locale)
			if got.Value+got.Unit != l.want {
				t.Errorf("%s, %s: %q %q, want %q", tc.name, l.locale, got.Value, got.Unit, l.want)
			}
		}
	}
	if got := placeholderField(widgets.Field{Label: "widget.qbittorrent.download", Unit: widgets.ByteRate}, "en"); got.Value != "–" || got.Unit != "" {
		t.Errorf("placeholder: %+v, want a dash without a unit", got)
	}
}

// An amount is a count with its currency's symbol after it. A currency without a symbol in the
// locale files shows the number alone: its ISO code is too wide for the column.
func TestFormatMoney(t *testing.T) {
	for _, tc := range []struct {
		name     string
		value    float64
		currency string
		en, pl   string
	}{
		{"whole units, the minor ones rounded away", 4312.45, "PLN", "4312 zł", "4312 zł"},
		{"half a unit rounds up", 0.5, "PLN", "1 zł", "1 zł"},
		{"nothing", 0, "EUR", "0 €", "0 €"},
		{"below 0", -312.45, "PLN", "-312 zł", "-312 zł"},
		{"in full below 10 000", 9999.4, "USD", "9999 $", "9999 $"},
		{"compact from 10 000, three digits", 52_345.67, "PLN", "52K zł", "52 tys. zł"},
		{"a million and a half", 1_521_450, "PLN", "1.5M zł", "1,5 mln zł"},
		{"compact below 0", -888_000, "SEK", "-888K kr", "-888 tys. kr"},
		{"a currency without a symbol", 4312, "CHF", "4312", "4312"},
		{"no currency", 4312, "", "4312", "4312"},
	} {
		for _, l := range []struct{ locale, want string }{{"en", tc.en}, {"pl", tc.pl}} {
			got := formatField(widgets.Field{Label: "widget.sure.spent", Value: tc.value, Currency: tc.currency, Unit: widgets.Money}, time.Time{}, l.locale)
			if got.Value+got.Unit != l.want {
				t.Errorf("%s, %s: %q %q, want %q", tc.name, l.locale, got.Value, got.Unit, l.want)
			}
		}
	}
	if got := placeholderField(widgets.Field{Label: "widget.sure.spent", Unit: widgets.Money, Bar: true}, "pl"); got.Value != "–" || got.Unit != "" || got.Bar == nil || *got.Bar != 0 {
		t.Errorf("placeholder: %+v, want a dash without a unit, and an empty bar", got)
	}
}

// A bar of anything but a percentage shows the value's share of its whole, kept between empty and
// full; with no whole, the bar is empty.
func TestBarShowsTheShareOfItsWhole(t *testing.T) {
	for _, tc := range []struct {
		name  string
		field widgets.Field
		want  float64
	}{
		{"a percentage is a share of 100", widgets.Field{Value: 12.05, Unit: widgets.Percent, Bar: true, Whole: 50}, 0.1205},
		{"spent of a budget", widgets.Field{Value: 3000, Whole: 4000, Unit: widgets.Money, Bar: true}, 0.75},
		{"past the budget, full", widgets.Field{Value: 4312.45, Whole: 4000, Unit: widgets.Money, Bar: true}, 1},
		{"no budget set: empty", widgets.Field{Value: 5234.8, Unit: widgets.Money, Bar: true}, 0},
		{"below 0: empty", widgets.Field{Value: -10, Whole: 4000, Unit: widgets.Money, Bar: true}, 0},
	} {
		got := formatField(tc.field, time.Time{}, "en")
		if got.Bar == nil || *got.Bar != tc.want {
			t.Errorf("%s: bar %v, want %v", tc.name, got.Bar, tc.want)
		}
	}
}

// As a compact count: no size from a KiB up to 999 TiB shows more than three digits, on either
// side of each boundary where its form changes.
func TestSizeHasAtMostThreeDigits(t *testing.T) {
	const limit = 999 * (1 << 40)
	for v := 1000.0; v < limit; v *= 2 {
		for _, near := range []float64{v, v * 0.99949, v * 0.9995, v * 1.0005, v * 9.9949, v * 9.995, v * 1.024} {
			if near < 1000 || near >= limit { // whole bytes below 1000; past 999 TiB, the number grows
				continue
			}
			for _, locale := range []string{"pl", "en"} {
				if number, scale := formatNumber(near, widgets.Bytes, locale); digits(number) > 3 || scale == "" {
					t.Errorf("%s %v: %q %q, want at most three digits and a symbol", locale, near, number, scale)
				}
			}
		}
	}
}

func digits(s string) int {
	n := 0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			n++
		}
	}
	return n
}

func TestFormatFieldTranslatesAndMarks(t *testing.T) {
	f := widgets.Field{Label: "widget.immich.disk", Value: 96.1, Unit: widgets.Percent, Bar: true,
		Warn: true, WarnWords: "widget.immich.disk_warn"}
	got := formatField(f, time.Time{}, "pl")
	if got.Label != "dysk" || got.Value != "96" || got.Unit != "%" || got.Bar == nil || *got.Bar != 0.961 ||
		!got.Warn || got.WarnText != "prawie pełny" {
		t.Errorf("got %+v (bar %v)", got, got.Bar)
	}
	if got := formatField(widgets.Field{Label: "widget.immich.photos", Value: 3527, Unit: widgets.Count}, time.Time{}, "en"); got.Label != "photos" ||
		got.Value != "3527" || got.Unit != "" || got.Bar != nil || got.Warn {
		t.Errorf("count: %+v", got)
	}
	// A compact count's scale is shown as its unit: the number big, "K" small.
	if got := formatField(widgets.Field{Label: "widget.immich.photos", Value: 283_660, Unit: widgets.Count}, time.Time{}, "en"); got.Value != "284" || got.Unit != "K" {
		t.Errorf("compact count: %+v, want 284 with the unit K", got)
	}
}

func TestFormatAge(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	for _, tc := range []struct {
		name   string
		ago    time.Duration
		locale string
		want   string
	}{
		{"in the future (clocks that disagree)", -5 * time.Minute, "en", "0 min"},
		{"just now", 0, "en", "0 min"},
		{"a second short of an hour", time.Hour - time.Second, "en", "59 min"},
		{"an hour", time.Hour, "en", "1 h"},
		{"a second short of 26 h: not yet 26", 26*time.Hour - time.Second, "en", "25 h"},
		{"a minute short of two days", 48*time.Hour - time.Minute, "en", "47 h"},
		{"two days", 48 * time.Hour, "en", "2 days"},
		{"two days, in Polish", 48 * time.Hour, "pl", "2 dni"},
		{"five days, in Polish", 5*24*time.Hour + 23*time.Hour, "pl", "5 dni"},
		{"999 days: no upper bound", 999 * 24 * time.Hour, "en", "999 days"},
		{"minutes, in Polish", 30 * time.Minute, "pl", "30 min"},
	} {
		number, unit := formatAge(now.Add(-tc.ago), now, tc.locale)
		if number+unit != tc.want {
			t.Errorf("%s: %q %q, want %q", tc.name, number, unit, tc.want)
		}
	}
}

// An age is worked out when the answer is formatted, so the same kept answer is older a day later.
func TestAnAgeGrowsWhileItsAnswerIsKept(t *testing.T) {
	fetched := time.Unix(1_800_000_000, 0)
	f := widgets.Field{Label: "widget.pbs.last_backup", At: fetched.Add(-2 * time.Hour), Unit: widgets.Age}
	for _, tc := range []struct {
		now  time.Time
		want string
	}{
		{fetched, "2 h"},
		{fetched.Add(4 * time.Minute), "2 h"},
		{fetched.Add(24 * time.Hour), "26 h"},
	} {
		if got := formatField(f, tc.now, "en"); got.Value+got.Unit != tc.want || got.Label != "last backup" {
			t.Errorf("at %v: %+v, want %q", tc.now, got, tc.want)
		}
	}
	if got := placeholderField(f, "en"); got.Value != "–" || got.Unit != "" {
		t.Errorf("placeholder: %+v, want a dash without a unit", got)
	}
}

func TestWidgetState(t *testing.T) {
	now := time.Unix(10_000, 0)
	at := func(ago time.Duration) time.Time { return now.Add(-ago) }
	type entry = live.Entry[[]widgets.Field]
	for _, tc := range []struct {
		name  string
		entry entry
		want  string
	}{
		{"no value yet: the first fetch runs", entry{}, "pending"},
		{"a value 10 s old is fresh", entry{Has: true, At: at(10 * time.Second)}, "ok"},
		{"a value as old as the TTL is fetched again", entry{Has: true, At: at(widgetTTL)}, "pending"},
		{"an hour-old value is never shown", entry{Has: true, At: at(time.Hour)}, "pending"},
		{"failed, last good value 4 min old", entry{Has: true, At: at(4 * time.Minute), Failed: true}, "ok"},
		{"failed, last good value exactly 5 min old", entry{Has: true, At: at(staleAfter), Failed: true}, "ok"},
		{"failed, last good value 6 min old", entry{Has: true, At: at(6 * time.Minute), Failed: true}, "unavailable"},
		{"failed, never a good value", entry{Failed: true}, "unavailable"},
	} {
		if got := widgetState(tc.entry, now, widgetTTL); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

// The placeholder has the shape of the figure it stands for, so nothing moves when it arrives.
func TestPlaceholderFieldKeepsTheBarTrack(t *testing.T) {
	bar := placeholderField(widgets.Field{Label: "widget.immich.disk", Value: 96.1, Unit: widgets.Percent, Bar: true, Warn: true}, "en")
	if bar.Value != "–" || bar.Label != "disk" || bar.Unit != "%" || bar.Bar == nil || *bar.Bar != 0 || bar.Warn {
		t.Errorf("bar field: %+v (bar %v), want a dash, the label, the unit and an empty bar", bar, bar.Bar)
	}
	if count := placeholderField(widgets.Field{Label: "widget.immich.photos", Unit: widgets.Count}, "en"); count.Bar != nil {
		t.Errorf("count field: %+v, want no bar", count)
	}
}

func TestLoneTiles(t *testing.T) {
	tiles := func(kinds string) []config.Tile {
		var ts []config.Tile
		for i, k := range kinds {
			tile := config.Tile{Name: string(rune('a' + i))}
			if k == 'W' {
				tile.Widget = &config.Widget{Type: "immich"}
			}
			ts = append(ts, tile)
		}
		return ts
	}
	hasWidget := func(t config.Tile) bool { return t.Widget != nil }
	for _, tc := range []struct {
		kinds string
		want  []bool
	}{
		{"P", []bool{true}},
		{"PP", []bool{false, false}},
		{"WPW", []bool{false, true, false}},
		{"PPPW", []bool{false, false, true, false}},
		{"PWPPP", []bool{true, false, false, false, true}},
	} {
		got := loneTiles(tiles(tc.kinds), hasWidget)
		if len(got) != len(tc.want) {
			t.Fatalf("%s: %v, want %v", tc.kinds, got, tc.want)
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("%s: %v, want %v", tc.kinds, got, tc.want)
				break
			}
		}
	}
}

func TestFormatFieldWithTotal(t *testing.T) {
	for _, tc := range []struct {
		value, total float64
		text, unit   string
	}{
		{9, 10, "9", "/10"},
		{9, 12_345, "9", "/12\u00a0tys."},
		{12_000, 12_345, "12", "\u00a0tys./12\u00a0tys."}, // the value keeps its own scale
	} {
		got := formatField(widgets.Field{Label: "widget.proxmox.guests", Value: tc.value, Total: tc.total, Unit: widgets.Count}, time.Time{}, "pl")
		if got.Value != tc.text || got.Unit != tc.unit || got.Label != "maszyny" {
			t.Errorf("%v of %v: %+v, want %s %s maszyny", tc.value, tc.total, got, tc.text, tc.unit)
		}
	}
}

// The period's number and unit never break apart: a no-break space joins them.
func TestFormatFieldWithLabelArg(t *testing.T) {
	for _, tc := range []struct{ key, arg, locale, label string }{
		{"widget.adguard.queries_hours", "24", "pl", "zapytania, 24\u00a0h"},
		{"widget.adguard.queries_hours", "24", "en", "queries, 24\u00a0h"},
		{"widget.adguard.queries_days", "7", "pl", "zapytania, 7\u00a0dni"},
		{"widget.adguard.queries_days", "30", "en", "queries, 30\u00a0days"},
		{"widget.adguard.queries", "", "pl", "zapytania"}, // the placeholder, before the period is known
	} {
		if got := formatField(widgets.Field{Label: tc.key, LabelArg: tc.arg, Unit: widgets.Count}, time.Time{}, tc.locale).Label; got != tc.label {
			t.Errorf("%s %s %s: %q, want %q", tc.key, tc.arg, tc.locale, got, tc.label)
		}
	}
	if got := formatField(widgets.Field{Label: "widget.adguard.time", Value: 4.358, Unit: widgets.Ms}, time.Time{}, "en"); got.Value != "4.4" || got.Unit != "ms" {
		t.Errorf("milliseconds: %+v", got)
	}
}
