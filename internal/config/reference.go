package config

import (
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"
)

// The configuration reference: the keys of the file as Markdown tables, written from the same
// types and tags as the schema. The general keys go into docs/configuration.md and each widget
// type's keys into its page under docs/widgets, each between two markers.

// The markers around the generated part of docs/configuration.md; exported for the tool's tests.
const (
	ReferenceBegin = "<!-- begin generated keys: `make generate` writes this part from internal/config; edit the doc and example tags there -->"
	ReferenceEnd   = "<!-- end generated keys -->"
)

// WidgetKeysBegin is the marker before one widget type's keys in its page under docs/widgets.
func WidgetKeysBegin(widgetType string) string {
	return "<!-- begin generated keys: " + widgetType + "; `make generate` writes this table from internal/config; edit the doc and example tags there -->"
}

// WidgetKeysEnd is the marker after them.
func WidgetKeysEnd(widgetType string) string {
	return "<!-- end generated keys: " + widgetType + " -->"
}

// SpliceReference returns doc with the part between its two markers replaced by generated.
func SpliceReference(doc, generated string) (string, error) {
	return splice(doc, ReferenceBegin, ReferenceEnd, generated)
}

// widgetKeysMarker finds what a begin or end marker names as its widget type: any word, so that a
// misspelled one is found and refused. The backtick keeps the markers of docs/configuration.md,
// which name no type, from being read as one.
var widgetKeysMarker = regexp.MustCompile("<!-- (?:begin|end) generated keys:[ \\t]*([^;\\s`]+)")

// SpliceWidgetKeys returns a page of docs/widgets with the keys of every widget type it has
// markers for rewritten, and those types. A marker naming no widget type is refused, so a typo
// does not leave a table that is never written.
func SpliceWidgetKeys(page string) (string, []string, error) {
	var types []string
	for _, m := range widgetKeysMarker.FindAllStringSubmatch(page, -1) {
		if !slices.Contains(types, m[1]) {
			types = append(types, m[1])
		}
	}
	for _, widgetType := range types {
		keys, ok := WidgetKeys(widgetType)
		if !ok {
			return "", nil, fmt.Errorf("a marker names %q, which is no widget type", widgetType)
		}
		var err error
		page, err = splice(page, WidgetKeysBegin(widgetType), WidgetKeysEnd(widgetType), keys)
		if err != nil {
			return "", nil, err
		}
	}
	return page, types, nil
}

// splice returns doc with the part between the two markers replaced by generated. The markers
// must each appear once, begin first: a file with a stray or missing one is refused rather than
// guessed at.
func splice(doc, beginMarker, endMarker, generated string) (string, error) {
	if strings.Count(doc, beginMarker) != 1 || strings.Count(doc, endMarker) != 1 {
		return "", fmt.Errorf("the page needs each of these markers exactly once:\n%s\n%s", beginMarker, endMarker)
	}
	begin := strings.Index(doc, beginMarker) + len(beginMarker)
	end := strings.Index(doc, endMarker)
	if end < begin {
		return "", fmt.Errorf("the marker %s comes before %s", endMarker, beginMarker)
	}
	return doc[:begin] + "\n" + generated + doc[end:], nil
}

// Reference returns the configuration keys as Markdown: one table per object of the file, in the
// order of the file, each key with its type, default and description; a widget type's keys are in
// WidgetKeys. An unknown type panics, as the schema does, so a new type without a label fails the
// tests rather than the docs.
func Reference() string {
	r := &reference{sections: map[reflect.Type]string{}, paths: map[reflect.Type][]string{}}
	r.collectPaths("", reflect.TypeOf(Config{}))
	r.section("", "", reflect.TypeOf(Config{}))
	return r.out.String()
}

// WidgetKeys returns the table of one widget type's keys, and whether there is such a type.
func WidgetKeys(widgetType string) (string, bool) {
	for _, w := range widgetConfigs {
		if w.name == widgetType {
			r := &reference{configPage: "../configuration.md"}
			r.table("", reflect.TypeOf(w.config))
			return r.out.String(), true
		}
	}
	return "", false
}

type reference struct {
	out strings.Builder
	// configPage is the way to docs/configuration.md from the page the tables are for: empty on
	// that page itself. Links to its hand-written sections start with it.
	configPage string
	// paths lists every path each object type is used at, in the order of the file.
	paths map[reflect.Type][]string
	// sections maps each struct type to the path of its table. A type used at two paths (Link)
	// has one table, at the first; the second path's row links to it.
	sections map[reflect.Type]string
}

// collectPaths fills r.paths for the objects below the object t at path. Widgets are left out:
// their types share one place in the file.
func (r *reference) collectPaths(path string, t reflect.Type) {
	for _, f := range fieldsOf(t) {
		ft := t.Field(f.index).Type
		child := elem(ft)
		if !isObject(child) || child == reflect.TypeOf(Widget{}) {
			continue
		}
		p := childPath(path, f.name, ft)
		r.paths[child] = append(r.paths[child], p)
		if len(r.paths[child]) == 1 {
			r.collectPaths(p, child)
		}
	}
}

// section writes the table of one object, then the tables of the objects below it.
func (r *reference) section(path, doc string, t reflect.Type) {
	r.sections[t] = path
	if path == "" {
		r.line("### Top level\n")
	} else {
		r.line("### `%s`\n", path)
	}
	if paths := r.paths[t]; len(paths) > 1 {
		// The key's own description would suit one use only, so the intro says where the table applies.
		r.line("The same keys at %s.\n", andList(paths))
	} else if doc != "" {
		r.line("%s\n", doc)
	}
	r.table(path, t)
	if t == reflect.TypeOf(Auth{}) {
		r.presets()
	}
	for _, f := range fieldsOf(t) {
		ft := t.Field(f.index).Type
		child := elem(ft)
		switch {
		case child == reflect.TypeOf(Widget{}):
			r.widgets()
		case isObject(child) && r.sections[child] == "":
			r.section(childPath(path, f.name, ft), f.doc, child)
		}
	}
}

// table writes the rows of one struct's keys.
func (r *reference) table(path string, t reflect.Type) {
	r.line("| Key | Type | Default | Description |")
	r.line("| --- | --- | --- | --- |")
	for _, f := range fieldsOf(t) {
		ft := t.Field(f.index).Type
		desc := f.doc
		if f.example != "" {
			desc += " Example: `" + f.example + "`"
		}
		r.line("| `%s` | %s | %s | %s |", f.name, cell(r.typeLabel(path, f, ft)), cell(defaultCell(f, ft)), cell(desc))
	}
	r.line("")
}

// widgets writes where the widget types' keys are. The types are told apart by the `type` key,
// so they share the place in the file and have no path of their own.
func (r *reference) widgets() {
	r.line("### Widgets\n")
	r.line("A tile's `widget` is an object whose `type` selects a widget type. Each type has a page " +
		"under [`widgets/`](widgets/README.md) with its keys, what it shows and how to create its " +
		"credentials.\n")
}

// presets writes the values `auth.preset` fills in.
func (r *reference) presets() {
	r.line("The values `preset` fills in, where `headers` and `groups_separator` do not set them:\n")
	r.line("| Preset | User header | Groups header | Groups separator |")
	r.line("| --- | --- | --- | --- |")
	for _, name := range presetNames() {
		p := Presets[name]
		r.line("| `%s` | `%s` | `%s` | %s |", name, p.User, p.Groups, cell("`"+p.Separator+"`"))
	}
	r.line("")
}

// presetNames lists the presets in the order of the `preset` key's values, so the two tables of
// the page agree.
func presetNames() []string {
	for _, f := range fieldsOf(reflect.TypeOf(Auth{})) {
		if f.name == "preset" {
			return f.enum
		}
	}
	panic("config: auth has no preset key")
}

// typeLabel says what a key holds, linking to what it leads to.
func (r *reference) typeLabel(path string, f field, t reflect.Type) string {
	if len(f.enum) > 0 && t.Kind() == reflect.Slice {
		return "list of any of `" + strings.Join(f.enum, "`, `") + "`"
	}
	if len(f.enum) == 1 {
		return "`" + f.enum[0] + "`"
	}
	if len(f.enum) > 1 {
		return "one of `" + strings.Join(f.enum, "`, `") + "`"
	}
	base := elem(t)
	object := func() string {
		own := childPath(path, f.name, t)
		if p, ok := r.sections[base]; ok {
			own = p
		}
		return fmt.Sprintf("[`%s`](#%s)", own, anchor(own))
	}
	switch {
	case t == reflect.TypeOf(AudienceList(nil)):
		return "[audiences](" + r.configPage + "#audiences)"
	case base == reflect.TypeOf(Widget{}):
		return "[widget](#widgets)"
	case base == reflect.TypeOf(Monitor{}):
		return "`false` or " + object()
	case base == reflect.TypeOf(Secret{}):
		return "[secret](" + r.configPage + "#secrets)"
	case base == reflect.TypeOf(Icon{}):
		return "[icon](" + r.configPage + "#icons)"
	case base == reflect.TypeOf(URL("")):
		return "[URL](" + r.configPage + "#addresses)"
	case base == reflect.TypeOf(CIDR{}) && t.Kind() == reflect.Slice:
		return "list of IP addresses or CIDRs"
	case base == reflect.TypeOf(CIDR{}):
		return "IP address or CIDR"
	case isObject(base) && t.Kind() == reflect.Slice:
		return "list of " + object()
	case isObject(base) && t.Kind() == reflect.Map:
		return "map of names to " + object()
	case isObject(base):
		return object()
	}
	return scalarLabel(base, t.Kind() == reflect.Slice)
}

func scalarLabel(base reflect.Type, list bool) string {
	var name string
	switch base.Kind() {
	case reflect.String:
		name = "string"
	case reflect.Int:
		name = "integer"
	case reflect.Float64:
		name = "number"
	case reflect.Bool:
		name = "boolean"
	default:
		panic("config: no reference label for " + base.String())
	}
	if list {
		return "list of " + name + "s"
	}
	return name
}

// defaultCell shows what a key is when the file does not set it. A default worked out at run time
// (from the preset, the engine) is not a tag: the description says it. A list's default is written
// as YAML writes a list.
func defaultCell(f field, t reflect.Type) string {
	switch {
	case f.required:
		return "**required**"
	case f.hasDef && t.Kind() == reflect.Slice:
		return "`[" + strings.Join(f.defaultList(), ", ") + "]`"
	case f.hasDef:
		return "`" + f.def + "`"
	}
	return "—"
}

// isObject reports whether a type is a table of keys of its own, rather than a value.
func isObject(t reflect.Type) bool {
	return t.Kind() == reflect.Struct && t != reflect.TypeOf(Secret{}) && t != reflect.TypeOf(CIDR{}) && t != reflect.TypeOf(Icon{})
}

// elem strips the pointer, list or map around a type.
func elem(t reflect.Type) reflect.Type {
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Map {
		t = t.Elem()
	}
	return t
}

// childPath names the objects a key holds: tabs[] for each item of a list, audiences.<name> for
// each entry of a map.
func childPath(parent, key string, t reflect.Type) string {
	path := key
	if parent != "" {
		path = parent + "." + key
	}
	switch t.Kind() {
	case reflect.Slice:
		path += "[]"
	case reflect.Map:
		path += ".<name>"
	}
	return path
}

// andList writes paths as code, joined as "`a` and `b`" or "`a`, `b` and `c`".
func andList(paths []string) string {
	quoted := make([]string, len(paths))
	for i, p := range paths {
		quoted[i] = "`" + p + "`"
	}
	last := len(quoted) - 1
	return strings.Join(quoted[:last], ", ") + " and " + quoted[last]
}

// anchor is the id GitHub gives a heading: lower case, spaces as hyphens, punctuation dropped.
func anchor(heading string) string {
	var b strings.Builder
	for _, c := range strings.ToLower(heading) {
		switch {
		case c == ' ':
			b.WriteByte('-')
		case c == '-' || c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z':
			b.WriteRune(c)
		}
	}
	return b.String()
}

// cell makes text safe inside a table cell.
func cell(s string) string { return strings.ReplaceAll(s, "|", `\|`) }

func (r *reference) line(format string, args ...any) {
	fmt.Fprintf(&r.out, format+"\n", args...)
}
