package widgets

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tomczykhubert/porch/internal/config"
)

func jellyfinAt(t *testing.T, url string, fields ...string) Widget {
	t.Helper()
	w, ok := New(config.Widget{Type: "jellyfin", Jellyfin: &config.JellyfinWidget{
		Type: "jellyfin", URL: config.URL(url), Fields: fields}})
	if !ok {
		t.Fatal("jellyfin is not a known widget")
	}
	return w
}

// jellyfinPlaying is a session with an item on, paused or not, as Jellyfin writes one in part.
func jellyfinPlaying(paused bool) string {
	state := "false"
	if paused {
		state = "true"
	}
	return `{"PlayState":{"CanSeek":true,"IsPaused":` + state + `,"PlayMethod":"DirectPlay"},"NowPlayingItem":{"Type":"Movie"},"DeviceName":"TV"}`
}

// jellyfinIdle is a session with nothing on.
const jellyfinIdle = `{"PlayState":{"CanSeek":false,"IsPaused":false},"DeviceName":"Phone"}`

func TestJellyfinFetch(t *testing.T) {
	sessions := readFile(t, "testdata/jellyfin/sessions.json")
	counts := readFile(t, "testdata/jellyfin/items-counts.json")
	field := func(name string, n float64) Field {
		return Field{Label: "widget.jellyfin." + name, Value: n, Unit: Count}
	}
	defaults := []string{"playing", "movies", "episodes"}
	for _, tc := range []struct {
		name     string
		sessions string
		counts   string
		fields   []string
		want     []Field
	}{
		{"one playing, one paused, one with nothing on: the paused one is not playing", sessions, counts, defaults,
			[]Field{field("playing", 1), field("movies", 412), field("episodes", 2186)}},
		{"playing and paused apart", sessions, "", []string{"paused", "playing"},
			[]Field{field("paused", 1), field("playing", 1)}},
		{"nothing playing: Jellyfin lists no sessions", `[]`, counts, defaults,
			[]Field{field("playing", 0), field("movies", 412), field("episodes", 2186)}},
		{"only sessions with nothing on", `[` + jellyfinIdle + `,` + jellyfinIdle + `]`, "", []string{"playing", "paused"},
			[]Field{field("playing", 0), field("paused", 0)}},
		{"an item of null is nothing on", `[{"NowPlayingItem":null,"PlayState":{"IsPaused":false}}]`, "", []string{"playing"},
			[]Field{field("playing", 0)}},
		{"each device playing counts: two streams of one user are two",
			`[` + jellyfinPlaying(false) + `,` + jellyfinPlaying(false) + `,` + jellyfinPlaying(true) + `]`, "", []string{"playing", "paused"},
			[]Field{field("playing", 2), field("paused", 1)}},
		{"every library figure, in another order", "", counts,
			[]string{"collections", "music_videos", "books", "songs", "albums", "series"},
			[]Field{field("collections", 14), field("music_videos", 23), field("books", 61), field("songs", 5873), field("albums", 498), field("series", 37)}},
		{"counts of 0 are figures", "", `{"MovieCount":0,"EpisodeCount":0}`, []string{"movies", "episodes"},
			[]Field{field("movies", 0), field("episodes", 0)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv, _ := recordingApp(t, map[string]string{jellyfinSessionsPath: tc.sessions, jellyfinCountsPath: tc.counts})
			got, err := jellyfinAt(t, srv.URL, tc.fields...).Fetch(context.Background(), testClient(), nil)
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %+v, %v\nwant %+v", got, err, tc.want)
			}
		})
	}
}

// Every way an answer can fail fails the widget, with an error that says why and never holds the
// key, an answer's body or the address: a missing count is never a 0 shown as if it were true.
func TestJellyfinFetchErrors(t *testing.T) {
	const sessionsError = "jellyfin: GET /Sessions: "
	const countsError = "jellyfin: GET /Items/Counts: "
	marker := `"` + bodyMarker + `"`
	for _, tc := range []struct {
		name      string
		status    int
		answer    string
		fields    []string
		wantError string
	}{
		{"a wrong key: Jellyfin answers 401 with no body", 401, "", []string{"playing"}, sessionsError + "401 Unauthorized"},
		{"a wrong key, for the counts", 401, "", []string{"movies"}, countsError + "401 Unauthorized"},
		{"a redirect, as to a login page", 302, "", []string{"playing"}, sessionsError + "302 Found"},
		{"an HTML 200, as a login page", 200, "<html>" + bodyMarker + "</html>", []string{"playing"}, sessionsError + "invalid character"},
		{"sessions of null", 200, `null`, []string{"playing"}, sessionsError + "the answer is null, not a list of sessions"},
		{"sessions as an object", 200, `{"Items":[` + marker + `]}`, []string{"paused"}, sessionsError + "json: cannot unmarshal object"},
		{"an item on without its play state", 200, `[{"NowPlayingItem":{"Name":` + marker + `}}]`, []string{"playing"},
			sessionsError + "a session with an item on lacks its play state"},
		{"an item on without IsPaused", 200, `[{"NowPlayingItem":{},"PlayState":{"PlayMethod":` + marker + `}}]`, []string{"paused"},
			sessionsError + "a session with an item on lacks its play state"},
		{"a count missing", 200, `{"MovieCount":1}`, []string{"movies", "episodes"}, countsError + `"EpisodeCount" is missing`},
		{"a count of null", 200, `{"MovieCount":null}`, []string{"movies"}, countsError + `"MovieCount" is null, not a number`},
		{"a count as text", 200, `{"MovieCount":` + marker + `}`, []string{"movies"}, countsError + `"MovieCount" is text, not a number`},
		{"counts as a list", 200, `[` + marker + `]`, []string{"movies"}, countsError + "the answer is a list, not an object"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.status == http.StatusFound {
					w.Header().Set("Location", "/web/")
				}
				w.WriteHeader(tc.status) // as Jellyfin's 401: no body, no Content-Type
				_, _ = w.Write([]byte(tc.answer))
			}))
			t.Cleanup(srv.Close)
			got, err := jellyfinAt(t, srv.URL, tc.fields...).Fetch(context.Background(), testClient(), map[string]string{"api_key": requestSecret})
			if err == nil || !strings.HasPrefix(err.Error(), tc.wantError) {
				t.Fatalf("got %+v, %v; want an error starting %q", got, err, tc.wantError)
			}
			checkErrorLeaksNothing(t, err)
		})
	}
}

// One failed request of two fails the whole widget, and when both fail, the error is always the
// sessions'.
func TestJellyfinFailsWhenOneOfItsRequestsFails(t *testing.T) {
	for _, tc := range []struct {
		name      string
		refuse    []string // paths answered with 401
		wantError string
	}{
		{"the counts refused, the sessions answered", []string{jellyfinCountsPath}, "jellyfin: GET /Items/Counts: 401 Unauthorized"},
		{"the sessions refused, the counts answered", []string{jellyfinSessionsPath}, "jellyfin: GET /Sessions: 401 Unauthorized"},
		{"both refused", []string{jellyfinSessionsPath, jellyfinCountsPath}, "jellyfin: GET /Sessions: 401 Unauthorized"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if slices.Contains(tc.refuse, r.URL.Path) {
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				_, _ = w.Write([]byte(map[string]string{jellyfinSessionsPath: `[]`, jellyfinCountsPath: `{"MovieCount":1}`}[r.URL.Path]))
			}))
			t.Cleanup(srv.Close)
			for range 5 { // the requests finish in any order; the error must not depend on it
				got, err := jellyfinAt(t, srv.URL, "playing", "movies").Fetch(context.Background(), testClient(), nil)
				if err == nil || err.Error() != tc.wantError {
					t.Fatalf("got %+v, %v; want the error %q", got, err, tc.wantError)
				}
			}
		})
	}
}

// Each refresh asks only for the answers the shown figures read, with no query: the sessions for
// playing and paused, the counts for the libraries. The server's version is never asked.
func TestJellyfinAsksOnlyWhatTheChosenFiguresNeed(t *testing.T) {
	for _, tc := range []struct {
		fields []string
		want   []string
	}{
		{[]string{"playing", "paused"}, []string{jellyfinSessionsPath}},
		{[]string{"movies", "series", "songs"}, []string{jellyfinCountsPath}},
		{[]string{"playing", "movies", "episodes"}, []string{jellyfinCountsPath, jellyfinSessionsPath}},
	} {
		t.Run(strings.Join(tc.fields, ","), func(t *testing.T) {
			srv, asked := recordingApp(t, map[string]string{
				jellyfinSessionsPath: `[]`,
				jellyfinCountsPath:   readFile(t, "testdata/jellyfin/items-counts.json"),
			})
			if _, err := jellyfinAt(t, srv.URL, tc.fields...).Fetch(context.Background(), testClient(), nil); err != nil {
				t.Fatal(err)
			}
			var paths []string
			for _, r := range asked() {
				if r.URL.RawQuery != "" {
					t.Errorf("%s asked with the query %q", r.URL.Path, r.URL.RawQuery)
				}
				paths = append(paths, r.URL.Path)
			}
			if slices.Sort(paths); !slices.Equal(paths, tc.want) {
				t.Errorf("asked %v, want %v", paths, tc.want)
			}
		})
	}
}

// The two requests are made at once: each answer waits until both have arrived, so a widget that
// asked one after the other would time out here.
func TestJellyfinAsksItsAnswersAtOnce(t *testing.T) {
	answers := map[string]string{jellyfinSessionsPath: `[]`, jellyfinCountsPath: `{"MovieCount":1}`}
	var arrived atomic.Int32
	both := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if arrived.Add(1) == int32(len(answers)) {
			close(both)
		}
		select {
		case <-both:
			_, _ = w.Write([]byte(answers[r.URL.Path]))
		case <-time.After(2 * time.Second):
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	t.Cleanup(srv.Close)
	if _, err := jellyfinAt(t, srv.URL, "playing", "movies").Fetch(context.Background(), testClient(), nil); err != nil {
		t.Errorf("the requests did not run at once: %v", err)
	}
}

// The key goes in Authorization with Jellyfin's MediaBrowser scheme, never in the address or in a
// legacy header, which Jellyfin refuses by default from 12.0.
func TestJellyfinSendsTheKeyOnlyInItsHeader(t *testing.T) {
	srv, asked := recordingApp(t, map[string]string{jellyfinSessionsPath: `[]`, jellyfinCountsPath: `{"MovieCount":1}`})
	if _, err := jellyfinAt(t, srv.URL, "playing", "movies").Fetch(context.Background(), testClient(), map[string]string{"api_key": requestSecret}); err != nil {
		t.Fatal(err)
	}
	for _, r := range asked() {
		if got := r.Header.Get("Authorization"); got != `MediaBrowser Token="`+requestSecret+`"` {
			t.Errorf("%s: Authorization %q", r.URL.Path, got)
		}
		for _, legacy := range []string{"X-Emby-Token", "X-Emby-Authorization", "X-MediaBrowser-Token"} {
			if got := r.Header.Get(legacy); got != "" {
				t.Errorf("%s: %s %q", r.URL.Path, legacy, got)
			}
		}
		if strings.Contains(r.URL.String(), requestSecret) {
			t.Errorf("the address %q holds the key", r.URL)
		}
	}
}

func TestJellyfinPlaceholderHasTheChosenLabelsWithoutValues(t *testing.T) {
	want := []Field{
		{Label: "widget.jellyfin.episodes", Unit: Count},
		{Label: "widget.jellyfin.paused", Unit: Count},
	}
	if got := jellyfinAt(t, "http://jellyfin", "episodes", "paused").Placeholder(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
