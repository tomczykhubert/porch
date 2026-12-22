package server

import (
	"bytes"
	"cmp"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tomczykhubert/porch/internal/api"
	"github.com/tomczykhubert/porch/internal/config"
)

const paperlessKey = "paperless-key"

// fakePaperless answers Paperless-ngx's statistics for a user who sees no inbox tag: the inbox
// count is null.
func fakePaperless(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Header.Get("Authorization") != "Token "+paperlessKey || r.URL.Path != "/api/statistics/" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"documents_total":1450,"documents_inbox":null,"character_count":8800000,` +
			`"tag_count":38,"correspondent_count":61,"document_type_count":14,"storage_path_count":3}`))
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

// paperlessConfig is the immich config of widgetConfig with a Paperless-ngx widget instead, which
// shows its defaults (documents, correspondents, tags): its menu has four more figures.
func paperlessConfig(url string, adminOnly bool) string {
	return strings.Replace(widgetConfig(url, adminOnly),
		"type: immich\n              url: \""+url+"\"\n              api_key: { env: IMMICH_KEY }",
		"type: paperless\n              url: \""+url+"\"\n              api_key: { env: PAPERLESS_KEY }", 1)
}

func askMenu(t *testing.T, srv *httptest.Server, key, user, groups string) (int, map[string]api.Widget) {
	t.Helper()
	return askWidgetByKey(t, srv, key+"&menu=1", user, groups)
}

func labelsOf(fields []api.WidgetField) []string {
	var out []string
	for _, f := range fields {
		out = append(out, f.Label)
	}
	return out
}

// The tile's figures stay strict and its own; only menu=1 answers the rest, where a figure the app
// can't answer is left out.
func TestMenuAnswersTheRestOfTheMenuAloneWithoutAFigureTheAppCannotAnswer(t *testing.T) {
	app, _ := fakePaperless(t)
	for _, page := range []bool{true, false} {
		src := paperlessConfig(app.URL, false)
		if !page {
			src = offPage(src)
		}
		srv, w := widgetServer(t, src, map[string]string{"PAPERLESS_KEY": paperlessKey}, nil, &bytes.Buffer{})
		key := firstWidgetKey(t, src)
		askMenu(t, srv, key, "alice", "admins")
		w.menus.Settle()
		code, answer := askMenu(t, srv, key, "alice", "admins")
		want := "znaki typy ścieżki" // characters, document types, storage paths; no inbox
		if got := answer[key]; code != http.StatusOK || len(answer) != 1 || got.State != "ok" || strings.Join(labelsOf(got.Fields), " ") != want {
			t.Errorf("on the page %v: menu=1: %d %+v, want %q", page, code, answer, want)
		}
		_, tile := askWidgetByKey(t, srv, key, "alice", "admins")
		w.store.Settle()
		_, tile = askWidgetByKey(t, srv, key, "alice", "admins")
		if got := labelsOf(tile[key].Fields); strings.Join(got, " ") != "dokumenty nadawcy tagi" {
			t.Errorf("on the page %v: the tile's figures %v, want its own three", page, got)
		}
		if body := askAs(t, srv, "/", "alice", "admins"); strings.Contains(body, "8,8") || strings.Contains(body, ">14<") {
			t.Errorf("on the page %v: the page carries a figure of the menu", page)
		}
	}
}

func TestMenuKeepsItsFiguresLongerThanTheTile(t *testing.T) {
	app, hits := fakePaperless(t)
	src := paperlessConfig(app.URL, false)
	srv, w := widgetServer(t, src, map[string]string{"PAPERLESS_KEY": paperlessKey}, nil, &bytes.Buffer{})
	key := firstWidgetKey(t, src)
	now := time.Unix(1_000_000, 0)
	w.store.Now = func() time.Time { return now }
	w.menus.Now = func() time.Time { return now }
	askMenu(t, srv, key, "alice", "admins")
	w.menus.Settle()
	now = now.Add(widgetTTL)
	if _, answer := askMenu(t, srv, key, "alice", "admins"); answer[key].State != "ok" || hits.Load() != 1 {
		t.Errorf("a tile's TTL after the fetch: %+v after %d requests, want the same figures", answer, hits.Load())
	}
	now = now.Add(menuTTL - widgetTTL)
	askMenu(t, srv, key, "alice", "admins")
	w.menus.Settle()
	if hits.Load() != 2 {
		t.Errorf("the menu's TTL after the fetch: %d requests, want a second", hits.Load())
	}
}

// The menu is asked for by the widget's key, so the key's rules hold: another audience's key is not
// found. Nor is a widget whose tile shows its whole menu, or that has none.
func TestMenuFollowsAudiences(t *testing.T) {
	app, _ := fakePaperless(t)
	immich, _ := fakeImmich(t, false)
	forAdmins := paperlessConfig(app.URL, true)
	figuresForAdmins := strings.Replace(paperlessConfig(app.URL, false),
		"api_key: { env: PAPERLESS_KEY }\n", "api_key: { env: PAPERLESS_KEY }\n              audiences: [admin]\n", 1)
	wholeMenu := strings.Replace(paperlessConfig(app.URL, false),
		"type: paperless\n              url: \""+app.URL+"\"\n              api_key: { env: PAPERLESS_KEY }",
		"type: alertmanager\n              url: \""+app.URL+"\"\n              fields: [active, silenced, inhibited]", 1)
	for _, tc := range []struct {
		name, cfg, user, groups string
		key                     string // "" for the widget's own
		want                    int
	}{
		{"an admin asks for a tile for admins", forAdmins, "alice", "admins", "", http.StatusOK},
		{"another audience asks for a tile for admins", forAdmins, "bob", "users", "", http.StatusNotFound},
		{"another audience asks for figures for admins", figuresForAdmins, "bob", "users", "", http.StatusNotFound},
		{"an off-page tile for admins, by another audience", offPage(forAdmins), "bob", "users", "", http.StatusNotFound},
		{"a key no widget has", forAdmins, "alice", "admins", "0123456789ab", http.StatusNotFound},
		{"a widget whose figures are fixed", widgetConfig(immich.URL, false), "alice", "admins", "", http.StatusNotFound},
		{"a widget whose tile shows its whole menu", wholeMenu, "alice", "admins", "", http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv, _ := widgetServer(t, tc.cfg, map[string]string{"PAPERLESS_KEY": paperlessKey, "IMMICH_KEY": immichKey}, nil, &bytes.Buffer{})
			key := cmp.Or(tc.key, firstWidgetKey(t, tc.cfg))
			if code, answer := askMenu(t, srv, key, tc.user, tc.groups); code != tc.want {
				t.Errorf("menu=1: %d %v, want %d", code, answer, tc.want)
			}
		})
	}
}

func TestMenuOfAPersonalWidgetReachesItsPersonAlone(t *testing.T) {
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
		if code, _ := askMenu(t, srv, keys[user], user, ""); code != http.StatusOK {
			t.Errorf("%s asks for their own menu: %d, want 200", user, code)
		}
		if code, answer := askMenu(t, srv, keys[other], user, ""); code != http.StatusNotFound {
			t.Errorf("%s asks for %s's menu: %d %v, want 404", user, other, code, answer)
		}
	}
}

func TestSearchItemMarksAWidgetWithMoreFigures(t *testing.T) {
	app, _ := fakePaperless(t)
	immich, _ := fakeImmich(t, false)
	for _, tc := range []struct {
		name, cfg string
		want      bool
	}{
		{"a widget with more figures than its tile", paperlessConfig(app.URL, false), true},
		{"a widget off the page with more figures", offPage(paperlessConfig(app.URL, false)), true},
		{"a widget whose figures are fixed", widgetConfig(immich.URL, false), false},
	} {
		srv, _ := widgetServer(t, tc.cfg, map[string]string{"PAPERLESS_KEY": paperlessKey, "IMMICH_KEY": immichKey}, nil, &bytes.Buffer{})
		if item := bootData(t, askAs(t, srv, "/", "alice", "admins")).Search[0]; item.WidgetMore != tc.want {
			t.Errorf("%s: widgetMore %v, want %v", tc.name, item.WidgetMore, tc.want)
		}
	}
}
