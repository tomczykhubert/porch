package widgets

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"testing"

	"github.com/tomczykhubert/porch/internal/config"
)

// The answers in testdata/aurral are written by hand in the key set and order of Aurral 3.4.0's,
// with the totals of a recorded library: a library page is mostly the names of its item.

// aurralFiles names the answer to each request by its path and query, as the widget sends it. A
// request that is not in it is 404, so a changed path or query shows. The queue without a status
// is answered with every download as matching, as Aurral does.
type aurralFiles map[string]string

var (
	aurralIdle = aurralFiles{
		"/api/library?kind=artists&pageSize=1&compact=true":               "library-artists-empty.json",
		"/api/library?kind=albums&pageSize=1&compact=true":                "library-albums-empty.json",
		"/api/library?kind=tracks&pageSize=1&compact=true":                "library-tracks-empty.json",
		"/api/library?kind=albums&status=missing&pageSize=1&compact=true": "library-albums-empty.json",
		"/api/requests/page?view=queue&status=review&limit=1":             "queue-empty.json",
		"/api/requests/page?view=queue&limit=1":                           "queue-empty.json",
	}
	aurralBusy = aurralFiles{
		"/api/library?kind=artists&pageSize=1&compact=true":               "library-artists.json",
		"/api/library?kind=albums&pageSize=1&compact=true":                "library-albums.json",
		"/api/library?kind=tracks&pageSize=1&compact=true":                "library-tracks.json",
		"/api/library?kind=albums&status=missing&pageSize=1&compact=true": "library-albums-missing.json",
		"/api/requests/page?view=queue&status=review&limit=1":             "queue-review-none.json",
		"/api/requests/page?view=queue&limit=1":                           "queue-unfiltered.json",
	}
	aurralOneHeld = aurralFiles{
		"/api/library?kind=artists&pageSize=1&compact=true":   "library-artists.json",
		"/api/requests/page?view=queue&status=review&limit=1": "queue-review-one.json",
		"/api/requests/page?view=queue&limit=1":               "queue-unfiltered.json",
	}
	aurralHeld = aurralFiles{
		"/api/library?kind=artists&pageSize=1&compact=true":               "library-artists.json",
		"/api/library?kind=albums&pageSize=1&compact=true":                "library-albums.json",
		"/api/library?kind=tracks&pageSize=1&compact=true":                "library-tracks.json",
		"/api/library?kind=albums&status=missing&pageSize=1&compact=true": "library-albums-missing.json",
		"/api/requests/page?view=queue&status=review&limit=1":             "queue-review-two.json",
		"/api/requests/page?view=queue&limit=1":                           "queue-unfiltered.json",
	}
)

// fakeAurral answers from files, and 401 with Aurral's error to a request without the key.
func fakeAurral(t *testing.T, files aurralFiles) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != testKey {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write(aurralTestdata(t, "unauthorized.json"))
			return
		}
		file, ok := files[r.URL.RequestURI()]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(aurralTestdata(t, file))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func aurralTestdata(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile("testdata/aurral/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func aurralAt(t *testing.T, url string, fields ...string) Widget {
	t.Helper()
	w, ok := New(config.Widget{Type: "aurral", Aurral: &config.AurralWidget{Type: "aurral", URL: config.URL(url), Fields: fields}})
	if !ok {
		t.Fatal("aurral is not a known widget")
	}
	return w
}

func TestAurralFetch(t *testing.T) {
	count := func(name string, value float64) Field {
		return Field{Label: "widget.aurral." + name, Value: value, Unit: Count}
	}
	review := func(value float64) Field {
		f := count("review", value)
		f.Warn, f.WarnWords = value > 0, needsAttention
		return f
	}
	defaults := []string{"artists", "queue", "review"}
	all := []string{"artists", "albums", "tracks", "missing", "queue", "review"}
	for _, tc := range []struct {
		name   string
		files  aurralFiles
		fields []string
		want   []Field
	}{
		{"every figure, an empty library: zeros, no warning", aurralIdle, all,
			[]Field{count("artists", 0), count("albums", 0), count("tracks", 0), count("missing", 0), count("queue", 0), review(0)}},
		{"the defaults, nothing to review: no warning", aurralBusy, defaults,
			[]Field{count("artists", 35), count("queue", 32), review(0)}},
		{"every figure", aurralBusy, all,
			[]Field{count("artists", 35), count("albums", 158), count("tracks", 1937), count("missing", 29), count("queue", 32), review(0)}},
		{"one download held for review: a warning", aurralOneHeld, defaults,
			[]Field{count("artists", 35), count("queue", 32), review(1)}},
		{"two downloads held for review: a warning, and the queue still counts them", aurralHeld, defaults,
			[]Field{count("artists", 35), count("queue", 32), review(2)}},
		{"the chosen figures in their order", aurralHeld, []string{"review", "missing"},
			[]Field{review(2), count("missing", 29)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := fakeAurral(t, tc.files)
			got, err := aurralAt(t, srv.URL, tc.fields...).Fetch(context.Background(), testClient(), map[string]string{"api_key": testKey})
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %+v, %v\nwant %+v", got, err, tc.want)
			}
		})
	}
}

func TestAurralWithAWrongKeyIsAnErrorWithoutTheKey(t *testing.T) {
	srv := fakeAurral(t, aurralBusy)
	_, err := aurralAt(t, srv.URL, "artists").Fetch(context.Background(), testClient(), map[string]string{"api_key": requestSecret})
	if want := "aurral: GET " + aurralArtists + ": 401 Unauthorized"; err == nil || err.Error() != want {
		t.Fatalf("got %v, want %q", err, want)
	}
	checkErrorLeaksNothing(t, err)
}

func TestAurralWithAnAnswerWithoutMatchingIsAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"view":"queue","items":[],"total":32}`))
	}))
	t.Cleanup(srv.Close)
	_, err := aurralAt(t, srv.URL, "review").Fetch(context.Background(), testClient(), map[string]string{"api_key": testKey})
	if want := "aurral: GET " + aurralQueue + ": \"matching\" is missing"; err == nil || err.Error() != want {
		t.Fatalf("got %v, want %q", err, want)
	}
}
