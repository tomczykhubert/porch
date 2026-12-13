package config

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
)

// The configuration reference: the keys of the file as Markdown tables, written from the same
// types and tags as the schema, into the part of docs/configuration.md between two markers.

const (
	referenceBegin = "<!-- begin generated keys: `make generate` writes this part from internal/config; edit the doc and example tags there -->"
	referenceEnd   = "<!-- end generated keys -->"
)

// SpliceReference returns doc with the part between its two markers replaced by generated. The
// markers must each appear once, begin first: a file with a stray or missing one is refused
// rather than guessed at.
func SpliceReference(doc, generated string) (string, error) {
	if strings.Count(doc, referenceBegin) != 1 || strings.Count(doc, referenceEnd) != 1 {
		return "", fmt.Errorf("the page needs exactly one begin and one end marker for the generated keys")
	}
	begin := strings.Index(doc, referenceBegin) + len(referenceBegin)
	end := strings.Index(doc, referenceEnd)
	if end < begin {
		return "", fmt.Errorf("the end marker of the generated keys comes before the begin marker")
	}
	return doc[:begin] + "\n" + generated + doc[end:], nil
}

// Reference returns the configuration keys as Markdown: one table per object of the file, in the
// order of the file, each key with its type, default and description. An unknown type panics, as
// the schema does, so a new type without a label fails the tests rather than the docs.
func Reference() string {
	r := &reference{sections: map[reflect.Type]string{}}
	r.section("", "", reflect.TypeOf(Config{}))
	return r.out.String()
}

type reference struct {
	out strings.Builder
	// sections maps each struct type to the path of its table. A type used at two paths (Link)
	// has one table, at the first; the second path's row links to it.
	sections map[reflect.Type]string
}

// section writes the table of one object, then the tables of the objects below it.
func (r *reference) section(path, doc string, t reflect.Type) {
	r.sections[t] = path
	if path == "" {
		r.line("### Top level\n")
	} else {
		r.line("### `%s`\n", path)
	}
	if doc != "" {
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
		r.line("| `%s` | %s | %s | %s |", f.name, cell(r.typeLabel(path, f, ft)), cell(defaultCell(f)), cell(desc))
	}
	r.line("")
}

// widgets writes the intro and one table per widget type. The types are told apart by the `type`
// key, so they share the place in the file and have no path of their own.
func (r *reference) widgets() {
	r.line("### Widgets\n")
	r.line("A tile's `widget` is an object whose `type` selects one of the types below; the other keys " +
		"depend on the type. What each widget shows and how to create its credentials: " +
		"[widgets.md](widgets.md).\n")
	for _, w := range widgetConfigs {
		r.line("#### Widget: %s\n", w.name)
		r.table("", reflect.TypeOf(w.config))
	}
}

// presets writes the values `auth.preset` fills in.
func (r *reference) presets() {
	r.line("The values `preset` fills in, where `headers` and `groups_separator` do not set them:\n")
	r.line("| Preset | User header | Groups header | Groups separator |")
	r.line("| --- | --- | --- | --- |")
	names := make([]string, 0, len(Presets))
	for name := range Presets {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		p := Presets[name]
		r.line("| `%s` | `%s` | `%s` | %s |", name, p.User, p.Groups, cell("`"+p.Separator+"`"))
	}
	r.line("")
}

// typeLabel says what a key holds, linking to what it leads to.
func (r *reference) typeLabel(path string, f field, t reflect.Type) string {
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
	case base == reflect.TypeOf(Widget{}):
		return "[widget](#widgets)"
	case base == reflect.TypeOf(Monitor{}):
		return "`false` or " + object()
	case base == reflect.TypeOf(Secret{}):
		return "[secret](#secrets)"
	case base == reflect.TypeOf(URL("")):
		return "[URL](#addresses)"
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
// (from the preset, the engine) is not a tag: the description says it.
func defaultCell(f field) string {
	switch {
	case f.required:
		return "**required**"
	case f.hasDef:
		return "`" + f.def + "`"
	}
	return "—"
}

// isObject reports whether a type is a table of keys of its own, rather than a value.
func isObject(t reflect.Type) bool {
	return t.Kind() == reflect.Struct && t != reflect.TypeOf(Secret{}) && t != reflect.TypeOf(CIDR{})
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
