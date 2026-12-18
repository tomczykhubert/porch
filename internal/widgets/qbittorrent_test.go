package widgets

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/tomczykhubert/porch/internal/config"
)

// The answers in testdata/qbittorrent are written by hand in the key set and order of qBittorrent
// 5.3.1's: the recorded client was idle, and a torrent list is mostly names.

// fakeQBittorrent answers each request, path and query, from its file in files. A request without
// the key as a Bearer token gets 403 with "Forbidden" as plain text, as recorded: a missing, wrong
// or deleted key, from any address.
func fakeQBittorrent(t *testing.T, files map[string]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+testKey {
			w.Header().Set("Content-Type", "text/plain; charset=UTF-8")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte("Forbidden"))
			return
		}
		body, err := os.ReadFile("testdata/qbittorrent/" + files[r.URL.RequestURI()])
		if err != nil {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func qbittorrentAt(t *testing.T, url string, fields ...string) Widget {
	t.Helper()
	w, ok := New(config.Widget{Type: "qbittorrent", QBittorrent: &config.QBittorrentWidget{Type: "qbittorrent", URL: config.URL(url), Fields: fields}})
	if !ok {
		t.Fatal("qbittorrent is not a known widget")
	}
	return w
}

func TestQBittorrentFetch(t *testing.T) {
	idle := map[string]string{
		"/api/v2/transfer/info":                    "transfer-info.json",
		"/api/v2/torrents/info?filter=downloading": "torrents-none.json",
		"/api/v2/torrents/info?filter=errored":     "torrents-none.json",
	}
	busy := map[string]string{
		"/api/v2/transfer/info":                    "transfer-info-busy.json",
		"/api/v2/torrents/info?filter=downloading": "torrents-downloading.json",
		"/api/v2/torrents/info?filter=errored":     "torrents-none.json",
	}
	busyErrored := map[string]string{
		"/api/v2/transfer/info":                    "transfer-info-busy.json",
		"/api/v2/torrents/info?filter=downloading": "torrents-downloading.json",
		"/api/v2/torrents/info?filter=errored":     "torrents-errored.json",
	}
	busyOneErrored := map[string]string{
		"/api/v2/transfer/info":                    "transfer-info-busy.json",
		"/api/v2/torrents/info?filter=downloading": "torrents-downloading.json",
		"/api/v2/torrents/info?filter=errored":     "torrents-errored-one.json",
	}
	rate := func(name string, value float64) Field {
		return Field{Label: "widget.qbittorrent." + name, Value: value, Unit: ByteRate}
	}
	count := func(name string, value float64) Field {
		return Field{Label: "widget.qbittorrent." + name, Value: value, Unit: Count}
	}
	errored := func(value float64) Field {
		f := count("errored", value)
		f.Warn, f.WarnWords = value > 0, needsAttention
		return f
	}
	defaults := []string{"download", "upload", "unfinished"}
	all := []string{"download", "upload", "unfinished", "errored"}
	for _, tc := range []struct {
		name   string
		files  map[string]string
		fields []string
		want   []Field
	}{
		{"every figure, idle: zeros, no warning", idle, all,
			[]Field{rate("download", 0), rate("upload", 0), count("unfinished", 0), errored(0)}},
		{"the defaults, busy", busy, defaults,
			[]Field{rate("download", 5_400_000), rate("upload", 180_000), count("unfinished", 5)}},
		{"every figure, nothing errored: no warning", busy, all,
			[]Field{rate("download", 5_400_000), rate("upload", 180_000), count("unfinished", 5), errored(0)}},
		{"every figure, a torrent in error and one with missing files: a warning", busyErrored, all,
			[]Field{rate("download", 5_400_000), rate("upload", 180_000), count("unfinished", 5), errored(2)}},
		{"one torrent with missing files: a warning", busyOneErrored, []string{"errored"},
			[]Field{errored(1)}},
		{"the chosen figures in their order", busyErrored, []string{"errored", "upload"},
			[]Field{errored(2), rate("upload", 180_000)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := fakeQBittorrent(t, tc.files)
			got, err := qbittorrentAt(t, srv.URL, tc.fields...).Fetch(context.Background(), testClient(), map[string]string{"api_key": testKey})
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %+v, %v\nwant %+v", got, err, tc.want)
			}
		})
	}
}

func TestQBittorrentWithAWrongKeyIsAnErrorWithoutTheKey(t *testing.T) {
	srv := fakeQBittorrent(t, nil)
	_, err := qbittorrentAt(t, srv.URL, "download").Fetch(context.Background(), testClient(), map[string]string{"api_key": requestSecret})
	if want := "qbittorrent: GET /api/v2/transfer/info: 403 Forbidden"; err == nil || err.Error() != want {
		t.Fatalf("got %v, want %q", err, want)
	}
	checkErrorLeaksNothing(t, err)
}

// The filters of qBittorrent 5.2.0, the oldest version the widget supports. qBittorrent answers
// every torrent to a filter it doesn't know, so a misspelt one would count the whole library.
var qbittorrentFilters = []string{"downloading", "seeding", "completed", "stopped", "running", "active",
	"inactive", "stalled", "stalled_uploading", "stalled_downloading", "checking", "moving", "errored"}

func TestQBittorrentAsksOnlyFiltersItKnows(t *testing.T) {
	for name, f := range qbittorrent.fields {
		u, err := url.Parse(f.path)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if u.Path != "/api/v2/torrents/info" {
			continue
		}
		if q := u.Query(); len(q) != 1 || !slices.Contains(qbittorrentFilters, q.Get("filter")) {
			t.Errorf("%s asks %q: want one filter qBittorrent 5.2 knows", name, f.path)
		}
	}
}
