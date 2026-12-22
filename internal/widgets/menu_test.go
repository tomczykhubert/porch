package widgets

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/tomczykhubert/porch/internal/config"
)

// menuApp answers each path from a file of testdata/<app>, whatever the query and credentials, and
// 404 for a path it has no file for. It keeps what it was asked, path and query, once per request.
type menuApp struct {
	*httptest.Server
	mu    sync.Mutex
	asked []string
}

func fakeMenuApp(t *testing.T, app string, files map[string]string) *menuApp {
	t.Helper()
	a := &menuApp{}
	a.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		a.asked = append(a.asked, r.URL.RequestURI())
		a.mu.Unlock()
		body, err := os.ReadFile("testdata/" + app + "/" + files[r.URL.Path])
		if files[r.URL.Path] == "" || err != nil {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(a.Close)
	return a
}

// paths takes the requests so far, leaving none.
func (a *menuApp) paths() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	asked := a.asked
	a.asked = nil
	return asked
}

// menuWidget is a widget of type app at url, showing the given figures (the defaults in the rows
// below).
func menuWidget(app, url string, fields ...string) config.Widget {
	u := config.URL(url)
	w := config.Widget{Type: app}
	switch app {
	case "immich":
		w.Immich = &config.ImmichWidget{Type: app, URL: u}
	case "alertmanager":
		w.Alertmanager = &config.AlertmanagerWidget{Type: app, URL: u, Fields: fields}
	case "pbs":
		w.PBS = &config.PBSWidget{Type: app, URL: u, Datastore: "local", MaxAgeHours: 26, Fields: fields}
	case "backrest":
		w.Backrest = &config.BackrestWidget{Type: app, URL: u, Fields: fields}
	case "jellyfin":
		w.Jellyfin = &config.JellyfinWidget{Type: app, URL: u, Fields: fields}
	case "seerr":
		w.Seerr = &config.SeerrWidget{Type: app, URL: u, Fields: fields}
	case "sonarr":
		w.Sonarr = &config.SonarrWidget{Type: app, URL: u, Fields: fields}
	case "radarr":
		w.Radarr = &config.RadarrWidget{Type: app, URL: u, Fields: fields}
	case "bazarr":
		w.Bazarr = &config.BazarrWidget{Type: app, URL: u, Fields: fields}
	case "paperless":
		w.Paperless = &config.PaperlessWidget{Type: app, URL: u, Fields: fields}
	case "cleanuparr":
		w.Cleanuparr = &config.CleanuparrWidget{Type: app, URL: u, Fields: fields}
	case "qbittorrent":
		w.QBittorrent = &config.QBittorrentWidget{Type: app, URL: u, Fields: fields}
	case "aurral":
		w.Aurral = &config.AurralWidget{Type: app, URL: u, Fields: fields}
	case "sparkyfitness":
		w.SparkyFitness = &config.SparkyFitnessWidget{Type: app, URL: u, Fields: fields}
	case "sure":
		w.Sure = &config.SureWidget{Type: app, URL: u, Fields: fields}
	}
	return w
}

// Each widget's tile shows its defaults; the menu lists the rest, in the menu's order. requests is
// what one fetch of the menu asks; new is how many of those the tile's own fetch never asks.
func TestMenuListsTheFiguresTheTileDoesNotShow(t *testing.T) {
	for _, tc := range []struct {
		app      string
		fields   []string
		files    map[string]string
		labels   []string // after "widget.<app>."
		requests int
		new      int
	}{
		{"alertmanager", []string{"active", "silenced"}, map[string]string{alertmanagerPath: "alerts.json"},
			[]string{"inhibited"}, 1, 0},
		{"pbs", []string{"overdue", "last_backup", "failed"}, map[string]string{
			pbsGroupsPath("local"): "groups-local.json", pbsUsagePath: "datastore-usage.json", pbsTasksPath: "tasks-24h.json"},
			[]string{"usage"}, 1, 1},
		{"backrest", []string{"overdue", "last_backup", "failing"}, map[string]string{backrestPath: "summary-dashboard.json"},
			[]string{"failed", "added"}, 1, 0},
		{"jellyfin", []string{"playing", "movies", "episodes"}, map[string]string{
			jellyfinSessionsPath: "sessions.json", jellyfinCountsPath: "items-counts.json"},
			[]string{"paused", "series", "albums", "songs", "books", "music_videos", "collections"}, 2, 0},
		{"seerr", []string{"pending", "processing", "issues"}, map[string]string{
			seerrRequests: "request-count.json", seerrIssues: "issue-count.json"},
			[]string{"approved", "completed", "total"}, 1, 0},
		{"sonarr", []string{"queue", "missing", "health"}, servarrRecorded(),
			[]string{"unknown", "cutoff"}, 2, 1},
		{"radarr", []string{"queue", "missing", "health"}, servarrRecorded(),
			[]string{"unknown", "cutoff"}, 2, 1},
		{"bazarr", []string{"episode_subtitles", "movie_subtitles", "health"}, map[string]string{
			bazarrBadges: "badges.json", "/api/episodes/wanted": "episodes-wanted.json", "/api/movies/wanted": "movies-wanted.json"},
			[]string{"providers", "announcements", "episodes", "movies"}, 3, 2},
		{"paperless", []string{"documents", "correspondents", "tags"}, map[string]string{paperlessStatistics: "statistics.json"},
			[]string{"inbox", "characters", "document_types", "storage_paths"}, 1, 0},
		{"cleanuparr", []string{"removed", "strikes", "cleaned"}, map[string]string{"/api/v2/stats": "stats.json"},
			[]string{"recovered", "searches", "events"}, 1, 0},
		{"qbittorrent", []string{"download", "upload", "unfinished"}, map[string]string{
			qbittorrentTransfer: "transfer-info.json", "/api/v2/torrents/info": "torrents-errored.json"},
			[]string{"errored"}, 1, 1},
		{"aurral", []string{"artists", "queue", "review"}, map[string]string{
			"/api/library": "library-artists.json", "/api/requests/page": "queue-review-none.json"},
			[]string{"albums", "tracks", "missing"}, 3, 3},
		{"sparkyfitness", []string{"eaten", "remaining", "progress"}, map[string]string{sparkyFitnessStats: "stats-food-and-steps.json"},
			[]string{"steps", "burned", "net"}, 1, 0},
		{"sure", []string{"spent", "income", "net_worth"}, map[string]string{
			sureBudgetsPath: "budgets.json", sureHousehold: "budget.json", sureBalanceSheetPath: "balance-sheet.json"},
			[]string{"left", "budget", "assets", "liabilities"}, 3, 0},
	} {
		t.Run(tc.app, func(t *testing.T) {
			app := fakeMenuApp(t, tc.app, tc.files)
			cw := menuWidget(tc.app, app.URL, tc.fields...)
			secrets := map[string]string{"api_key": testKey, "token_id": "id", "token_secret": testKey}
			tile, _ := New(cw)
			if _, err := tile.Fetch(context.Background(), testClient(), secrets); err != nil {
				t.Fatalf("the tile: %v", err)
			}
			tilePaths := app.paths()
			m, ok := NewMenu(cw)
			if !ok {
				t.Fatal("no menu")
			}
			got, err := m.Fetch(context.Background(), testClient(), secrets)
			if err != nil {
				t.Fatalf("the menu: %v", err)
			}
			var labels []string
			for _, f := range got {
				labels = append(labels, strings.TrimPrefix(f.Label, "widget."+tc.app+"."))
			}
			if !slices.Equal(labels, tc.labels) {
				t.Errorf("menu %v, want %v", labels, tc.labels)
			}
			asked := app.paths()
			newPaths := slices.DeleteFunc(slices.Compact(slices.Sorted(slices.Values(asked))), func(p string) bool { return slices.Contains(tilePaths, p) })
			if len(asked) != tc.requests || len(newPaths) != tc.new {
				t.Errorf("the menu asked %v, %d the tile never asks; want %d requests, %d new", asked, len(newPaths), tc.requests, tc.new)
			}
		})
	}
}

func TestMenuLeavesOutAFigureTheAppCannotAnswer(t *testing.T) {
	for _, tc := range []struct {
		name, app string
		fields    []string
		files     map[string]string
		labels    []string
	}{
		{"an inbox count of null, where the user sees no inbox tag", "paperless", []string{"documents", "correspondents", "tags"},
			map[string]string{paperlessStatistics: "statistics-no-inbox-tag.json"}, []string{"characters", "document_types", "storage_paths"}},
		{"a list the app does not have (Radarr before 5.6)", "radarr", []string{"queue", "missing", "health"},
			map[string]string{radarrQueue: "queue-status.json"}, []string{"unknown"}},
		{"usage of a datastore on S3", "pbs", []string{"overdue", "last_backup", "failed"},
			map[string]string{pbsUsagePath: "datastore-usage.json"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := fakeMenuApp(t, tc.app, tc.files)
			cw := menuWidget(tc.app, app.URL, tc.fields...)
			if cw.PBS != nil {
				cw.PBS.Datastore = "offsite"
			}
			m, _ := NewMenu(cw)
			got, err := m.Fetch(context.Background(), testClient(), map[string]string{"api_key": testKey})
			var labels []string
			for _, f := range got {
				labels = append(labels, strings.TrimPrefix(f.Label, "widget."+tc.app+"."))
			}
			if !slices.Equal(labels, tc.labels) || (tc.labels == nil) != (err != nil) {
				t.Errorf("menu %v, %v; want %v, and an error only when every figure fails", labels, err, tc.labels)
			}
		})
	}
}

func TestMenuOfAWidgetWithFixedFiguresOrAWholeMenuOnItsTileIsNone(t *testing.T) {
	for name, cw := range map[string]config.Widget{
		"fixed figures":  menuWidget("immich", "http://immich"),
		"the whole menu": menuWidget("alertmanager", "http://alertmanager", "active", "silenced", "inhibited"),
	} {
		if _, ok := NewMenu(cw); ok {
			t.Errorf("%s: a menu", name)
		}
	}
}
