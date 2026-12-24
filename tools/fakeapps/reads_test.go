package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/tomczykhubert/porch/internal/config"
	"github.com/tomczykhubert/porch/internal/widgets"
)

// What a widget reads is found by experiment, so no list of it has to be kept: the widget fetches
// from the recorded answers with one key taken out, and it reads that key if its figures change or
// it fails.

// read is a place in an app's answer that a widget reads.
type read struct {
	method, path string
	keys         []string // from the answer down; none for the answer itself
	types        []string // the JSON types recorded there, by their names in OpenAPI
}

// eachItem is the step from a list to its items.
const eachItem = "[]"

// readsOf lists what w reads from the fake app its address names, a key after the one that holds
// it. It is empty when w gets no figures there, as on the example's app that is down on purpose.
func readsOf(w config.Widget, key string, app http.Handler) []read {
	all := newRecording(app, "", nil)
	figures, ok := all.figures(w, key)
	if !ok {
		return nil
	}
	var reads []read
	var visit func(request string, keys []string)
	visit = func(request string, keys []string) {
		values := valuesAt(all.answers[request], keys)
		method, path, _ := strings.Cut(request, " ")
		reads = append(reads, read{method, path, keys, jsonTypes(values)})
		for _, step := range stepsDown(values) {
			next := append(slices.Clone(keys), step)
			if step != eachItem {
				if without, _ := newRecording(app, request, next).figures(w, key); without == figures {
					continue
				}
			}
			visit(request, next)
		}
	}
	for _, request := range slices.Sorted(maps.Keys(all.answers)) {
		visit(request, nil)
	}
	return reads
}

// recording is a transport that answers a widget from the fake apps, without a network, and keeps
// the answers. It leaves the key at cut out of the answers to one request.
type recording struct {
	app     http.Handler
	request string // method and path, as in answers; "" to cut nothing
	cut     []string

	base    string // the path of the widget's url, which is not part of the app's API
	mu      sync.Mutex
	answers map[string]any
}

func newRecording(app http.Handler, request string, cut []string) *recording {
	return &recording{app: app, request: request, cut: cut, answers: map[string]any{}}
}

// figures is everything w's tile and the rest of its menu show, or why they show nothing, as text
// to compare; ok is whether the tile has its figures.
func (r *recording) figures(w config.Widget, key string) (text string, ok bool) {
	if u, err := url.Parse(w.Address()); err == nil {
		r.base = u.Path
	}
	secrets := map[string]string{}
	for name := range w.Secrets() {
		secrets[name] = key
	}
	client := &http.Client{Transport: r}
	var tileErr, menuErr error
	var shown, rest []widgets.Field
	if tile, known := widgets.New(w); known {
		shown, tileErr = tile.Fetch(context.Background(), client, secrets)
	}
	if menu, more := widgets.NewMenu(w); more {
		rest, menuErr = menu.Fetch(context.Background(), client, secrets)
	}
	return fmt.Sprint(shown, tileErr, rest, menuErr), len(shown) > 0
}

func (r *recording) RoundTrip(req *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	r.app.ServeHTTP(rec, req)
	res := rec.Result()
	var answer any
	if res.StatusCode != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &answer) != nil {
		return res, nil
	}
	request := req.Method + " " + strings.TrimPrefix(req.URL.Path, r.base)
	if request == r.request {
		cutKey(answer, r.cut)
	}
	r.mu.Lock()
	r.answers[request] = answer
	r.mu.Unlock()
	body, err := json.Marshal(answer)
	res.Body = io.NopCloser(bytes.NewReader(body))
	return res, err
}

func cutKey(answer any, keys []string) {
	last := len(keys) - 1
	for _, holder := range valuesAt(answer, keys[:last]) {
		if object, ok := holder.(map[string]any); ok {
			delete(object, keys[last])
		}
	}
}

// valuesAt lists the values at keys: more than one below a list.
func valuesAt(value any, keys []string) []any {
	if len(keys) == 0 {
		return []any{value}
	}
	var values []any
	switch v := value.(type) {
	case map[string]any:
		if child, ok := v[keys[0]]; ok {
			values = valuesAt(child, keys[1:])
		}
	case []any:
		for _, item := range v {
			values = append(values, valuesAt(item, keys[1:])...)
		}
	}
	return values
}

// stepsDown lists the keys of the objects among values, and eachItem when one is a list with items.
func stepsDown(values []any) []string {
	steps := map[string]bool{}
	for _, value := range values {
		switch v := value.(type) {
		case map[string]any:
			for key := range v {
				steps[key] = true
			}
		case []any:
			if len(v) > 0 {
				steps[eachItem] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(steps))
}

func jsonTypes(values []any) []string {
	types := map[string]bool{}
	for _, value := range values {
		switch value.(type) {
		case nil:
			types["null"] = true
		case bool:
			types["boolean"] = true
		case float64:
			types["number"] = true
		case string:
			types["string"] = true
		case []any:
			types["array"] = true
		default:
			types["object"] = true
		}
	}
	return slices.Sorted(maps.Keys(types))
}

// exampleReads is what the widgets of examples/porch.yaml read, by widget type, for the types with a
// spec: the example has a tile for every type, at its fake app.
func exampleReads(t *testing.T) map[string][]read {
	t.Helper()
	c, err := config.Load("../../examples/porch.yaml")
	if err != nil {
		t.Fatal(err)
	}
	const key = "test-key"
	app := New("../../internal/widgets/testdata", key)
	reads := map[string][]read{}
	for _, tab := range c.Tabs {
		for _, group := range tab.Groups {
			for _, tile := range group.Tiles {
				if tile.Widget == nil {
					continue
				}
				if _, published := specs[tile.Widget.Type]; published {
					reads[tile.Widget.Type] = append(reads[tile.Widget.Type], readsOf(*tile.Widget, key, app)...)
				}
			}
		}
	}
	return reads
}

func TestReadsAreThePlacesAWidgetNeeds(t *testing.T) {
	reads := exampleReads(t)
	for _, tc := range []struct {
		widget string
		want   []string
	}{
		{"jellyfin", []string{
			"GET /Items/Counts object",
			"GET /Items/Counts AlbumCount number",
			"GET /Items/Counts BookCount number",
			"GET /Items/Counts BoxSetCount number",
			"GET /Items/Counts EpisodeCount number",
			"GET /Items/Counts MovieCount number",
			"GET /Items/Counts MusicVideoCount number",
			"GET /Items/Counts SeriesCount number",
			"GET /Items/Counts SongCount number",
			"GET /Sessions array",
			"GET /Sessions [] object",
			"GET /Sessions [] NowPlayingItem object",
			"GET /Sessions [] PlayState object",
			"GET /Sessions [] PlayState IsPaused boolean",
		}},
		{"adguard", []string{
			"GET /control/stats object",
			"GET /control/stats avg_processing_time number",
			"GET /control/stats num_blocked_filtering number",
			"GET /control/stats num_dns_queries number",
			"GET /control/stats/config object",
			"GET /control/stats/config interval number",
		}},
	} {
		t.Run(tc.widget, func(t *testing.T) {
			var got []string
			for _, r := range reads[tc.widget] {
				got = append(got, strings.Join(slices.Concat([]string{r.method, r.path}, r.keys, r.types), " "))
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("reads\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
			}
		})
	}
}
