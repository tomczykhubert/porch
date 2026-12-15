package server

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/tomczykhubert/porch/internal/api"
	"github.com/tomczykhubert/porch/internal/config"
	"github.com/tomczykhubert/porch/internal/status"
)

// apps starts two fake apps, one answering and one failing, and returns their addresses.
func apps(t *testing.T) (up, down string) {
	t.Helper()
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	t.Cleanup(ok.Close)
	t.Cleanup(bad.Close)
	return ok.URL, bad.URL
}

func statusConfig(up, down string) string {
	return fmt.Sprintf(`version: 1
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
      - tiles:
          - { name: Photos, url: "https://photos.example.com", monitor: { url: "%s" } }
          - { name: Films, url: "https://films.example.com", monitor: false }
          - { name: Console, url: "https://console.example.com", monitor: { url: "%s" }, audiences: [admin] }
`, up, down)
}

// requestStatus fetches path from srv as user in groups, through the trusted proxy address.
func requestStatus(t *testing.T, srv *httptest.Server, path, user, groups string) string {
	t.Helper()
	req, err := http.NewRequest("GET", srv.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Remote-User", user)
	req.Header.Set("Remote-Groups", groups)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestTileStatusAndEndpoint(t *testing.T) {
	up, down := apps(t)
	srv := httptest.NewServer(New(Options{
		Config: config.NewStore(mustConfig(t, statusConfig(up, down))),
		Status: status.New(),
		Assets: fstest.MapFS{},
	}))
	defer srv.Close()

	// First page: a status for each monitored tile, unknown until the first check; none for monitor: false.
	page := requestStatus(t, srv, "/", "alice", "admins")
	if n := strings.Count(page, `data-status="unknown"`); n != 2 {
		t.Errorf("%d unknown statuses on the first page, want 2 (Photos, Console)", n)
	}
	if !strings.Contains(page, `class="status-checking"`) || !strings.Contains(page, `Sprawdzanie</span>`) {
		t.Error("the unknown status lacks its Polish label")
	}
	if strings.Contains(page, up) || strings.Contains(page, down) {
		t.Error("the page reveals a monitor address")
	}

	// The checks the page started finish; the endpoint gives each state by key.
	var got api.Statuses
	deadline := time.Now().Add(3 * time.Second)
	for {
		body := requestStatus(t, srv, "/api/status", "alice", "admins")
		if err := json.Unmarshal([]byte(body), &got); err != nil {
			t.Fatalf("%v: %s", err, body)
		}
		if got[status.Key(up)] == "up" && got[status.Key(down)] == "down" || time.Now().After(deadline) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	want := api.Statuses{status.Key(up): "up", status.Key(down): "down"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("admin's statuses: %v, want %v", got, want)
	}

	// The next page shows the states.
	page = requestStatus(t, srv, "/", "alice", "admins")
	if !strings.Contains(page, `data-status="up"`) || !strings.Contains(page, `Nie odpowiada</span>`) {
		t.Error("the page does not show the checked states")
	}

	// A non-admin gets only their tile's key: not the admin tile's, and no address.
	body := requestStatus(t, srv, "/api/status", "bob", "users")
	if strings.Contains(body, status.Key(down)) || strings.Contains(body, up) {
		t.Errorf("a non-admin's statuses reveal more than their tiles: %s", body)
	}
	if !strings.Contains(body, status.Key(up)) {
		t.Errorf("a non-admin's statuses lack their tile: %s", body)
	}
}

// A widget tile's status holds the warning glyph, which page.css shows in place of the check while
// a figure is past its threshold; a widget tile without a status has the glyph alone, with a
// tooltip, hidden from screen readers; a plain tile has neither. The page carries the glyphs
// whenever a tile can show one.
func TestWidgetTilesCarryTheWarningGlyph(t *testing.T) {
	up, _ := apps(t)
	immich, _ := fakeImmich(t, false)
	cfg := fmt.Sprintf(`version: 1
auth:
  mode: forward
  headers: { user: Remote-User, groups: Remote-Groups }
  trusted_proxies: [127.0.0.1]
tabs:
  - name: Home
    groups:
      - tiles:
          - name: Photos
            url: https://photos.example.com
            monitor: { url: "%[1]s" }
            widget: { type: immich, url: "%[2]s", api_key: { env: IMMICH_KEY } }
          - name: Archive
            url: https://archive.example.com
            monitor: false
            widget: { type: immich, url: "%[2]s", api_key: { env: IMMICH_KEY } }
          - { name: Mail, url: "https://mail.example.com", monitor: { url: "%[1]s" } }
`, up, immich.URL)
	secrets := config.SecretSource{LookupEnv: func(k string) (string, bool) { return immichKey, k == "IMMICH_KEY" }}
	srv := httptest.NewServer(New(Options{
		Config:  config.NewStore(mustConfig(t, cfg)),
		Status:  status.New(),
		Assets:  fakeBuild(),
		Widgets: NewWidgets(secrets, slog.New(slog.NewTextHandler(io.Discard, nil))),
	}))
	defer srv.Close()
	page := requestStatus(t, srv, "/", "alice", "users")

	if !strings.Contains(page, `<symbol id="status-warn"`) {
		t.Error("the page lacks the warning glyph's symbol")
	}
	warn := `<svg class="status-warn" aria-hidden="true"><use href="#status-warn"></use></svg>`
	for _, tc := range []struct {
		name, url string
		want      []string
		not       []string
	}{
		{"a widget tile with a status", "https://photos.example.com", []string{`data-status-key=`, warn}, []string{"tile-flag"}},
		{"a widget tile without one", "https://archive.example.com", []string{`<span class="tile-status tile-flag" title="Needs attention" aria-hidden="true">` + warn + `</span>`}, []string{"data-status-key="}},
		{"a plain tile with a status", "https://mail.example.com", []string{`data-status-key=`}, []string{"status-warn", "tile-flag"}},
	} {
		start := strings.Index(page, `href="`+tc.url+`"`)
		if start < 0 {
			t.Fatalf("%s: not on the page", tc.name)
		}
		end := strings.Index(page[start:], "</a>")
		if end < 0 {
			t.Fatalf("%s: its link is not closed", tc.name)
		}
		tile := page[start : start+end]
		for _, want := range tc.want {
			if !strings.Contains(tile, want) {
				t.Errorf("%s lacks %s", tc.name, want)
			}
		}
		for _, not := range tc.not {
			if strings.Contains(tile, not) {
				t.Errorf("%s has %s", tc.name, not)
			}
		}
	}

	// A page with neither a status nor a widget carries no glyphs.
	if body := renderPage(t, twoTabs); strings.Contains(body, `id="status-up"`) {
		t.Error("a page without statuses or widgets carries the status glyphs")
	}
}
