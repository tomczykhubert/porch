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

// sparkyRequest is what the fake SparkyFitness was asked: the path, the query and the headers.
type sparkyRequest struct {
	path, query string
	header      http.Header
}

// fakeSparkyFitness answers like SparkyFitness with a file from testdata/sparkyfitness at its
// dashboard path, 401 with the recorded body to a request without the key in X-Api-Key, and 500,
// as SparkyFitness does for a date it cannot read, to any query. asked records every request.
func fakeSparkyFitness(t *testing.T, file string) (*httptest.Server, func() []sparkyRequest) {
	t.Helper()
	var mu sync.Mutex
	var asked []sparkyRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, sparkyRequest{r.URL.Path, r.URL.RawQuery, r.Header.Clone()})
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		switch {
		case r.Header.Get("X-Api-Key") != testKey:
			w.WriteHeader(http.StatusUnauthorized)
			body, _ := os.ReadFile("testdata/sparkyfitness/401.json")
			_, _ = w.Write(body)
		case r.URL.RawQuery != "":
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":"Internal Server Error"}`))
		case r.URL.Path != "/api/dashboard/stats":
			http.NotFound(w, r)
		default:
			body, err := os.ReadFile("testdata/sparkyfitness/" + file)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write(body)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, func() []sparkyRequest { mu.Lock(); defer mu.Unlock(); return asked }
}

func sparkyFitnessAt(t *testing.T, srv *httptest.Server, fields ...string) Widget {
	t.Helper()
	w, ok := New(config.Widget{Type: "sparkyfitness", SparkyFitness: &config.SparkyFitnessWidget{
		Type: "sparkyfitness", URL: config.URL(srv.URL), Fields: fields}})
	if !ok {
		t.Fatal("sparkyfitness is not a known widget")
	}
	return w
}

func TestSparkyFitnessFetch(t *testing.T) {
	kcal := func(name string, value float64) Field {
		return Field{Label: "widget.sparkyfitness." + name, Value: value, Unit: Kcal}
	}
	progress := func(value float64) Field {
		return Field{Label: "widget.sparkyfitness.progress", Value: value, Unit: Percent, Bar: true}
	}
	steps := func(value float64) Field {
		return Field{Label: "widget.sparkyfitness.steps", Value: value, Unit: Count}
	}
	defaults := []string{"eaten", "remaining", "progress"}
	for _, tc := range []struct {
		name   string
		file   string
		fields []string
		want   []Field
	}{
		{"a day with food, the defaults", "stats-food-day.json", defaults,
			[]Field{kcal("eaten", 1240), kcal("remaining", 960), progress(56)}},
		{"a day with food, the rest of the menu", "stats-food-day.json", []string{"steps", "burned", "net"},
			[]Field{steps(0), kcal("burned", 0), kcal("net", 1240)}},
		{"a day with nothing logged: what remains is the goal", "stats-empty-day.json", defaults,
			[]Field{kcal("eaten", 0), kcal("remaining", 2000), progress(0)}},
		{"food and steps, in the chosen order", "stats-food-and-steps.json", []string{"net", "steps", "burned"},
			[]Field{kcal("net", 1003), steps(8000), kcal("burned", 237)}},
		{"past the goal: below 0 left, above 100% eaten, and no warning", "stats-over-goal.json", defaults,
			[]Field{kcal("eaten", 2400), kcal("remaining", -400), progress(120)}},
		{"more burned than eaten: a net below 0", "stats-burned-more.json", []string{"eaten", "burned", "net"},
			[]Field{kcal("eaten", 0), kcal("burned", 1700), kcal("net", -1700)}},
		{"every figure 0, read as 0", "stats-zero.json", []string{"remaining", "progress", "net"},
			[]Field{kcal("remaining", 0), progress(0), kcal("net", 0)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv, _ := fakeSparkyFitness(t, tc.file)
			got, err := sparkyFitnessAt(t, srv, tc.fields...).Fetch(context.Background(), testClient(), map[string]string{"api_key": testKey})
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %+v, %v\nwant %+v", got, err, tc.want)
			}
		})
	}
}

// The key alone says whose figures they are: Porch sends it in X-Api-Key and nothing else that
// could name another user (no cookie, no on-behalf-of header), and asks one fixed path with no
// query, so never a date, which SparkyFitness takes as given and fails on (500) when it cannot
// read it. One request serves every figure.
func TestSparkyFitnessAsksOnlyWithTheKeyAndNoQuery(t *testing.T) {
	srv, asked := fakeSparkyFitness(t, "stats-food-day.json")
	w := sparkyFitnessAt(t, srv, "eaten", "steps", "net")
	if _, err := w.Fetch(context.Background(), testClient(), map[string]string{"api_key": testKey}); err != nil {
		t.Fatal(err)
	}
	requests := asked()
	if len(requests) != 1 {
		t.Fatalf("%d requests, want 1", len(requests))
	}
	r := requests[0]
	if r.path != "/api/dashboard/stats" || r.query != "" {
		t.Errorf("asked %s?%s, want /api/dashboard/stats with no query", r.path, r.query)
	}
	for name := range r.header {
		switch http.CanonicalHeaderKey(name) {
		case "X-Api-Key", "Accept", "Accept-Encoding", "User-Agent":
		default:
			t.Errorf("sent header %s; only the key may say who is asking", name)
		}
	}
}

func TestSparkyFitnessWithAWrongKeyIsAnErrorWithoutTheKeyOrTheAnswer(t *testing.T) {
	srv, _ := fakeSparkyFitness(t, "stats-food-day.json")
	_, err := sparkyFitnessAt(t, srv, "eaten").Fetch(context.Background(), testClient(), map[string]string{"api_key": "wrong-key"})
	if err == nil || err.Error() != "sparkyfitness: GET /api/dashboard/stats: 401 Unauthorized" {
		t.Fatalf("got %v, want the 401 named with the path alone", err)
	}
	for _, leak := range []string{"wrong-key", "Authentication required", "http://"} {
		if strings.Contains(err.Error(), leak) {
			t.Errorf("error %q contains %q", err, leak)
		}
	}
}
