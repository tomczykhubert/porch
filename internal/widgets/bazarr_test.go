package widgets

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/tomczykhubert/porch/internal/config"
)

// bazarrUnauthorized is the start of the recorded body of Bazarr's answer to a wrong or missing key.
const bazarrUnauthorized = `{"message":"The server could not verify that you are authorized to access the URL requested."}`

// bazarrQueries is the query each path is asked with; a path not listed has none.
var bazarrQueries = map[string]string{"/api/episodes/wanted": "length=1", "/api/movies/wanted": "length=1"}

// fakeBazarr answers like Bazarr from the files in testdata/bazarr, by path, with the query the widget fixes,
// and 401 with a JSON body to a request without the key. A path without a file is 404.
func fakeBazarr(t *testing.T, files map[string]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-KEY") != testKey {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(bazarrUnauthorized))
			return
		}
		// The wanted lists must be asked with a length of 1: without it Bazarr answers every item.
		if want := bazarrQueries[r.URL.Path]; r.URL.RawQuery != want {
			http.Error(w, "unexpected query "+r.URL.RawQuery, http.StatusBadRequest)
			return
		}
		body, err := os.ReadFile("testdata/bazarr/" + files[r.URL.Path])
		if err != nil {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func bazarrAt(t *testing.T, srv *httptest.Server, fields ...string) Widget {
	t.Helper()
	w, ok := New(config.Widget{Type: "bazarr", Bazarr: &config.BazarrWidget{Type: "bazarr", URL: config.URL(srv.URL), Fields: fields}})
	if !ok {
		t.Fatal("bazarr is not a known widget")
	}
	return w
}

func TestBazarrFetch(t *testing.T) {
	count := func(name string, value float64) Field {
		return Field{Label: "widget.bazarr." + name, Value: value, Unit: Count}
	}
	// health has a threshold: the words come with it, amber or not.
	health := func(value float64) Field {
		f := count("health", value)
		f.Warn, f.WarnWords = value > 0, needsAttention
		return f
	}
	all := []string{"episode_subtitles", "movie_subtitles", "health", "providers", "announcements", "episodes", "movies"}
	recorded := map[string]string{
		"/api/badges": "badges.json", "/api/episodes/wanted": "episodes-wanted.json", "/api/movies/wanted": "movies-wanted.json",
	}
	zero := map[string]string{
		"/api/badges": "badges-zero.json", "/api/episodes/wanted": "episodes-wanted-zero.json", "/api/movies/wanted": "movies-wanted-zero.json",
	}
	busy := map[string]string{
		"/api/badges": "badges-busy.json", "/api/episodes/wanted": "episodes-wanted-busy.json", "/api/movies/wanted": "movies-wanted-busy.json",
	}

	for _, tc := range []struct {
		name   string
		files  map[string]string
		fields []string
		want   []Field
	}{
		{"the defaults, as recorded", recorded, []string{"episode_subtitles", "movie_subtitles", "health"},
			[]Field{count("episode_subtitles", 145), count("movie_subtitles", 1), health(0)}},
		{"every figure, as recorded", recorded, all,
			[]Field{count("episode_subtitles", 145), count("movie_subtitles", 1), health(0), count("providers", 0), count("announcements", 0), count("episodes", 144), count("movies", 1)}},
		{"a new Bazarr: every figure 0, none amber", zero, all,
			[]Field{count("episode_subtitles", 0), count("movie_subtitles", 0), health(0), count("providers", 0), count("announcements", 0), count("episodes", 0), count("movies", 0)}},
		{"a busy Bazarr: a health entry is amber, the rest are not", busy, all,
			[]Field{count("episode_subtitles", 312), count("movie_subtitles", 9), health(1), count("providers", 2), count("announcements", 3), count("episodes", 201), count("movies", 7)}},
		{"the chosen figures in their order", busy, []string{"health", "providers"},
			[]Field{health(1), count("providers", 2)}},
		{"items and tracks are different figures", recorded, []string{"episodes", "episode_subtitles"},
			[]Field{count("episodes", 144), count("episode_subtitles", 145)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := fakeBazarr(t, tc.files)
			got, err := bazarrAt(t, srv, tc.fields...).Fetch(context.Background(), testClient(), map[string]string{"api_key": testKey})
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %+v, %v\nwant %+v", got, err, tc.want)
			}
		})
	}
}

func TestBazarrWithAWrongKeyIsAnErrorWithoutTheKey(t *testing.T) {
	srv := fakeBazarr(t, map[string]string{"/api/badges": "badges.json"})
	_, err := bazarrAt(t, srv, "episode_subtitles", "health").Fetch(context.Background(), testClient(), map[string]string{"api_key": "wrong-key"})
	if err == nil || !strings.Contains(err.Error(), "401 Unauthorized") {
		t.Fatalf("got %v, want an error naming the 401", err)
	}
	for _, leak := range []string{"wrong-key", "could not verify", "http://"} {
		if strings.Contains(err.Error(), leak) {
			t.Errorf("error %q contains %q", err, leak)
		}
	}
}
