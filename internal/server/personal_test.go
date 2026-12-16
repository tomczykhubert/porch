package server

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/tomczykhubert/porch/internal/config"
)

// fakeSparkyFitness answers each person's key with their own day: alice ate 1240 kcal, bob nothing.
func fakeSparkyFitness(t *testing.T) *httptest.Server {
	t.Helper()
	eaten := map[string]int{"alice-key": 1240, "bob-key": 0}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n, ok := eaten[r.Header.Get("X-Api-Key")]
		if !ok || r.URL.Path != "/api/dashboard/stats" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = fmt.Fprintf(w, `{"eaten":%d,"remaining":%d,"progress":%d}`, n, 2000-n, n*100/2000)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// personalConfig is a config with audiences of the users alice and bob, and the SparkyFitness tiles
// given, at the fake's address in place of URL.
func personalConfig(t *testing.T, url string, tiles ...string) *config.Config {
	t.Helper()
	return mustConfig(t, `version: 1
auth:
  mode: forward
  headers: { user: Remote-User }
  trusted_proxies: [127.0.0.1]
audiences:
  alice: { users: [alice] }
  bob: { users: [bob] }
tabs:
  - name: Home
    groups:
      - name: Health
        tiles:
`+strings.ReplaceAll(strings.Join(tiles, ""), "URL", url))
}

// fitnessTile is a personal SparkyFitness tile for the audience who, its key read from key.
func fitnessTile(who, key string) string {
	return "          - { name: Fitness, url: \"https://fitness.example.com\", monitor: false, audiences: [" + who + "],\n" +
		"              widget: { type: sparkyfitness, url: \"URL\", api_key: " + key + " } }\n"
}

// personalServer serves the config in store with widgets whose secret files are files, read at
// every fetch under mu.
func personalServer(t *testing.T, store *config.Store, env map[string]string, mu *sync.Mutex, files map[string]string) *httptest.Server {
	t.Helper()
	secrets := config.SecretSource{
		LookupEnv: func(k string) (string, bool) { v, ok := env[k]; return v, ok },
		ReadFile: func(path string) ([]byte, error) {
			mu.Lock()
			defer mu.Unlock()
			if v, ok := files[path]; ok {
				return []byte(v), nil
			}
			return nil, io.EOF
		},
	}
	srv := httptest.NewServer(New(Options{
		Config:  store,
		Assets:  fakeBuild(),
		Widgets: NewWidgets(secrets, slog.New(slog.NewTextHandler(io.Discard, nil))),
	}))
	t.Cleanup(srv.Close)
	return srv
}

// Each person gets their own tile's figures and no other: neither the other's figures, nor the
// other's widget key, in /api/widgets or in the page.
func TestPersonalTilesReachTheirPersonAlone(t *testing.T) {
	app := fakeSparkyFitness(t)
	cfg := personalConfig(t, app.URL, fitnessTile("alice", "{ env: FIT_ALICE }"), fitnessTile("bob", "{ env: FIT_BOB }"))
	srv := personalServer(t, config.NewStore(cfg), map[string]string{"FIT_ALICE": "alice-key", "FIT_BOB": "bob-key"}, &sync.Mutex{}, nil)
	keys := map[string]string{}
	for _, tc := range []struct{ user, eaten string }{{"alice", "1240"}, {"bob", "0"}} {
		answer := askWidgetsAs(t, srv, tc.user, "")
		w := onlyWidget(t, answer)
		if len(w.Fields) == 0 || w.Fields[0].Value != tc.eaten {
			t.Errorf("%s's figures: %+v, want eaten %s", tc.user, w.Fields, tc.eaten)
		}
		for key := range answer {
			keys[tc.user] = key
		}
	}
	if keys["alice"] == keys["bob"] {
		t.Fatalf("alice and bob share the widget key %q", keys["alice"])
	}
	for user, other := range map[string]string{"alice": "bob", "bob": "alice"} {
		if page := askAs(t, srv, "/", user, ""); strings.Contains(page, keys[other]) || !strings.Contains(page, keys[user]) {
			t.Errorf("%s's page: holds %s's key %v, own key %v", user, other, strings.Contains(page, keys[other]), strings.Contains(page, keys[user]))
		}
	}
}

// A reload that gives a personal tile to another person, its secret file now holding their key,
// never shows them the figures of the first person that the server still keeps: the person is part
// of the widget's key.
func TestPersonalTileGivenToAnotherPersonNeverShowsTheFirstPersonsFigures(t *testing.T) {
	app := fakeSparkyFitness(t)
	var mu sync.Mutex
	files := map[string]string{"/run/secrets/fitness": "alice-key"}
	store := config.NewStore(personalConfig(t, app.URL, fitnessTile("alice", "{ file: /run/secrets/fitness }")))
	srv := personalServer(t, store, nil, &mu, files)
	if w := onlyWidget(t, askWidgetsAs(t, srv, "alice", "")); len(w.Fields) == 0 || w.Fields[0].Value != "1240" {
		t.Fatalf("alice's figures: %+v, want eaten 1240", w.Fields)
	}

	mu.Lock()
	files["/run/secrets/fitness"] = "bob-key"
	mu.Unlock()
	store.Set(personalConfig(t, app.URL, fitnessTile("bob", "{ file: /run/secrets/fitness }")))
	if w := onlyWidget(t, askWidgetsAs(t, srv, "bob", "")); len(w.Fields) == 0 || w.Fields[0].Value != "0" {
		t.Errorf("bob's figures after the reload: %+v, want his own (eaten 0), never alice's", w.Fields)
	}
}

// The person is part of a personal tile's key, so a tile that changes hands is a new widget; any
// other tile's key leaves who sees it out, its audience of users included.
func TestWidgetKeyDependsOnThePersonOfAPersonalTileAlone(t *testing.T) {
	key := func(cfg *config.Config) string {
		tile := cfg.Tabs[0].Groups[0].Tiles[0]
		return widgetKey(cfg, "Home", "Health", tile)
	}
	personal := func(user string) *config.Config {
		return personalConfig(t, "http://sparky", strings.Replace(fitnessTile("alice", "{ env: K }"), "[alice]", "["+user+"]", 1))
	}
	if alice, bob := key(personal("alice")), key(personal("bob")); alice == bob {
		t.Errorf("alice's and bob's personal tile share the key %q", alice)
	}
	plain := func(user string) *config.Config {
		return personalConfig(t, "http://seerr", "          - { name: Fitness, url: \"https://fitness.example.com\", audiences: ["+user+"],\n"+
			"              widget: { type: seerr, url: \"URL\", api_key: { env: K } } }\n")
	}
	if alice, bob := key(plain("alice")), key(plain("bob")); alice != bob {
		t.Errorf("a tile that is not personal: keys %q and %q for alice and bob, want one", alice, bob)
	}
}
