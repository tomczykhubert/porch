package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tomczykhubert/porch/internal/api"
	"github.com/tomczykhubert/porch/internal/config"
	"github.com/tomczykhubert/porch/internal/status"
	"github.com/tomczykhubert/porch/internal/widgets"
)

const immichKey = "s3cret-immich-key"

// fakeImmich answers like a small Immich library; with refuse it answers 401 with a body that
// echoes the key it was sent. hits counts the requests that reached it.
func fakeImmich(t *testing.T, refuse bool) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	srv := httptest.NewServer(immichHandler(&hits, refuse))
	t.Cleanup(srv.Close)
	return srv, &hits
}

// immichHandler answers like a small Immich library, counting requests in hits.
func immichHandler(hits *atomic.Int32, refuse bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if refuse || r.Header.Get("x-api-key") != immichKey {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"message":"Invalid API key `+r.Header.Get("x-api-key")+`"}`)
			return
		}
		switch r.URL.Path {
		case "/api/server/statistics":
			_, _ = io.WriteString(w, `{"photos":3527,"videos":193}`)
		case "/api/server/storage":
			_, _ = io.WriteString(w, `{"diskUsagePercentage":12.05}`)
		}
	}
}

// widgetConfig is a config with one Immich widget on a tile; admin only restricts the tile to
// the admin audience.
func widgetConfig(immichURL string, adminOnly bool) string {
	audiences := ""
	if adminOnly {
		audiences = "\n            audiences: [admin]"
	}
	return `version: 1
locale: pl
auth:
  mode: forward
  headers: { user: Remote-User, groups: Remote-Groups }
  trusted_proxies: [127.0.0.1]
audiences:
  admin:
    groups: [admins]
tabs:
  - name: Home
    groups:
      - name: Media
        tiles:
          - name: Photos
            url: https://photos.example.com
            monitor: false` + audiences + `
            widget:
              type: immich
              url: "` + immichURL + `"
              api_key: { env: IMMICH_KEY }
`
}

// widgetServer serves cfgSrc with widgets whose secrets come from env and files; the log goes to
// logs.
func widgetServer(t *testing.T, cfgSrc string, env map[string]string, files map[string][]byte, logs *bytes.Buffer) (*httptest.Server, *Widgets) {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(logs, nil))
	src := config.SecretSource{
		LookupEnv: func(k string) (string, bool) { v, ok := env[k]; return v, ok },
		ReadFile: func(path string) ([]byte, error) {
			if b, ok := files[path]; ok {
				return b, nil
			}
			return nil, io.EOF
		},
	}
	w := NewWidgets(src, logger)
	srv := httptest.NewServer(New(Options{Config: config.NewStore(mustConfig(t, cfgSrc)), Assets: fakeBuild(), Widgets: w, Logger: logger}))
	t.Cleanup(srv.Close)
	return srv, w
}

func askAs(t *testing.T, srv *httptest.Server, path, user, groups string) string {
	t.Helper()
	req, _ := http.NewRequest("GET", srv.URL+path, nil)
	req.Header.Set("Remote-User", user)
	req.Header.Set("Remote-Groups", groups)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return string(b)
}

func TestPageNeverCarriesFigures(t *testing.T) {
	immich, _ := fakeImmich(t, false)
	srv, w := widgetServer(t, widgetConfig(immich.URL, false), map[string]string{"IMMICH_KEY": immichKey}, nil, &bytes.Buffer{})
	askWidgets(t, srv)
	w.store.Settle()
	if got := onlyWidget(t, askWidgets(t, srv)); got.State != "ok" {
		t.Fatalf("/api/widgets: %+v, want the figures", got)
	}

	// The server holds fresh figures, yet the page, which the Service Worker keeps, has none.
	page := askAs(t, srv, "/", "alice", "admins")
	for _, want := range []string{`data-widget-state="pending"`, `aria-busy="true"`, `class="widget-value">–<`, "zdjęcia", "--bar: 0.00%", "<noscript>"} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %s", want)
		}
	}
	for _, figure := range []string{">3527<", ">193<", ">12<"} {
		if strings.Contains(page, figure) {
			t.Errorf("page carries the figure %s", figure)
		}
	}
	if strings.Contains(page[strings.Index(page, "porch-boot"):], `"widgets"`) {
		t.Error("the boot data carries the widgets")
	}
}

func TestPageStartsNoWidgetFetch(t *testing.T) {
	immich, hits := fakeImmich(t, false)
	srv, w := widgetServer(t, widgetConfig(immich.URL, false), map[string]string{"IMMICH_KEY": immichKey}, nil, &bytes.Buffer{})
	askAs(t, srv, "/", "alice", "admins")
	w.store.Settle()
	if hits.Load() != 0 {
		t.Errorf("the page alone asked the app %d times; only /api/widgets fetches", hits.Load())
	}
}

// AdGuard's label names its stats period, known only from a fetch: the page uses the last one
// known, so the label does not change when the figures arrive.
func TestPageShowsTheLastKnownLabels(t *testing.T) {
	srv, w := widgetServer(t, adguardConfig(fakeAdGuard(t).URL), nil, nil, &bytes.Buffer{})
	if page := askAs(t, srv, "/", "alice", "admins"); !strings.Contains(page, `class="widget-label">zapytania<`) {
		t.Errorf("before any fetch: want the label without a period")
	}
	askWidgets(t, srv)
	w.store.Settle()
	page := askAs(t, srv, "/", "alice", "admins")
	if !strings.Contains(page, "zapytania, 24\u00a0h") {
		t.Errorf("after a fetch: want the last known period in the label")
	}
	if strings.Contains(page, "1000") || strings.Contains(page, "5,0") {
		t.Errorf("the page carries AdGuard's figures")
	}
}

// askWidgets answers /api/widgets for alice, an admin, as the client reads it.
func askWidgets(t *testing.T, srv *httptest.Server) map[string]api.Widget {
	t.Helper()
	return askWidgetsAs(t, srv, "alice", "admins")
}

// askWidgetsAs answers /api/widgets for user in groups, as the client reads it.
func askWidgetsAs(t *testing.T, srv *httptest.Server, user, groups string) map[string]api.Widget {
	t.Helper()
	var out map[string]api.Widget
	if err := json.Unmarshal([]byte(askAs(t, srv, "/api/widgets", user, groups)), &out); err != nil {
		t.Fatalf("/api/widgets: %v", err)
	}
	return out
}

// onlyWidget is the one widget of an answer.
func onlyWidget(t *testing.T, answer map[string]api.Widget) api.Widget {
	t.Helper()
	if len(answer) != 1 {
		t.Fatalf("answer %+v, want one widget", answer)
	}
	for _, w := range answer {
		return w
	}
	return api.Widget{}
}

func TestWidgetsAnswerFiguresOnlyWhileFresh(t *testing.T) {
	immich, hits, hold := heldImmich(t)
	srv, w := widgetServer(t, widgetConfig(immich.URL, false), map[string]string{"IMMICH_KEY": immichKey}, nil, &bytes.Buffer{})
	w.wait = 10 * time.Millisecond
	now := time.Unix(1_000_000, 0)
	w.store.Now = func() time.Time { return now }

	hold.Lock()
	if got := onlyWidget(t, askWidgets(t, srv)); got.State != "pending" || got.Fields != nil {
		t.Errorf("before the first fetch: %+v, want pending without fields", got)
	}
	hold.Unlock()
	w.store.Settle()
	if got := onlyWidget(t, askWidgets(t, srv)); got.State != "ok" || got.Fields[0].Value != "3527" {
		t.Errorf("fresh: %+v, want the figures", got)
	}
	now = now.Add(widgetTTL)
	hold.Lock()
	if got := onlyWidget(t, askWidgets(t, srv)); got.State != "pending" || got.Fields != nil {
		t.Errorf("as old as the TTL: %+v, want pending, not the old figures", got)
	}
	hold.Unlock()
	w.store.Settle()
	if got := onlyWidget(t, askWidgets(t, srv)); got.State != "ok" || hits.Load() != 4 {
		t.Errorf("after the refresh: %+v with %d requests to the app, want fresh figures from 4", got, hits.Load())
	}
}

// The server gives the fetch it starts a moment, so an app that answers quickly has its figures in
// the same answer: the first one, and every refresh.
func TestWidgetsAnswerAQuickAppsFiguresInOneRequest(t *testing.T) {
	immich, hits := fakeImmich(t, false)
	srv, w := widgetServer(t, widgetConfig(immich.URL, false), map[string]string{"IMMICH_KEY": immichKey}, nil, &bytes.Buffer{})
	now := time.Unix(1_000_000, 0)
	w.store.Now = func() time.Time { return now }

	for _, when := range []string{"first", "after the TTL"} {
		if got := onlyWidget(t, askWidgets(t, srv)); got.State != "ok" || got.Fields[0].Value != "3527" {
			t.Errorf("%s: %+v, want the figures", when, got)
		}
		now = now.Add(widgetTTL)
	}
	if hits.Load() != 4 {
		t.Errorf("%d requests to the app, want 4: two fetches", hits.Load())
	}
}

// A slow app's widget is "pending" once the wait is up, and every widget shares one wait.
func TestWidgetsWaitForASlowAppNoLongerThanTheBound(t *testing.T) {
	immich, _, hold := heldImmich(t)
	cfg := widgetConfig(immich.URL, false)
	cfg += strings.Replace(cfg[strings.Index(cfg, "          - name: Photos"):], "Photos", "Videos", 1)
	srv, w := widgetServer(t, cfg, map[string]string{"IMMICH_KEY": immichKey}, nil, &bytes.Buffer{})
	w.wait = 100 * time.Millisecond

	hold.Lock()
	start := time.Now()
	answer := askWidgets(t, srv)
	took := time.Since(start)
	hold.Unlock()
	w.store.Settle()
	if len(answer) != 2 {
		t.Fatalf("answer %+v, want two widgets", answer)
	}
	for key, got := range answer {
		if got.State != "pending" {
			t.Errorf("%s: %+v, want pending", key, got)
		}
	}
	if took < w.wait || took >= 2*w.wait {
		t.Errorf("answered after %v, want one wait of %v for both widgets", took, w.wait)
	}
}

// A widget judged after another widget's wait is judged as of the request, when its fetch was
// decided: figures that turn older than the TTL during that wait must not answer "pending" with no
// fetch running, which the client would ask about again and again to no end.
func TestWidgetsJudgeEveryWidgetAsOfTheRequest(t *testing.T) {
	var clock atomic.Int64
	at := func(d time.Duration) { clock.Store(time.Unix(1_000_000, 0).Add(d).UnixNano()) }
	var slow atomic.Bool
	var hold sync.RWMutex
	var slowHits atomic.Int32
	quick := immichHandler(&slowHits, false)
	slowApp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if slow.Load() {
			clock.Add(int64(2 * time.Second)) // its answer takes the clock past the second widget's TTL
			hold.RLock()
			defer hold.RUnlock()
		}
		quick(w, r)
	}))
	t.Cleanup(slowApp.Close)
	videos, videoHits := fakeImmich(t, false)
	cfg := widgetConfig(slowApp.URL, false) + `          - name: Videos
            url: https://videos.example.com
            monitor: false
            audiences: [admin]
            widget:
              type: immich
              url: "` + videos.URL + `"
              api_key: { env: IMMICH_KEY }
`
	srv, w := widgetServer(t, cfg, map[string]string{"IMMICH_KEY": immichKey}, nil, &bytes.Buffer{})
	w.wait = 200 * time.Millisecond
	w.store.Now = func() time.Time { return time.Unix(0, clock.Load()) }

	at(0)
	var slowKey string
	for key := range askWidgetsAs(t, srv, "bob", "") { // only the first widget: bob is no admin
		slowKey = key
	}
	at(20 * time.Second)
	askWidgets(t, srv) // the second widget's figures, 20 s after the first's
	w.store.Settle()

	at(20*time.Second + widgetTTL - time.Second) // the first stale, the second a second short of it
	slow.Store(true)
	hold.Lock()
	hitsBefore := videoHits.Load()
	answer := askWidgets(t, srv)
	hold.Unlock()
	w.store.Settle()
	if len(answer) != 2 {
		t.Fatalf("answer %+v, want two widgets", answer)
	}
	for key, got := range answer {
		if key != slowKey && got.State == "pending" && videoHits.Load() == hitsBefore {
			t.Errorf("the second widget: %+v with no fetch started, want its figures or a fetch", got)
		}
	}
}

// heldImmich is fakeImmich, whose answers wait while hold is locked.
func heldImmich(t *testing.T) (*httptest.Server, *atomic.Int32, *sync.RWMutex) {
	t.Helper()
	var hits atomic.Int32
	var hold sync.RWMutex
	answer := immichHandler(&hits, false)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hold.RLock()
		defer hold.RUnlock()
		answer(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv, &hits, &hold
}

func TestWidgetsKeepTheLastFiguresFiveMinutesOnFailure(t *testing.T) {
	var hits atomic.Int32
	var failing atomic.Bool
	ok := immichHandler(&hits, false)
	immich := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failing.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		ok(w, r)
	}))
	t.Cleanup(immich.Close)
	srv, w := widgetServer(t, widgetConfig(immich.URL, false), map[string]string{"IMMICH_KEY": immichKey}, nil, &bytes.Buffer{})
	start := time.Unix(1_000_000, 0)
	now := start
	w.store.Now = func() time.Time { return now }

	askWidgets(t, srv)
	w.store.Settle()
	failing.Store(true)
	now = start.Add(widgetTTL)
	askWidgets(t, srv) // the refresh, which fails
	w.store.Settle()
	if got := onlyWidget(t, askWidgets(t, srv)); got.State != "ok" || got.Fields[0].Value != "3527" {
		t.Errorf("failed 30 s after the last figures: %+v, want them kept", got)
	}
	now = start.Add(staleAfter + time.Second)
	if got := onlyWidget(t, askWidgets(t, srv)); got.State != "unavailable" {
		t.Errorf("failed, last figures over 5 min old: %+v, want unavailable", got)
	}
}

func TestWidgetsAnswerIsNeverStored(t *testing.T) {
	immich, _ := fakeImmich(t, false)
	srv, _ := widgetServer(t, widgetConfig(immich.URL, false), map[string]string{"IMMICH_KEY": immichKey}, nil, &bytes.Buffer{})
	req, _ := http.NewRequest("GET", srv.URL+"/api/widgets", nil)
	req.Header.Set("Remote-User", "alice")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if cc := res.Header.Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control %q, want no-store", cc)
	}
}

func TestWidgetWithoutItsSecretIsLeftOut(t *testing.T) {
	immich, hits := fakeImmich(t, false)
	var logs bytes.Buffer
	srv, w := widgetServer(t, widgetConfig(immich.URL, false), nil, nil, &logs)

	page := askAs(t, srv, "/", "alice", "admins")
	askWidgets(t, srv)
	w.store.Settle()
	if strings.Contains(page, "data-widget-key") || !strings.Contains(page, "Photos") {
		t.Errorf("want the tile shown as a plain tile")
	}
	if got := askAs(t, srv, "/api/widgets", "alice", "admins"); strings.TrimSpace(got) != "{}" {
		t.Errorf("/api/widgets: %s, want {}", got)
	}
	if n := strings.Count(logs.String(), "widget left out"); n != 1 {
		t.Errorf("logged %d times, want once:\n%s", n, logs.String())
	}
	if !strings.Contains(logs.String(), "tile=Photos") || strings.Count(logs.String(), "\n") != 1 {
		t.Errorf("want one line naming the tile:\n%s", logs.String())
	}
	if hits.Load() != 0 {
		t.Errorf("Immich was asked %d times without a key", hits.Load())
	}
}

func TestWidgetResponsesCarryNoSecretOrAddress(t *testing.T) {
	immich, _ := fakeImmich(t, true)
	srv, w := widgetServer(t, widgetConfig(immich.URL, false), map[string]string{"IMMICH_KEY": immichKey}, nil, &bytes.Buffer{})
	askWidgets(t, srv)
	w.store.Settle()
	for _, path := range []string{"/", "/api/widgets"} {
		body := askAs(t, srv, path, "alice", "admins")
		if strings.Contains(body, immichKey) || strings.Contains(body, immich.URL) {
			t.Errorf("%s reveals the key or Immich's address", path)
		}
		if path == "/api/widgets" && !strings.Contains(body, `"unavailable"`) {
			t.Errorf("/api/widgets: %s, want the widget unavailable after a refused fetch", body)
		}
	}
}

// A viewer outside a widget's audiences gets neither its key in the page nor its figures, whether
// the audiences are the tile's or only the widget's; in the second case the tile stays, plain.
func TestWidgetsFollowAudiences(t *testing.T) {
	immich, _ := fakeImmich(t, false)
	figuresForAdmins := strings.Replace(widgetConfig(immich.URL, false),
		"api_key: { env: IMMICH_KEY }\n", "api_key: { env: IMMICH_KEY }\n              audiences: [admin]\n", 1)
	for _, tc := range []struct {
		name        string
		cfg         string
		bobSeesTile bool
	}{
		{"audiences on the tile", widgetConfig(immich.URL, true), false},
		{"audiences on the widget", figuresForAdmins, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv, _ := widgetServer(t, tc.cfg, map[string]string{"IMMICH_KEY": immichKey}, nil, &bytes.Buffer{})
			if page := askAs(t, srv, "/", "alice", "admins"); !strings.Contains(page, "data-widget-key") {
				t.Error("alice's page lacks the widget")
			}
			if got := askWidgetsAs(t, srv, "alice", "admins"); len(got) != 1 {
				t.Errorf("/api/widgets for alice: %v, want the widget", got)
			}
			page := askAs(t, srv, "/", "bob", "users")
			if strings.Contains(page, "data-widget-key") {
				t.Error("the page shows bob a widget whose figures are for admins")
			}
			if got := strings.Contains(page, "https://photos.example.com"); got != tc.bobSeesTile {
				t.Errorf("bob's page has the tile: %v, want %v", got, tc.bobSeesTile)
			}
			if got := askWidgetsAs(t, srv, "bob", "users"); len(got) != 0 {
				t.Errorf("/api/widgets for bob: %v, want empty", got)
			}
		})
	}
}

// A tile of an audience of users reaches that user alone: its name and address (the page and its
// search index), its widget (the page's key and /api/widgets) and its status key (/api/status).
func TestTileOfOneUserReachesThemAlone(t *testing.T) {
	immich, _ := fakeImmich(t, false)
	checked := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(checked.Close)
	cfg := fmt.Sprintf(`version: 1
auth:
  mode: forward
  headers: { user: Remote-User }
  trusted_proxies: [127.0.0.1]
audiences:
  alice: { users: [alice] }
tabs:
  - name: Home
    groups:
      - tiles:
          - name: Ledger
            url: https://ledger.example.com
            audiences: [alice]
            monitor: { url: "%s" }
            widget: { type: immich, url: "%s", api_key: { env: IMMICH_KEY } }
          - { name: Mail, url: "https://mail.example.com", monitor: false }
`, checked.URL, immich.URL)
	secrets := config.SecretSource{LookupEnv: func(k string) (string, bool) { return immichKey, k == "IMMICH_KEY" }}
	srv := httptest.NewServer(New(Options{
		Config:  config.NewStore(mustConfig(t, cfg)),
		Status:  status.New(),
		Assets:  fakeBuild(),
		Widgets: NewWidgets(secrets, slog.New(slog.NewTextHandler(io.Discard, nil))),
	}))
	t.Cleanup(srv.Close)
	statusKey := status.Key(checked.URL)
	for _, tc := range []struct {
		user string
		owns bool
	}{{"alice", true}, {"bob", false}, {"Alice", false}} {
		t.Run(tc.user, func(t *testing.T) {
			page := askAs(t, srv, "/", tc.user, "")
			if !strings.Contains(page, "https://mail.example.com") {
				t.Fatal("the page lacks the tile for everyone")
			}
			for _, part := range []string{"Ledger", "https://ledger.example.com", "data-widget-key", statusKey} {
				if got := strings.Contains(page, part); got != tc.owns {
					t.Errorf("the page holds %s: %v, want %v", part, got, tc.owns)
				}
			}
			if got := len(askWidgetsAs(t, srv, tc.user, "")) == 1; got != tc.owns {
				t.Errorf("/api/widgets holds the tile's widget: %v, want %v", got, tc.owns)
			}
			if got := strings.Contains(askAs(t, srv, "/api/status", tc.user, ""), statusKey); got != tc.owns {
				t.Errorf("/api/status holds the tile's key: %v, want %v", got, tc.owns)
			}
		})
	}
}

func TestWidgetKeyIsNeverSentWhereARedirectPoints(t *testing.T) {
	var leaked atomic.Bool
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "" {
			leaked.Store(true)
		}
		_, _ = io.WriteString(w, "<html>login</html>")
	}))
	t.Cleanup(elsewhere.Close)
	// An address behind the forward-auth proxy answers with a redirect to its login.
	behindProxy := httptest.NewServer(http.RedirectHandler(elsewhere.URL+"/login", http.StatusFound))
	t.Cleanup(behindProxy.Close)

	srv, w := widgetServer(t, widgetConfig(behindProxy.URL, false), map[string]string{"IMMICH_KEY": immichKey}, nil, &bytes.Buffer{})
	askWidgets(t, srv)
	w.store.Settle()
	if leaked.Load() {
		t.Error("the API key reached the host the redirect pointed to")
	}
	if body := askAs(t, srv, "/api/widgets", "alice", "admins"); !strings.Contains(body, `"unavailable"`) {
		t.Errorf("/api/widgets: %s, want unavailable after a redirect", body)
	}
}

func TestFailedWidgetFetchIsLoggedOncePerStreak(t *testing.T) {
	immich, _ := fakeImmich(t, true)
	var logs bytes.Buffer
	srv, w := widgetServer(t, widgetConfig(immich.URL, false), map[string]string{"IMMICH_KEY": immichKey}, nil, &logs)
	now := time.Unix(1_000_000, 0)
	w.store.Now = func() time.Time { return now }

	askWidgets(t, srv)
	w.store.Settle()
	now = now.Add(2 * widgetRetry) // past the wait: the next look fetches, and fails, again
	askWidgets(t, srv)
	w.store.Settle()

	if n := strings.Count(logs.String(), "widget not refreshed"); n != 1 {
		t.Errorf("logged %d times, want once for the streak:\n%s", n, logs.String())
	}
	if !strings.Contains(logs.String(), "401") || strings.Contains(logs.String(), immichKey) {
		t.Errorf("want the status in the log and never the key:\n%s", logs.String())
	}
}

func TestWidgetFetchGivesUpWithinOneTimeoutInAll(t *testing.T) {
	// Statistics answers late and storage never does: two requests, each within its own limit,
	// must still not hold the widget longer than one Timeout.
	hang := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/server/statistics" {
			time.Sleep(3 * time.Second)
			_, _ = io.WriteString(w, `{"photos":1,"videos":1}`)
			return
		}
		<-hang
	}))
	t.Cleanup(func() { close(hang); slow.Close() })
	srv, w := widgetServer(t, widgetConfig(slow.URL, false), map[string]string{"IMMICH_KEY": immichKey}, nil, &bytes.Buffer{})

	start := time.Now()
	askWidgets(t, srv)
	w.store.Settle()
	if took := time.Since(start); took > widgets.Timeout+time.Second {
		t.Errorf("the fetch took %v, want at most %v", took, widgets.Timeout+time.Second)
	}
}

// noPersons is the config the key tests' tiles belong to: one with no personal tile, so widgetKey
// adds no person to their keys.
var noPersons = &config.Config{}

func TestWidgetKeyDependsOnSecretReferences(t *testing.T) {
	tile := func(env string) config.Tile {
		return config.Tile{Name: "Photos", Widget: &config.Widget{Type: "immich", Immich: &config.ImmichWidget{
			Type: "immich", URL: "http://immich:2283", APIKey: config.Secret{Env: env}}}}
	}
	a, again, other := widgetKey(noPersons, "Home", "Media", tile("KEY_A")), widgetKey(noPersons, "Home", "Media", tile("KEY_A")), widgetKey(noPersons, "Home", "Media", tile("KEY_B"))
	if a != again || a == other || len(a) != 12 {
		t.Errorf("keys %q %q %q: want the same for the same tile, different for another secret, 12 hex", a, again, other)
	}
}

// The key covers the chosen figures and their order, which change what the tile shows, so the
// figures or labels of another choice are never shown after a reload; leaving fields out and
// writing the defaults show the same, and share a key.
func TestWidgetKeyDependsOnTheChosenFields(t *testing.T) {
	key := func(fields string) string {
		t.Helper()
		src := "version: 1\ntabs:\n  - name: Home\n    groups:\n      - name: Media\n        tiles:\n          - name: Requests\n            url: https://requests.example.com\n" +
			"            widget: { type: seerr, url: \"http://seerr:5055\", api_key: { env: K }" + fields + " }\n"
		return widgetKey(noPersons, "Home", "Media", mustConfig(t, src).Tabs[0].Groups[0].Tiles[0])
	}
	absent, defaults := key(""), key(", fields: [pending, processing, issues]")
	other, reordered := key(", fields: [pending, total]"), key(", fields: [total, pending]")
	if absent != defaults {
		t.Errorf("absent fields %q and the defaults written out %q: want the same key", absent, defaults)
	}
	if other == absent || reordered == other {
		t.Errorf("keys %q (defaults), %q, %q (reordered): want each choice and order its own", absent, other, reordered)
	}
}

// The key covers Alertmanager's filter, which changes what is counted: each filter has its own key,
// and the same filter the same one.
func TestWidgetKeyDependsOnTheFilter(t *testing.T) {
	key := func(filter string) string {
		t.Helper()
		src := "version: 1\ntabs:\n  - name: Home\n    groups:\n      - name: Server\n        tiles:\n          - name: Alerts\n            url: https://alerts.example.com\n" +
			"            widget: { type: alertmanager, url: \"http://alertmanager:9093\"" + filter + " }\n"
		return widgetKey(noPersons, "Home", "Server", mustConfig(t, src).Tabs[0].Groups[0].Tiles[0])
	}
	one, again := key(`, filter: ['severity!="none"']`), key(`, filter: ['severity!="none"']`)
	if one != again {
		t.Errorf("the same filter gives the keys %q and %q, want one", one, again)
	}
	keys := []string{key(""), one, key(`, filter: ['severity="critical"']`), key(`, filter: ['severity!="none"', 'job="node"']`),
		key(`, filter: ['job="node"', 'severity!="none"']`)}
	if len(slices.Compact(slices.Sorted(slices.Values(keys)))) != len(keys) {
		t.Errorf("keys %q (no filter, one, another, two, two reordered): want each its own", keys)
	}
}

// A PBS widget's datastore decides what it fetches and its limit what is overdue, so both join
// the key; the limit left out is the default written out.
func TestWidgetKeyDependsOnTheDatastoreAndLimit(t *testing.T) {
	key := func(keys string) string {
		t.Helper()
		src := "version: 1\ntabs:\n  - name: Home\n    groups:\n      - name: Server\n        tiles:\n          - name: Backups\n            url: https://backup.example.com\n" +
			"            widget: { type: pbs, url: \"https://pbs:8007\", token_id: { env: I }, token_secret: { env: S }, " + keys + " }\n"
		return widgetKey(noPersons, "Home", "Server", mustConfig(t, src).Tabs[0].Groups[0].Tiles[0])
	}
	if absent, written := key("datastore: local"), key("datastore: local, max_age_hours: 26"); absent != written {
		t.Errorf("keys %q (no limit) and %q (26 written out): want the same", absent, written)
	}
	keys := []string{key("datastore: local"), key("datastore: offsite"), key("datastore: local, max_age_hours: 24")}
	if len(slices.Compact(slices.Sorted(slices.Values(keys)))) != len(keys) {
		t.Errorf("keys %q (local, offsite, local within 24 h): want each its own", keys)
	}
}

// Who gets the figures decides who is sent them, not what they are: the key leaves the widget's
// audiences out, so every viewer who gets the figures shares them.
func TestWidgetKeyIgnoresWhoGetsTheFigures(t *testing.T) {
	key := func(audiences string) string {
		t.Helper()
		src := "version: 1\naudiences:\n  admin: { groups: [admins] }\ntabs:\n  - name: Home\n    groups:\n      - name: Media\n        tiles:\n          - name: Requests\n            url: https://requests.example.com\n" +
			"            widget: { type: seerr, url: \"http://seerr:5055\", api_key: { env: K }" + audiences + " }\n"
		return widgetKey(noPersons, "Home", "Media", mustConfig(t, src).Tabs[0].Groups[0].Tiles[0])
	}
	if everyone, admins := key(""), key(", audiences: [admin]"); everyone != admins {
		t.Errorf("keys %q (no audiences) and %q (admin): want the same", everyone, admins)
	}
}

// fakeAdGuard answers like an AdGuard Home with its own login off (behind SSO): any credentials
// are refused.
func fakeAdGuard(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/control/stats":
			_, _ = w.Write([]byte(`{"num_dns_queries":1000,"num_blocked_filtering":50,"avg_processing_time":0.002}`))
		case "/control/stats/config":
			_, _ = w.Write([]byte(`{"interval":86400000}`))
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// adguardConfig is widgetConfig with an AdGuard widget, without credentials, in place of Immich.
func adguardConfig(url string) string {
	return strings.Replace(widgetConfig("", false), `              type: immich
              url: ""
              api_key: { env: IMMICH_KEY }`, `              type: adguard
              url: "`+url+`"`, 1)
}

// An AdGuard without credentials (its own login off, behind SSO) is a usable widget, not one left
// out for want of a secret.
func TestWidgetWithoutOptionalCredentialsIsShown(t *testing.T) {
	var logs bytes.Buffer
	srv, w := widgetServer(t, adguardConfig(fakeAdGuard(t).URL), nil, nil, &logs)

	if page := askAs(t, srv, "/", "alice", "admins"); !strings.Contains(page, "data-widget-key") {
		t.Errorf("want the widget on the page")
	}
	askWidgets(t, srv)
	w.store.Settle()
	if got := askAs(t, srv, "/api/widgets", "alice", "admins"); !strings.Contains(got, "zapytania, 24") || !strings.Contains(got, `"value":"5","unit":"%"`) {
		t.Errorf("/api/widgets: %s", got)
	}
	if strings.Contains(logs.String(), "left out") {
		t.Errorf("logged as left out:\n%s", logs.String())
	}
}
