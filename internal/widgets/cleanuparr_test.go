package widgets

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/tomczykhubert/porch/internal/config"
)

// fakeCleanuparr answers like Cleanuparr from a file in testdata/cleanuparr: 401 with no body and no
// Content-Type, as recorded, unless the key is in X-Api-Key and no Authorization header comes with
// it (Cleanuparr checks one or the other, never both), and 400 unless the window is the 168 hours
// the widget fixes. It returns the server and the raw queries it was asked with.
func fakeCleanuparr(t *testing.T, file string) (*httptest.Server, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var queries []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		queries = append(queries, r.URL.RawQuery)
		mu.Unlock()
		if r.URL.Path != "/api/v2/stats" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("X-Api-Key") != testKey || r.Header.Get("Authorization") != "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.RawQuery != "hours=168" {
			http.Error(w, "unexpected query "+r.URL.RawQuery, http.StatusBadRequest)
			return
		}
		body, err := os.ReadFile("testdata/cleanuparr/" + file)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), queries...)
	}
}

func cleanuparrAt(t *testing.T, srv *httptest.Server, fields ...string) Widget {
	t.Helper()
	w, ok := New(config.Widget{Type: "cleanuparr", Cleanuparr: &config.CleanuparrWidget{Type: "cleanuparr", URL: config.URL(srv.URL), Fields: fields}})
	if !ok {
		t.Fatal("cleanuparr is not a known widget")
	}
	return w
}

func TestCleanuparrFetch(t *testing.T) {
	count := func(name string, value float64) Field {
		return Field{Label: "widget.cleanuparr." + name, Value: value, Unit: Count}
	}
	all := []string{"removed", "strikes", "recovered", "cleaned", "searches", "events"}
	for _, tc := range []struct {
		name   string
		file   string
		fields []string
		want   []Field
	}{
		{"the defaults, over a busy week", "stats.json", []string{"removed", "strikes", "cleaned"},
			[]Field{count("removed", 14), count("strikes", 190), count("cleaned", 11)}},
		{"every figure, each from its own number", "stats.json", all,
			[]Field{count("removed", 14), count("strikes", 190), count("recovered", 29), count("cleaned", 11), count("searches", 17), count("events", 275)}},
		{"a quiet week, as recorded: zeros, no warning", "stats-quiet.json", all,
			[]Field{count("removed", 0), count("strikes", 0), count("recovered", 0), count("cleaned", 0), count("searches", 0), count("events", 0)}},
		{"the chosen figures in their order", "stats.json", []string{"events", "removed"},
			[]Field{count("events", 275), count("removed", 14)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv, _ := fakeCleanuparr(t, tc.file)
			got, err := cleanuparrAt(t, srv, tc.fields...).Fetch(context.Background(), testClient(), map[string]string{"api_key": testKey})
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %+v, %v\nwant %+v", got, err, tc.want)
			}
		})
	}
}

// The figures are of a rolling 7 days, and their labels say so: the window is sent every time, so a
// change of Cleanuparr's default cannot change what they mean.
func TestCleanuparrAsksForSevenDaysInOneRequest(t *testing.T) {
	srv, queries := fakeCleanuparr(t, "stats.json")
	_, err := cleanuparrAt(t, srv, "removed", "strikes", "cleaned").Fetch(context.Background(), testClient(), map[string]string{"api_key": testKey})
	if err != nil {
		t.Fatal(err)
	}
	if got := queries(); !reflect.DeepEqual(got, []string{"hours=168"}) {
		t.Errorf("asked with the queries %q, want one request for hours=168 and nothing else", got)
	}
}

// The key goes in X-Api-Key and nowhere else: Cleanuparr answers 401 to a request with an
// Authorization header even beside the right key, and a key in the query would be printed by logs.
func TestCleanuparrSendsTheKeyOnlyInItsHeader(t *testing.T) {
	var header http.Header
	var rawQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header, rawQuery = r.Header.Clone(), r.URL.RawQuery
		_, _ = w.Write([]byte(`{"removals":{"total":1}}`))
	}))
	t.Cleanup(srv.Close)
	if _, err := cleanuparrAt(t, srv, "removed").Fetch(context.Background(), testClient(), map[string]string{"api_key": testKey}); err != nil {
		t.Fatal(err)
	}
	if got := header.Get("X-Api-Key"); got != testKey {
		t.Errorf("X-Api-Key is %q, want the key", got)
	}
	if got := header.Get("Authorization"); got != "" {
		t.Errorf("Authorization is %q, want none", got)
	}
	if strings.Contains(strings.ToLower(rawQuery), "apikey") || strings.Contains(rawQuery, testKey) {
		t.Errorf("the query %q holds the key", rawQuery)
	}
}

func TestCleanuparrWithAWrongKeyIsAnErrorWithoutTheKey(t *testing.T) {
	srv, _ := fakeCleanuparr(t, "stats.json")
	_, err := cleanuparrAt(t, srv, "removed").Fetch(context.Background(), testClient(), map[string]string{"api_key": "wrong-key"})
	if err == nil || !strings.Contains(err.Error(), "401 Unauthorized") {
		t.Fatalf("got %v, want an error naming the 401", err)
	}
	for _, leak := range []string{"wrong-key", "http://"} {
		if strings.Contains(err.Error(), leak) {
			t.Errorf("error %q contains %q", err, leak)
		}
	}
}

// A figure missing from the answer fails the widget: a zero shown for it would look true.
func TestCleanuparrFigureMissingFailsTheWidget(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"removals":{"total":1},"strikes":{"total":2}}`))
	}))
	t.Cleanup(srv.Close)
	_, err := cleanuparrAt(t, srv, "removed", "recovered").Fetch(context.Background(), testClient(), map[string]string{"api_key": testKey})
	if err == nil || !strings.Contains(err.Error(), `"strikes" → "recovered" is missing`) {
		t.Errorf("got %v, want an error naming strikes → recovered", err)
	}
}
