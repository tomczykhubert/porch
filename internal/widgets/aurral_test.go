package widgets

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/tomczykhubert/porch/internal/config"
)

// The answers in testdata/aurral are written by hand in the key set and order of Aurral 3.4.0's,
// with the totals of a recorded library: a library page is mostly the names of its item.

// aurralFiles names the answer to each request by its path and kind (and the status, for the
// library), or by its path for the queue.
type aurralFiles map[string]string

var (
	aurralIdle = aurralFiles{
		"/api/library?kind=artists":               "library-artists-empty.json",
		"/api/library?kind=albums":                "library-albums-empty.json",
		"/api/library?kind=tracks":                "library-tracks-empty.json",
		"/api/library?kind=albums&status=missing": "library-albums-empty.json",
		"/api/requests/page":                      "queue-empty.json",
	}
	aurralBusy = aurralFiles{
		"/api/library?kind=artists":               "library-artists.json",
		"/api/library?kind=albums":                "library-albums.json",
		"/api/library?kind=tracks":                "library-tracks.json",
		"/api/library?kind=albums&status=missing": "library-albums-missing.json",
		"/api/requests/page":                      "queue-review-none.json",
	}
	aurralOneHeld = aurralFiles{
		"/api/library?kind=artists": "library-artists.json",
		"/api/requests/page":        "queue-review-one.json",
	}
	aurralHeld = aurralFiles{
		"/api/library?kind=artists":               "library-artists.json",
		"/api/library?kind=albums":                "library-albums.json",
		"/api/library?kind=tracks":                "library-tracks.json",
		"/api/library?kind=albums&status=missing": "library-albums-missing.json",
		"/api/requests/page":                      "queue-review-two.json",
	}
)

// fakeAurral answers from files, and 401 with Aurral's error to a request without the key. Like
// Aurral, it counts the whole queue as matching when the status isn't review.
func fakeAurral(t *testing.T, files aurralFiles) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != testKey {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write(aurralTestdata(t, "unauthorized.json"))
			return
		}
		q := r.URL.Query()
		key := r.URL.Path
		if r.URL.Path == "/api/library" {
			key += "?kind=" + q.Get("kind")
			if s := q.Get("status"); s != "" {
				key += "&status=" + s
			}
		}
		file, ok := files[key]
		if !ok {
			http.NotFound(w, r)
			return
		}
		body := aurralTestdata(t, file)
		if r.URL.Path == "/api/requests/page" && q.Get("status") != "review" {
			body = aurralMatchingEverything(t, body)
		}
		_, _ = w.Write(body)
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

func aurralMatchingEverything(t *testing.T, body []byte) []byte {
	t.Helper()
	var page map[string]any
	if err := json.Unmarshal(body, &page); err != nil {
		t.Fatal(err)
	}
	page["matching"] = page["total"]
	out, err := json.Marshal(page)
	if err != nil {
		t.Fatal(err)
	}
	return out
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
		{"two downloads held for review: a warning, and the queue still counts them", aurralHeld, defaults,
			[]Field{count("artists", 35), count("queue", 32), review(2)}},
		{"one download held for review: a warning", aurralOneHeld, defaults,
			[]Field{count("artists", 35), count("queue", 32), review(1)}},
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

func TestAurralAsksTheQueueOnceForQueueAndReview(t *testing.T) {
	var queue atomic.Int32
	srv := fakeAurral(t, aurralHeld)
	counted := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/requests/page" {
			queue.Add(1)
		}
		srv.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(counted.Close)
	if _, err := aurralAt(t, counted.URL, "queue", "review").Fetch(context.Background(), testClient(), map[string]string{"api_key": testKey}); err != nil {
		t.Fatal(err)
	}
	if n := queue.Load(); n != 1 {
		t.Errorf("asked the queue %d times, want 1", n)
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

// Aurral's library views: a kind it doesn't know is an error, but a status it doesn't know is
// ignored, so a misspelt status would count the whole library. Only these two statuses are asked.
func TestAurralAsksOnlyStatusesItKnows(t *testing.T) {
	known := map[string]map[string]bool{"/api/library": {"missing": true}, "/api/requests/page": {"review": true}}
	for name, f := range aurral.fields {
		u, err := url.Parse(f.path)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		statuses, ok := known[u.Path]
		if !ok {
			t.Errorf("%s asks %q: want a path Aurral 3.0 has", name, f.path)
			continue
		}
		if s := u.Query().Get("status"); s != "" && !statuses[s] {
			t.Errorf("%s asks %q: want a status Aurral 3.0 knows", name, f.path)
		}
	}
	if q := aurral.fields["review"].path; q != aurral.fields["queue"].path || parsedURL(q).Query().Get("status") != "review" {
		t.Errorf("review asks %q, and queue %q: want one request with status=review", q, aurral.fields["queue"].path)
	}
}

func parsedURL(raw string) *url.URL {
	parsed, _ := url.Parse(raw)
	return parsed
}
