package widgets

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
)

// The recipe engine. An app whose figures are numbers at fixed places in its JSON answers to GET
// requests, or the length of a list, needs no code: its widget is a recipe in its own file. An app
// that needs more gets a handwritten widget (docs/development/decisions/widgets.md).

// recipe is an app's menu of figures.
type recipe struct {
	name      string                 // the widget type, which starts every error
	keyHeader string                 // the header that carries the widget's api_key
	keyPrefix string                 // written before the key, as is ("Token ")
	fields    map[string]recipeField // by the names the config's fields key uses
}

// recipeField is one figure on a recipe's menu.
type recipeField struct {
	path  string   // fixed, joined to the widget's url
	value []string // keys from the answer down to the number or list, through objects only
	// count: the figure is the length of the list at value. Only for lists the app does not page.
	count bool
	label string // i18n key
	unit  Unit
	bar   bool      // also show the figure as a bar (Field.Bar)
	warn  threshold // nil when the figure never warns
}

// threshold reports whether a value is past a figure's limit. Recipes make one only with the named
// constructors below, so each says its direction and whether the limit itself counts.
type threshold func(value float64) bool

func moreThan(limit float64) threshold {
	return func(value float64) bool { return value > limit }
}

// recipeWidget is a recipe at an app's address, showing the chosen figures in their order.
type recipeWidget struct {
	recipe recipe
	url    string
	shown  []string // names from the recipe's menu
}

// Fetch fails the whole widget when any request or figure fails.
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

func (f recipeField) read(answer any) (float64, error) {
	if f.count {
		return lengthAt(answer, f.value)
	}
	return numberAt(answer, f.value)
}

func (w recipeWidget) Placeholder() []Field {
	fields := make([]Field, len(w.shown))
	for i, name := range w.shown {
		f := w.recipe.fields[name]
		fields[i] = Field{Label: f.label, Unit: f.unit, Bar: f.bar}
	}
	return fields
}

// ask makes the requests at once: one after another, their times would add up against the fetch's
// single deadline. The error is the first in the order of the shown figures, not of arrival.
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

// numberAt follows keys down to a number. Errors name the keys and the kind of JSON value found,
// never the value: an answer may hold anything. A missing or null figure is an error, not a 0.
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

// lengthAt is numberAt for a list's length. The items are never read, so none reaches an error.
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

// where names a place in an answer for an error.
func where(keys []string) string {
	if len(keys) == 0 {
		return "the answer"
	}
	return `"` + strings.Join(keys, `" → "`) + `"`
}

// jsonKind names the kind of a JSON value, as encoding/json decodes it into any.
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
