package widgets

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
)

// The recipe engine. An app whose figures are numbers at fixed places in the JSON answers to GET
// requests, or the length of a list, needs no code of its own: its widget is a recipe, a value in
// its own file (seerr.go, for example) that lists the figures it offers, and this file runs every
// recipe the same way. A recipe has no arithmetic, expressions, filters, templated paths or methods
// but GET: an app that needs one gets a handwritten widget (docs/design.md §7).

// recipe is an app's menu of figures.
type recipe struct {
	name      string                 // the widget type, which starts every error
	keyHeader string                 // the header that carries the widget's api_key
	keyPrefix string                 // written before the key in that header, as is ("Token "); usually empty
	fields    map[string]recipeField // the menu, by the names the config's fields key uses
}

// recipeField is one figure on a recipe's menu: a number in the answer to a GET request, or how
// many items a list in it holds.
type recipeField struct {
	path  string   // the request's path, fixed, joined to the widget's url
	value []string // the keys from the answer down to the number (or the list), through objects only
	// count makes the figure the number of items in the list at value. It is for a list the app
	// does not split into pages, as a page holds only some of the items: where the app pages, it
	// gives the total as a number. Every item counts, none is read and none is filtered.
	count bool
	label string // i18n key
	unit  Unit
	warn  threshold // nil when the figure never turns amber
}

// threshold reports whether a value is past a figure's threshold. Recipes make one only with the
// named constructors below, so each says which way it points and whether the limit itself counts.
type threshold func(value float64) bool

// moreThan is passed by any value above limit.
func moreThan(limit float64) threshold {
	return func(value float64) bool { return value > limit }
}

// needsAttention is the i18n key of the words read to screen readers for a count past its
// threshold, a recipe's or a handwritten widget's (Alertmanager's active alerts): one phrase for
// all, as a figure's label already says what it counts.
const needsAttention = "widget.needs_attention"

// recipeWidget is a recipe at an app's address, showing the chosen figures in their order.
type recipeWidget struct {
	recipe recipe
	url    string
	shown  []string // names from the recipe's menu
}

// Fetch asks the app once per path the shown figures need and reads each figure from its answer.
// Any failed request or figure fails the whole widget.
func (w recipeWidget) Fetch(ctx context.Context, client *http.Client, secrets map[string]string) ([]Field, error) {
	answers, err := w.ask(ctx, client, secrets["api_key"])
	if err != nil {
		return nil, fmt.Errorf("%s: %w", w.recipe.name, err)
	}
	fields := w.Placeholder()
	for i, name := range w.shown {
		f := w.recipe.fields[name]
		value, err := f.read(answers[f.path])
		if err != nil {
			return nil, fmt.Errorf("%s: GET %s: %w", w.recipe.name, f.path, err)
		}
		fields[i].Value = value
		if f.warn != nil {
			fields[i].Warn, fields[i].WarnWords = f.warn(value), needsAttention
		}
	}
	return fields, nil
}

// read takes the figure from a decoded answer.
func (f recipeField) read(answer any) (float64, error) {
	if f.count {
		return lengthAt(answer, f.value)
	}
	return numberAt(answer, f.value)
}

// Placeholder gives the shown figures' labels and units.
func (w recipeWidget) Placeholder() []Field {
	fields := make([]Field, len(w.shown))
	for i, name := range w.shown {
		f := w.recipe.fields[name]
		fields[i] = Field{Label: f.label, Unit: f.unit}
	}
	return fields
}

// ask makes one request for each path the shown figures need, all at once: one after another,
// their times would add up against the single deadline of a widget's fetch. It returns the decoded
// answers by path, or the first failed request's error, in the order of the shown figures.
func (w recipeWidget) ask(ctx context.Context, client *http.Client, key string) (map[string]any, error) {
	paths := w.paths()
	header := http.Header{}
	header.Set(w.recipe.keyHeader, w.recipe.keyPrefix+key)
	answers := make([]any, len(paths))
	errs := make([]error, len(paths))
	var wg sync.WaitGroup
	for i, path := range paths {
		wg.Go(func() { errs[i] = getJSON(ctx, client, w.url, path, header, &answers[i]) })
	}
	wg.Wait()
	byPath := make(map[string]any, len(paths))
	for i, path := range paths {
		if errs[i] != nil {
			return nil, errs[i]
		}
		byPath[path] = answers[i]
	}
	return byPath, nil
}

// paths lists the distinct paths of the shown figures, in their order.
func (w recipeWidget) paths() []string {
	var paths []string
	seen := map[string]bool{}
	for _, name := range w.shown {
		if p := w.recipe.fields[name].path; !seen[p] {
			seen[p] = true
			paths = append(paths, p)
		}
	}
	return paths
}

// numberAt follows keys down from a decoded JSON answer to a number. Anything else on the way is
// an error that names the keys and the kind of JSON value found, never the value: an answer may
// hold anything. A missing or null figure is an error, never a zero shown as if it were true.
func numberAt(answer any, keys []string) (float64, error) {
	v, err := valueAt(answer, keys)
	if err != nil {
		return 0, err
	}
	number, ok := v.(float64)
	if !ok {
		return 0, fmt.Errorf("%s is %s, not a number", where(keys), jsonKind(v))
	}
	return number, nil
}

// lengthAt follows keys down to a list and returns how many items it holds, with the errors of
// numberAt. The items are never read, so nothing in them can reach an error.
func lengthAt(answer any, keys []string) (float64, error) {
	v, err := valueAt(answer, keys)
	if err != nil {
		return 0, err
	}
	list, ok := v.([]any)
	if !ok {
		return 0, fmt.Errorf("%s is %s, not a list", where(keys), jsonKind(v))
	}
	return float64(len(list)), nil
}

// valueAt follows keys down from a decoded JSON answer, through objects only, to what is there.
func valueAt(answer any, keys []string) (any, error) {
	v := answer
	for i, key := range keys {
		object, ok := v.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s is %s, not an object", where(keys[:i]), jsonKind(v))
		}
		if v, ok = object[key]; !ok {
			return nil, fmt.Errorf("%s is missing", where(keys[:i+1]))
		}
	}
	return v, nil
}

// where names a place in an answer for an error: the keys that lead to it, or the answer itself.
func where(keys []string) string {
	if len(keys) == 0 {
		return "the answer"
	}
	return `"` + strings.Join(keys, `" → "`) + `"`
}

// jsonKind names the kind of a decoded JSON value, as encoding/json decodes into any.
func jsonKind(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case bool:
		return "true or false"
	case float64:
		return "a number"
	case string:
		return "text"
	case []any:
		return "a list"
	}
	return "an object"
}
