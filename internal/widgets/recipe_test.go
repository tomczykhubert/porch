package widgets

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tomczykhubert/porch/internal/config"
	"github.com/tomczykhubert/porch/internal/i18n"
)

// testRecipe runs the engine's tests: six figures from four paths, one of them nested, one with
// a threshold, two that count the items of a list, one of them nested, and a share with a bar.
var testRecipe = recipe{
	name:      "test",
	keyHeader: "X-Test-Key",
	fields: map[string]recipeField{
		"one":   {path: "/api/a", value: []string{"one"}, label: "widget.test.one", unit: Count, warn: moreThan(0)},
		"two":   {path: "/api/a", value: []string{"nested", "two"}, label: "widget.test.two", unit: Count},
		"three": {path: "/api/b", value: []string{"three"}, label: "widget.test.three", unit: Count},
		"four":  {path: "/api/c", count: true, label: "widget.test.four", unit: Count},
		"five":  {path: "/api/d", value: []string{"nested", "list"}, count: true, label: "widget.test.five", unit: Count},
		"six":   {path: "/api/b", value: []string{"three"}, label: "widget.test.six", unit: Percent, bar: true},
	},
}

// testAnswers are the test app's good answers, by path.
var testAnswers = map[string]string{"/api/a": `{"one":1,"nested":{"two":2}}`, "/api/b": `{"three":3}`, "/api/c": `[{"x":1},{"x":2}]`, "/api/d": `{"nested":{"list":[1,2,3]}}`}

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
		{"a counted list that is an object", "/api/c", answer(200, `{"x":`+marker+`}`), "test: GET /api/c: the answer is an object, not a list"},
		{"a counted list that is null", "/api/c", answer(200, `null`), "test: GET /api/c: the answer is null, not a list"},
		{"a counted list that is text", "/api/c", answer(200, marker), "test: GET /api/c: the answer is text, not a list"},
		{"a counted list that is missing", "/api/d", answer(200, `{"nested":{"other":`+marker+`}}`), `test: GET /api/d: "nested" → "list" is missing`},
		{"a counted list that is an object inside an object", "/api/d", answer(200, `{"nested":{"list":{"x":`+marker+`}}}`), `test: GET /api/d: "nested" → "list" is an object, not a list`},
		{"a counted list that is a number", "/api/c", answer(200, `3`), "test: GET /api/c: the answer is a number, not a list"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := testApp(t, map[string]http.HandlerFunc{tc.path: tc.answer})
			got, err := fetchRecipe(t, context.Background(), srv.URL, "one", "two", "three", "four", "five")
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
	four := Field{Label: "widget.test.four", Value: 2, Unit: Count}
	five := Field{Label: "widget.test.five", Value: 3, Unit: Count}
	for _, tc := range []struct {
		name  string
		shown []string
		want  []Field
	}{
		{"all five, in the menu's order", []string{"one", "two", "three", "four", "five"}, []Field{one, two, three, four, five}},
		{"in another order", []string{"four", "three", "one"}, []Field{four, three, one}},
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

// A figure with a bar has it from the placeholder on, and keeps it with its value.
func TestRecipeDrawsABarWhereAFigureHasOne(t *testing.T) {
	w := recipeWidget{recipe: testRecipe, url: testApp(t, nil).URL, shown: []string{"six", "three"}}
	wantPlaceholder := []Field{{Label: "widget.test.six", Unit: Percent, Bar: true}, {Label: "widget.test.three", Unit: Count}}
	if got := w.Placeholder(); !reflect.DeepEqual(got, wantPlaceholder) {
		t.Errorf("placeholder %+v, want %+v", got, wantPlaceholder)
	}
	want := []Field{{Label: "widget.test.six", Value: 3, Unit: Percent, Bar: true}, {Label: "widget.test.three", Value: 3, Unit: Count}}
	if got, err := w.Fetch(context.Background(), &http.Client{}, map[string]string{"api_key": requestSecret}); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v\nwant %+v", got, err, want)
	}
}

// A counted figure is how many items the list holds, whatever the items are: their content is
// never read.
func TestRecipeCountsTheItemsOfAList(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want float64
	}{
		{"an empty list", `[]`, 0},
		{"one item", `[{"x":"` + bodyMarker + `"}]`, 1},
		{"items of any kind", `[1,"a",null,{},[]]`, 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := testApp(t, map[string]http.HandlerFunc{"/api/c": func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(tc.body))
			}})
			got, err := fetchRecipe(t, context.Background(), srv.URL, "four")
			if err != nil || len(got) != 1 || got[0].Value != tc.want {
				t.Errorf("got %+v, %v; want the value %v", got, err, tc.want)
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
		{[]string{"four"}, map[string]int32{"/api/c": 1}},
	} {
		var mu sync.Mutex
		hits := map[string]int32{}
		count := func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			hits[r.URL.Path]++
			mu.Unlock()
			_, _ = w.Write([]byte(testAnswers[r.URL.Path]))
		}
		srv := testApp(t, map[string]http.HandlerFunc{"/api/a": count, "/api/b": count, "/api/c": count})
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
	srv := answersAtOnceApp(t, map[string]string{"/api/a": testAnswers["/api/a"], "/api/b": testAnswers["/api/b"]})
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

// The header carries the key after the recipe's fixed prefix, as is: an app may want a word before
// the key, and a recipe without one sends the key alone.
func TestRecipePutsTheKeyAfterItsPrefix(t *testing.T) {
	for _, tc := range []struct {
		name   string
		prefix string
		want   string
	}{
		{"no prefix: the key alone", "", requestSecret},
		{"a prefix with its space: written before the key", "Token ", "Token " + requestSecret},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got atomic.Value
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got.Store(r.Header.Get("X-Test-Key"))
				_, _ = w.Write([]byte(testAnswers[r.URL.Path]))
			}))
			t.Cleanup(srv.Close)

			r := testRecipe
			r.keyPrefix = tc.prefix
			w := recipeWidget{recipe: r, url: srv.URL, shown: []string{"three"}}
			if _, err := w.Fetch(context.Background(), &http.Client{}, map[string]string{"api_key": requestSecret}); err != nil {
				t.Fatal(err)
			}
			if got.Load() != tc.want {
				t.Errorf("the header was %q, want %q", got.Load(), tc.want)
			}
		})
	}
}

func TestRecipePlaceholderHasTheChosenLabelsWithoutValues(t *testing.T) {
	w := recipeWidget{recipe: testRecipe, url: "http://app", shown: []string{"three", "one"}}
	want := []Field{{Label: "widget.test.three", Unit: Count}, {Label: "widget.test.one", Unit: Count}}
	if got := w.Placeholder(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// recipes lists every recipe by its widget type, for the checks below: a new recipe is added here.
var recipes = map[string]recipe{
	"seerr":         seerr,
	"sonarr":        sonarr,
	"radarr":        radarr,
	"bazarr":        bazarr,
	"paperless":     paperless,
	"cleanuparr":    cleanuparr,
	"sparkyfitness": sparkyfitness,
}

// menu is a widget type's menu of figures, for the checks below: the names on it, and the widget
// showing a choice of them.
type menu struct {
	names  []string // sorted
	widget func(shown []string) Widget
}

// handwrittenMenus lists, by widget type, each handwritten widget that offers a menu. Such a widget
// is added here; recipes join the checks through recipes.
var handwrittenMenus = map[string]menu{
	"alertmanager": {slices.Sorted(maps.Keys(alertmanagerMenu)), func(shown []string) Widget { return alertmanager{shown: shown} }},
	"pbs":          {slices.Sorted(maps.Keys(pbsMenu)), func(shown []string) Widget { return pbs{shown: shown} }},
	"backrest":     {slices.Sorted(maps.Keys(backrestMenu)), func(shown []string) Widget { return backrest{shown: shown} }},
	"jellyfin":     {slices.Sorted(maps.Keys(jellyfinMenu)), func(shown []string) Widget { return jellyfin{shown: shown} }},
}

// menus lists every widget type's menu: the recipes' and the handwritten ones.
func menus() map[string]menu {
	out := maps.Clone(handwrittenMenus)
	for typ, r := range recipes {
		out[typ] = menu{slices.Sorted(maps.Keys(r.fields)), func(shown []string) Widget { return recipeWidget{recipe: r, shown: shown} }}
	}
	return out
}

// Every menu agrees with its config and the locale files: its names are the ones its fields key
// accepts, its defaults are among them, and every label has words. Every widget type whose fields
// key has a menu is a recipe or in handwrittenMenus, so no menu skips these checks.
func TestEveryMenuMatchesItsConfig(t *testing.T) {
	inSchema, inCode := schemaMenus(t), menus()
	for typ := range inSchema {
		if _, ok := inCode[typ]; !ok {
			t.Errorf("%s has a menu of fields but is neither in recipes nor in handwrittenMenus", typ)
		}
	}
	for typ, m := range inCode {
		schema, ok := inSchema[typ]
		if !ok {
			t.Errorf("%s: no widget type of that name has a fields key", typ)
			continue
		}
		if !slices.Equal(m.names, slices.Sorted(slices.Values(schema.names))) {
			t.Errorf("%s: the widget offers %v, the config accepts %v", typ, m.names, schema.names)
		}
		for _, name := range schema.defaults {
			if !slices.Contains(m.names, name) {
				t.Errorf("%s: the default %q is not on the widget's menu", typ, name)
			}
		}
		for _, f := range m.widget(m.names).Placeholder() {
			for _, key := range []string{f.Label, needsAttention} {
				if i18n.T("en", key) == key {
					t.Errorf("%s: %q has no words in the locale files", typ, key)
				}
			}
		}
	}
}

// Every recipe is named after its widget type, sends its key in a header, and asks fixed paths for
// plain keys.
func TestEveryRecipeIsPlain(t *testing.T) {
	for typ, r := range recipes {
		if r.name != typ || r.keyHeader == "" {
			t.Errorf("%s: name %q, key header %q", typ, r.name, r.keyHeader)
		}
		for name, f := range r.fields {
			if !strings.HasPrefix(f.path, "/") || strings.Contains(f.path, "{") || (len(f.value) == 0 && !f.count) {
				t.Errorf("%s.%s: path %q and value %v: want a fixed path and at least one key, unless it counts a list", typ, name, f.path, f.value)
			}
		}
	}
}

type schemaMenu struct{ names, defaults []string }

// schemaMenus reads, by widget type, the names and defaults of the fields key from the published
// config schema.
func schemaMenus(t *testing.T) map[string]schemaMenu {
	t.Helper()
	at := func(v any, keys ...string) any {
		for _, k := range keys {
			v = v.(map[string]any)[k]
		}
		return v
	}
	texts := func(v any) []string {
		var out []string
		for _, s := range v.([]any) {
			out = append(out, s.(string))
		}
		return out
	}
	menus := map[string]schemaMenu{}
	widgets := at(config.Schema(), "properties", "tabs", "items", "properties", "groups", "items",
		"properties", "tiles", "items", "properties", "widget", "oneOf")
	for _, w := range widgets.([]any) {
		props := at(w, "properties").(map[string]any)
		if fields, ok := props["fields"]; ok {
			typ := texts(at(props, "type", "enum"))[0]
			menus[typ] = schemaMenu{names: texts(at(fields, "items", "enum")), defaults: texts(at(fields, "default"))}
		}
	}
	return menus
}
