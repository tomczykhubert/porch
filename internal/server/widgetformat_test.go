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
	for _, tc := range []struct {
		name  string
		entry live.Entry[[]widgets.Field]
		want  string
	}{
		{"no value yet, first fetch running", live.Entry[[]widgets.Field]{}, "pending"},
		{"a good value", live.Entry[[]widgets.Field]{Has: true, At: at(time.Hour)}, "ok"},
		{"failed, last good value 4 min old", live.Entry[[]widgets.Field]{Has: true, At: at(4 * time.Minute), Failed: true}, "ok"},
		{"failed, last good value 6 min old", live.Entry[[]widgets.Field]{Has: true, At: at(6 * time.Minute), Failed: true}, "unavailable"},
		{"failed, never a good value", live.Entry[[]widgets.Field]{Failed: true}, "unavailable"},
	} {
		if got := widgetState(tc.entry, now); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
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

func TestWidgetKeyDependsOnSecretReferences(t *testing.T) {
	tile := func(env string) config.Tile {
		return config.Tile{Name: "Photos", Widget: &config.Widget{Type: "immich", Immich: &config.ImmichWidget{
			Type: "immich", URL: "http://immich:2283", APIKey: config.Secret{Env: env}}}}
	}
	a, again, other := widgetKey("Home", "Media", tile("KEY_A")), widgetKey("Home", "Media", tile("KEY_A")), widgetKey("Home", "Media", tile("KEY_B"))
	if a != again || a == other || len(a) != 12 {
		t.Errorf("keys %q %q %q: want the same for the same tile, different for another secret, 12 hex", a, again, other)
	}
}
