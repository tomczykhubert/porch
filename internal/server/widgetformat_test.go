package server

import (
	"testing"
	"time"

	"github.com/tomczykhubert/porch/internal/config"
	"github.com/tomczykhubert/porch/internal/live"
	"github.com/tomczykhubert/porch/internal/widgets"
)

func TestFormatNumber(t *testing.T) {
	for _, tc := range []struct {
		value  float64
		unit   widgets.Unit
		pl, en string
	}{
		{3527, widgets.Count, "3527", "3527"},
		{193, widgets.Count, "193", "193"},
		{48213, widgets.Count, "48,2 tys.", "48.2K"},
		{283660, widgets.Count, "283,7 tys.", "283.7K"},
		{1234567, widgets.Count, "1,2 mln", "1.2M"},
		{999_960, widgets.Count, "1,0 mln", "1.0M"}, // rounds up to a million, not "1000,0 tys."
		{9_999.6, widgets.Count, "10,0 tys.", "10.0K"},
		{9.96, widgets.Percent, "10", "10"}, // rounds up to 10, so no decimal
		{2.4, widgets.Percent, "2,4", "2.4"},
		{12.05, widgets.Percent, "12", "12"},
		{96.1, widgets.Percent, "96", "96"},
		{4.358, widgets.Ms, "4,4", "4.4"},
	} {
		if got := formatNumber(tc.value, tc.unit, "pl"); got != tc.pl {
			t.Errorf("pl %v %s: %q, want %q", tc.value, tc.unit, got, tc.pl)
		}
		if got := formatNumber(tc.value, tc.unit, "en"); got != tc.en {
			t.Errorf("en %v %s: %q, want %q", tc.value, tc.unit, got, tc.en)
		}
	}
}

func TestFormatFieldTranslatesAndMarks(t *testing.T) {
	f := widgets.Field{Label: "widget.immich.disk", Value: 96.1, Unit: widgets.Percent, Bar: true,
		Warn: true, WarnWords: "widget.immich.disk_warn"}
	got := formatField(f, "pl")
	if got.Label != "dysk" || got.Value != "96" || got.Unit != "%" || got.Bar == nil || *got.Bar != 0.961 ||
		!got.Warn || got.WarnText != "prawie pełny" {
		t.Errorf("got %+v (bar %v)", got, got.Bar)
	}
	if got := formatField(widgets.Field{Label: "widget.immich.photos", Value: 3527, Unit: widgets.Count}, "en"); got.Label != "photos" ||
		got.Value != "3527" || got.Unit != "" || got.Bar != nil || got.Warn {
		t.Errorf("count: %+v", got)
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
		if got := widgetState(tc.entry, now); got != tc.want {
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
		unit         string
	}{
		{9, 10, "/10"},
		{9, 12_345, "/12,3 tys."},
	} {
		got := formatField(widgets.Field{Label: "widget.proxmox.guests", Value: tc.value, Total: tc.total, Unit: widgets.Count}, "pl")
		if got.Value != "9" || got.Unit != tc.unit || got.Label != "maszyny" {
			t.Errorf("%v of %v: %+v, want 9 %s maszyny", tc.value, tc.total, got, tc.unit)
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
		if got := formatField(widgets.Field{Label: tc.key, LabelArg: tc.arg, Unit: widgets.Count}, tc.locale).Label; got != tc.label {
			t.Errorf("%s %s %s: %q, want %q", tc.key, tc.arg, tc.locale, got, tc.label)
		}
	}
	if got := formatField(widgets.Field{Label: "widget.adguard.time", Value: 4.358, Unit: widgets.Ms}, "en"); got.Value != "4.4" || got.Unit != "ms" {
		t.Errorf("milliseconds: %+v", got)
	}
}
