package server

import (
	"bytes"
	"cmp"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/tomczykhubert/porch/internal/api"
	"github.com/tomczykhubert/porch/internal/config"
	"github.com/tomczykhubert/porch/internal/status"
)

// offPage keeps the first tile of a widget config off the page.
func offPage(cfg string) string {
	return strings.Replace(cfg, "monitor: false", "monitor: false\n            page: false", 1)
}

// firstWidgetKey is the key of the widget on the first tile of the first group.
func firstWidgetKey(t *testing.T, src string) string {
	t.Helper()
	cfg := mustConfig(t, src)
	tab, g := cfg.Tabs[0], cfg.Tabs[0].Groups[0]
	return widgetKey(cfg, tab.Name, g.Name, g.Tiles[0])
}

// askWidgetByKey asks for the one widget of a key, as the preview pane does for an app off the page.
func askWidgetByKey(t *testing.T, srv *httptest.Server, key, user, groups string) (int, map[string]api.Widget) {
	t.Helper()
	req, _ := http.NewRequest("GET", srv.URL+"/api/widgets?key="+key, nil)
	req.Header.Set("Remote-User", user)
	req.Header.Set("Remote-Groups", groups)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if cc := res.Header.Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control %q, want no-store", cc)
	}
	var out map[string]api.Widget
	if res.StatusCode == http.StatusOK {
		if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
			t.Fatalf("/api/widgets?key=: %v", err)
		}
	}
	return res.StatusCode, out
}

// Nobody sees a widget off the page on the page, so only the preview pane's ask fetches it.
func TestWidgetOffThePageIsFetchedOnlyWhenAskedForByItsKey(t *testing.T) {
	immich, hits := fakeImmich(t, false)
	src := offPage(widgetConfig(immich.URL, false))
	srv, w := widgetServer(t, src, map[string]string{"IMMICH_KEY": immichKey}, nil, &bytes.Buffer{})
	if got := askWidgets(t, srv); len(got) != 0 || hits.Load() != 0 {
		t.Fatalf("/api/widgets: %v and %d requests to the app, want neither", got, hits.Load())
	}
	key := firstWidgetKey(t, src)
	askWidgetByKey(t, srv, key, "alice", "admins")
	w.store.Settle()
	code, answer := askWidgetByKey(t, srv, key, "alice", "admins")
	if got := answer[key]; code != http.StatusOK || len(answer) != 1 || got.State != "ok" || len(got.Fields) == 0 {
		t.Errorf("/api/widgets?key=: %d %+v, want this widget's figures alone", code, answer)
	}
}

// The key names a widget only among those the viewer may see: another audience's widget, whether
// the audiences are the tile's or only the widget's, is not found, as is a key no widget has.
func TestWidgetAskedForByItsKeyFollowsAudiences(t *testing.T) {
	immich, _ := fakeImmich(t, false)
	forAdmins := offPage(widgetConfig(immich.URL, true))
	figuresForAdmins := offPage(strings.Replace(widgetConfig(immich.URL, false),
		"api_key: { env: IMMICH_KEY }\n", "api_key: { env: IMMICH_KEY }\n              audiences: [admin]\n", 1))
	for _, tc := range []struct {
		name, cfg, user, groups string
		key                     string // "" for the widget's own
		want                    int
	}{
		{"an admin asks for a tile for admins", forAdmins, "alice", "admins", "", http.StatusOK},
		{"another audience asks for a tile for admins", forAdmins, "bob", "users", "", http.StatusNotFound},
		{"another audience asks for figures for admins", figuresForAdmins, "bob", "users", "", http.StatusNotFound},
		{"an admin asks for a key no widget has", forAdmins, "alice", "admins", "0123456789ab", http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv, _ := widgetServer(t, tc.cfg, map[string]string{"IMMICH_KEY": immichKey}, nil, &bytes.Buffer{})
			key := cmp.Or(tc.key, firstWidgetKey(t, tc.cfg))
			if code, answer := askWidgetByKey(t, srv, key, tc.user, tc.groups); code != tc.want {
				t.Errorf("/api/widgets?key=: %d %v, want %d", code, answer, tc.want)
			}
		})
	}
}

func TestPersonalWidgetAskedForByItsKeyReachesItsPersonAlone(t *testing.T) {
	app := fakeSparkyFitness(t)
	cfg := personalConfig(t, app.URL, fitnessTile("alice", "{ env: FIT_ALICE }"), fitnessTile("bob", "{ env: FIT_BOB }"))
	srv := personalServer(t, config.NewStore(cfg), map[string]string{"FIT_ALICE": "alice-key", "FIT_BOB": "bob-key"}, &sync.Mutex{}, nil)
	keys := map[string]string{}
	for _, user := range []string{"alice", "bob"} {
		for key := range askWidgetsAs(t, srv, user, "") {
			keys[user] = key
		}
	}
	for user, other := range map[string]string{"alice": "bob", "bob": "alice"} {
		if code, _ := askWidgetByKey(t, srv, keys[user], user, ""); code != http.StatusOK {
			t.Errorf("%s asks for their own widget: %d, want 200", user, code)
		}
		if code, answer := askWidgetByKey(t, srv, keys[other], user, ""); code != http.StatusNotFound {
			t.Errorf("%s asks for %s's widget: %d %v, want 404", user, other, code, answer)
		}
	}
}

// The preview pane keeps its shape for an app off the page: the search item carries the widget's
// last known labels, and never its figures, even while the server holds fresh ones.
func TestSearchItemOfAWidgetOffThePageCarriesItsLabelsAlone(t *testing.T) {
	immich, _ := fakeImmich(t, false)
	src := offPage(widgetConfig(immich.URL, false))
	srv, w := widgetServer(t, src, map[string]string{"IMMICH_KEY": immichKey}, nil, &bytes.Buffer{})
	key := firstWidgetKey(t, src)
	askWidgetByKey(t, srv, key, "alice", "admins")
	w.store.Settle()
	if _, answer := askWidgetByKey(t, srv, key, "alice", "admins"); answer[key].State != "ok" {
		t.Fatalf("/api/widgets?key=: %+v, want the figures", answer)
	}

	page := askAs(t, srv, "/", "alice", "admins")
	var labels []string
	for _, f := range bootData(t, page).Search[0].WidgetPlaceholder {
		labels = append(labels, f.Label)
		if f.Value != "–" {
			t.Errorf("the search item carries the figure %q", f.Value)
		}
	}
	if !slices.Contains(labels, "zdjęcia") {
		t.Errorf("the search item's labels %v lack zdjęcia", labels)
	}
	// The widget key hashes the stand-in's address, whose port changes, so it can hold "193".
	page = strings.ReplaceAll(page, key, "")
	for _, figure := range []string{"3527", "193"} {
		if strings.Contains(page, figure) {
			t.Errorf("the page carries the figure %s", figure)
		}
	}
}

func TestSearchItemOfAWidgetOnThePageCarriesNoPlaceholder(t *testing.T) {
	immich, _ := fakeImmich(t, false)
	srv, _ := widgetServer(t, widgetConfig(immich.URL, false), map[string]string{"IMMICH_KEY": immichKey}, nil, &bytes.Buffer{})
	if item := bootData(t, askAs(t, srv, "/", "alice", "admins")).Search[0]; item.WidgetKey == "" || item.WidgetPlaceholder != nil {
		t.Errorf("search item %+v, want the widget key alone: the pane copies the tile", item)
	}
}

// The preview pane draws the status of an app off the page with the page's glyphs.
func TestPageHasTheStatusGlyphsWhenOnlyATileOffThePageIsMonitored(t *testing.T) {
	const src = "version: 1\ntabs:\n  - name: Home\n    groups:\n      - tiles:\n          - { name: A, url: \"https://a.example.com\", monitor: false }\n          - { name: B, url: \"https://b.example.com\", page: false }\n"
	srv := httptest.NewServer(New(Options{Config: config.NewStore(mustConfig(t, src)), Status: status.New(), Assets: fakeBuild()}))
	t.Cleanup(srv.Close)
	if page := askAs(t, srv, "/", "", ""); !strings.Contains(page, `id="status-up"`) {
		t.Error("the page lacks the status glyphs")
	}
}

// The preview pane shows a hidden app's last known status at once, as the page shows a tile's;
// a tile on the page carries it in its own markup.
func TestSearchItemOfATileOffThePageCarriesItsLastKnownStatus(t *testing.T) {
	const src = "version: 1\ntabs:\n  - name: Home\n    groups:\n      - tiles:\n          - { name: A, url: \"https://a.example.com\" }\n          - { name: B, url: \"https://b.example.com\", page: false }\n"
	states := map[string]status.State{"https://a.example.com": status.Down, "https://b.example.com": status.Down}
	v := newPageView(mustConfig(t, src), "v1", func(string) string { return "" }, states, nil)
	got := map[string]string{}
	for _, it := range v.Boot.Search {
		got[it.Name] = it.Status
	}
	if want := map[string]string{"A": "", "B": "down"}; !maps.Equal(got, want) {
		t.Errorf("statuses of the search items: %v, want %v", got, want)
	}
}
