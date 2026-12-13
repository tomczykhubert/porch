package widgets

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// testRecipe runs the engine's tests: three figures from two paths, one of them nested and one
// with a threshold.
var testRecipe = recipe{
	name:      "test",
	keyHeader: "X-Test-Key",
	fields: map[string]recipeField{
		"one":   {path: "/api/a", value: []string{"one"}, label: "widget.test.one", unit: Count, warn: moreThan(0)},
		"two":   {path: "/api/a", value: []string{"nested", "two"}, label: "widget.test.two", unit: Count},
		"three": {path: "/api/b", value: []string{"three"}, label: "widget.test.three", unit: Count},
	},
}

// testAnswers are the test app's good answers, by path.
var testAnswers = map[string]string{"/api/a": `{"one":1,"nested":{"two":2}}`, "/api/b": `{"three":3}`}

// testApp answers like the test recipe's app: answers by path, testAnswers for the others, and 401
// without the key in its header.
func testApp(t *testing.T, answers map[string]http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Test-Key") != requestSecret {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if answer, ok := answers[r.URL.Path]; ok {
			answer(w, r)
			return
		}
		body, ok := testAnswers[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func fetchRecipe(t *testing.T, ctx context.Context, url string, shown ...string) ([]Field, error) {
	t.Helper()
	w := recipeWidget{recipe: testRecipe, url: url, shown: shown}
	return w.Fetch(ctx, &http.Client{}, map[string]string{"api_key": requestSecret})
}

// Every way an answer can fail, tested once for every recipe: the widget fails, and its error names
// the request and the key path, never the key, an answer's body or the app's address. The HTTP rows
// overlap request_test.go on purpose: they show the engine adds no leak of its own.
func TestRecipeErrors(t *testing.T) {
	answer := func(status int, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}
	}
	marker := `"` + bodyMarker + `"`
	for _, tc := range []struct {
		name      string
		path      string // the path whose answer is replaced
		answer    http.HandlerFunc
		wantError string
	}{
		{"401", "/api/b", answer(401, `{"message":`+marker+`}`), "test: GET /api/b: 401 Unauthorized"},
		{"403", "/api/b", answer(403, `{"error":`+marker+`}`), "test: GET /api/b: 403 Forbidden"},
		{"500 with a plain-text body", "/api/b", answer(500, bodyMarker), "test: GET /api/b: 500 Internal Server Error"},
		{"an HTML 200, as a login page", "/api/b", answer(200, "<html>"+bodyMarker+"</html>"), "test: GET /api/b: invalid character"},
		{"an answer over 1 MiB", "/api/b", answer(200, `"`+strings.Repeat("a", maxAnswer)+`"`), "test: GET /api/b: the answer is over 1 MiB"},
		{"the value missing", "/api/b", answer(200, `{"other":`+marker+`}`), `test: GET /api/b: "three" is missing`},
		{"the value null", "/api/b", answer(200, `{"three":null}`), `test: GET /api/b: "three" is null, not a number`},
		{"the value text", "/api/b", answer(200, `{"three":`+marker+`}`), `test: GET /api/b: "three" is text, not a number`},
		{"the value text that reads as a number", "/api/b", answer(200, `{"three":"3"}`), `test: GET /api/b: "three" is text, not a number`},
		{"the value true or false", "/api/b", answer(200, `{"three":true}`), `test: GET /api/b: "three" is true or false, not a number`},
		{"the value an object", "/api/b", answer(200, `{"three":{"x":`+marker+`}}`), `test: GET /api/b: "three" is an object, not a number`},
		{"the value a list", "/api/b", answer(200, `{"three":[`+marker+`]}`), `test: GET /api/b: "three" is a list, not a number`},
		{"the way to the value through text", "/api/a", answer(200, `{"one":1,"nested":`+marker+`}`), `test: GET /api/a: "nested" is text, not an object`},
		{"an answer that is not an object", "/api/b", answer(200, `[`+marker+`]`), `test: GET /api/b: the answer is a list, not an object`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := testApp(t, map[string]http.HandlerFunc{tc.path: tc.answer})
			got, err := fetchRecipe(t, context.Background(), srv.URL, "one", "two", "three")
			if err == nil || !strings.HasPrefix(err.Error(), tc.wantError) {
				t.Fatalf("got %+v, %v; want an error starting %q", got, err, tc.wantError)
			}
			checkErrorLeaksNothing(t, err)
		})
	}
}

func TestRecipeStopsAtTheDeadline(t *testing.T) {
	hang := make(chan struct{})
	srv := testApp(t, map[string]http.HandlerFunc{"/api/b": func(http.ResponseWriter, *http.Request) { <-hang }})
	t.Cleanup(func() { close(hang) })

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := fetchRecipe(t, ctx, srv.URL, "one", "three")
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > time.Second {
		t.Fatalf("err %v after %v; want the deadline within 1s", err, time.Since(start))
	}
	checkErrorLeaksNothing(t, err)
}

func TestRecipeShowsTheChosenFiguresInTheirOrder(t *testing.T) {
	one := Field{Label: "widget.test.one", Value: 1, Unit: Count, Warn: true, WarnWords: needsAttention}
	two := Field{Label: "widget.test.two", Value: 2, Unit: Count}
	three := Field{Label: "widget.test.three", Value: 3, Unit: Count}
	for _, tc := range []struct {
		name  string
		shown []string
		want  []Field
	}{
		{"all three, in the menu's order", []string{"one", "two", "three"}, []Field{one, two, three}},
		{"in another order", []string{"three", "one"}, []Field{three, one}},
		{"one figure", []string{"two"}, []Field{two}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := fetchRecipe(t, context.Background(), testApp(t, nil).URL, tc.shown...)
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %+v, %v\nwant %+v", got, err, tc.want)
			}
		})
	}
}

// moreThan(0) marks 1 and not 0; the words for screen readers come with every figure that has a
// threshold.
func TestRecipeThresholdMarksOnlyValuesPastIt(t *testing.T) {
	for _, tc := range []struct {
		body string
		warn bool
	}{
		{`{"one":0,"nested":{"two":2}}`, false},
		{`{"one":1,"nested":{"two":2}}`, true},
	} {
		srv := testApp(t, map[string]http.HandlerFunc{"/api/a": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(tc.body))
		}})
		got, err := fetchRecipe(t, context.Background(), srv.URL, "one")
		if err != nil || len(got) != 1 || got[0].Warn != tc.warn || got[0].WarnWords != needsAttention {
			t.Errorf("%s: got %+v, %v; want warn %v with %q", tc.body, got, err, tc.warn, needsAttention)
		}
	}
}

// Only the paths of the chosen figures are asked, each once however many figures it gives.
func TestRecipeAsksEachChosenPathOnce(t *testing.T) {
	for _, tc := range []struct {
		shown []string
		want  map[string]int32
	}{
		{[]string{"one", "two"}, map[string]int32{"/api/a": 1}},
		{[]string{"three"}, map[string]int32{"/api/b": 1}},
		{[]string{"one", "three", "two"}, map[string]int32{"/api/a": 1, "/api/b": 1}},
	} {
		var mu sync.Mutex
		hits := map[string]int32{}
		count := func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			hits[r.URL.Path]++
			mu.Unlock()
			_, _ = w.Write([]byte(testAnswers[r.URL.Path]))
		}
		srv := testApp(t, map[string]http.HandlerFunc{"/api/a": count, "/api/b": count})
		if _, err := fetchRecipe(t, context.Background(), srv.URL, tc.shown...); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(hits, tc.want) {
			t.Errorf("%v: asked %v, want %v", tc.shown, hits, tc.want)
		}
	}
}

// Two paths are asked at once: each answer waits until both requests have arrived, so an engine
// that asked one after the other would time out here.
func TestRecipeAsksItsPathsAtOnce(t *testing.T) {
	var arrived atomic.Int32
	both := make(chan struct{})
	wait := func(w http.ResponseWriter, r *http.Request) {
		if arrived.Add(1) == 2 {
			close(both)
		}
		select {
		case <-both:
			_, _ = w.Write([]byte(testAnswers[r.URL.Path]))
		case <-time.After(2 * time.Second):
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}
	srv := testApp(t, map[string]http.HandlerFunc{"/api/a": wait, "/api/b": wait})
	if _, err := fetchRecipe(t, context.Background(), srv.URL, "one", "three"); err != nil {
		t.Errorf("the requests did not run at once: %v", err)
	}
}

// The key goes in the recipe's header, never in the address; the paths join a base with a
// sub-path.
func TestRecipeSendsTheKeyOnlyInItsHeader(t *testing.T) {
	var urls []string
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		urls = append(urls, r.URL.String())
		mu.Unlock()
		if r.Header.Get("X-Test-Key") != requestSecret {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(testAnswers[strings.TrimPrefix(r.URL.Path, "/sub")]))
	}))
	t.Cleanup(srv.Close)

	if _, err := fetchRecipe(t, context.Background(), srv.URL+"/sub/", "one", "three"); err != nil {
		t.Fatal(err)
	}
	for _, u := range urls {
		if !strings.HasPrefix(u, "/sub/api/") || strings.Contains(u, requestSecret) {
			t.Errorf("asked %q: want /sub/api/…, without the key", u)
		}
	}
}

func TestRecipePlaceholderHasTheChosenLabelsWithoutValues(t *testing.T) {
	w := recipeWidget{recipe: testRecipe, url: "http://app", shown: []string{"three", "one"}}
	want := []Field{{Label: "widget.test.three", Unit: Count}, {Label: "widget.test.one", Unit: Count}}
	if got := w.Placeholder(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
