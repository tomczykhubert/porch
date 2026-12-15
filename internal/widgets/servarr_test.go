package widgets

import (
	"context"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/tomczykhubert/porch/internal/config"
)

// Sonarr and Radarr answer the same requests in the same shapes, so one table covers both. The
// files are in testdata/sonarr and testdata/radarr: the queue, wanted-missing, wanted-cutoff and
// health answers as recorded from each app (the Radarr record of wanted-missing removed, as the
// widget reads only its total and the record names a film), and made by hand from them the busy,
// zero and issues variants that the recordings, taken from quiet apps, do not hold.

// servarrFiles maps each path an app answers, without its query, to the file that holds the answer.
type servarrFiles map[string]string

// servarrRecorded is the files of an app as recorded; a test row changes some of them.
func servarrRecorded() servarrFiles {
	return servarrFiles{
		"/api/v3/queue/status":   "queue-status.json",
		"/api/v3/wanted/missing": "wanted-missing.json",
		"/api/v3/wanted/cutoff":  "wanted-cutoff.json",
		"/api/v3/health":         "health.json",
	}
}

// with returns the files with the paths in changes pointing at other files.
func (f servarrFiles) with(changes servarrFiles) servarrFiles {
	out := maps.Clone(f)
	maps.Copy(out, changes)
	return out
}

// servarrQueries is the query each path is asked with; a path not listed has none.
var servarrQueries = map[string]string{
	"/api/v3/wanted/missing": "pageSize=1",
	"/api/v3/wanted/cutoff":  "pageSize=1",
}

// fakeServarr answers like Sonarr or Radarr from the files in testdata/<app>, and with 401 and no
// body to a request without the key in X-Api-Key, as both apps do.
func fakeServarr(t *testing.T, app string, files servarrFiles) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != testKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		// The wanted lists must be asked with a page size of 1, as the widget's paths fix: without it
		// the app answers every record.
		if r.URL.RawQuery != servarrQueries[r.URL.Path] {
			http.Error(w, "unexpected query "+r.URL.RawQuery, http.StatusBadRequest)
			return
		}
		body, err := os.ReadFile("testdata/" + app + "/" + files[r.URL.Path])
		if err != nil {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// servarrAt builds the widget the way the server does, through New and the config's struct for the
// type, so a type missing from New fails here.
func servarrAt(t *testing.T, app string, srv *httptest.Server, fields ...string) Widget {
	t.Helper()
	var w config.Widget
	url := config.URL(srv.URL)
	switch app {
	case "sonarr":
		w = config.Widget{Type: app, Sonarr: &config.SonarrWidget{Type: app, URL: url, Fields: fields}}
	case "radarr":
		w = config.Widget{Type: app, Radarr: &config.RadarrWidget{Type: app, URL: url, Fields: fields}}
	}
	widget, ok := New(w)
	if !ok {
		t.Fatalf("%s is not a known widget", app)
	}
	return widget
}

// Both apps share one table because they answer the same requests in the same shapes; each app
// has its own files and expected figures, so a recipe that read a wrong key in one of them fails
// in that app's rows.
func TestServarrFetch(t *testing.T) {
	recorded := servarrRecorded()
	busy := servarrFiles{
		"/api/v3/queue/status":  "queue-status-busy.json",
		"/api/v3/wanted/cutoff": "wanted-cutoff-busy.json",
		"/api/v3/health":        "health-issues.json",
	}
	defaults := []string{"queue", "missing", "health"}
	all := []string{"queue", "missing", "health", "unknown", "cutoff"}

	for _, app := range []struct {
		name  string
		files servarrFiles
		// zero is the files that leave every figure at 0, busy those that raise every one.
		zero, busy servarrFiles
		// missing and cutoff are the numbers of items in the files as recorded; missingBusy is the
		// number missing when busy.
		missing, missingBusy, cutoff float64
	}{
		{"sonarr", recorded, servarrFiles{"/api/v3/wanted/cutoff": "wanted-cutoff-zero.json"},
			busy.with(servarrFiles{"/api/v3/wanted/missing": "wanted-missing-busy.json"}), 0, 12, 0},
		{"radarr", recorded, servarrFiles{"/api/v3/wanted/missing": "wanted-missing-zero.json", "/api/v3/wanted/cutoff": "wanted-cutoff-zero.json"},
			busy, 3, 3, 7},
	} {
		count := func(name string, value float64) Field {
			return Field{Label: "widget." + app.name + "." + name, Value: value, Unit: Count}
		}
		// health and unknown have a threshold: the words come with them, past it or not.
		warned := func(name string, value float64) Field {
			f := count(name, value)
			f.Warn, f.WarnWords = value > 0, needsAttention
			return f
		}
		for _, tc := range []struct {
			name   string
			files  servarrFiles
			fields []string
			want   []Field
		}{
			{"the defaults, as recorded", app.files, defaults,
				[]Field{count("queue", 0), count("missing", app.missing), warned("health", 0)}},
			{"every figure, as recorded", app.files, all,
				[]Field{count("queue", 0), count("missing", app.missing), warned("health", 0), warned("unknown", 0), count("cutoff", app.cutoff)}},
			{"every figure 0, none warns", app.files.with(app.zero), all,
				[]Field{count("queue", 0), count("missing", 0), warned("health", 0), warned("unknown", 0), count("cutoff", 0)}},
			// totalCount is 3 and count 2 in the busy queue, so a recipe that reads count fails here. The
			// health list holds a warning or an error and a notice: both count.
			{"a busy app: unmatched downloads count, issues and unmatched downloads warn", app.files.with(app.busy), all,
				[]Field{count("queue", 3), count("missing", app.missingBusy), warned("health", 2), warned("unknown", 1), count("cutoff", 5)}},
			{"the chosen figures in their order", app.files.with(app.busy), []string{"health", "queue"},
				[]Field{warned("health", 2), count("queue", 3)}},
		} {
			t.Run(app.name+": "+tc.name, func(t *testing.T) {
				// The config lets a tile show three; the widget reads however many it is given.
				srv := fakeServarr(t, app.name, tc.files)
				got, err := servarrAt(t, app.name, srv, tc.fields...).Fetch(context.Background(), testClient(), map[string]string{"api_key": testKey})
				if err != nil || !reflect.DeepEqual(got, tc.want) {
					t.Errorf("got %+v, %v\nwant %+v", got, err, tc.want)
				}
			})
		}
	}
}

func TestServarrWithAWrongKeyIsAnErrorWithoutTheKey(t *testing.T) {
	for _, app := range []string{"sonarr", "radarr"} {
		t.Run(app, func(t *testing.T) {
			srv := fakeServarr(t, app, servarrRecorded())
			_, err := servarrAt(t, app, srv, "queue", "missing", "health").Fetch(context.Background(), testClient(), map[string]string{"api_key": "wrong-key"})
			if err == nil || !strings.Contains(err.Error(), "401 Unauthorized") {
				t.Fatalf("got %v, want an error naming the 401", err)
			}
			for _, leak := range []string{"wrong-key", "http://"} {
				if strings.Contains(err.Error(), leak) {
					t.Errorf("error %q contains %q", err, leak)
				}
			}
		})
	}
}
