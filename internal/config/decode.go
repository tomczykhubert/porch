package config

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// decoder fills the config types from a YAML node tree. Unlike yaml.Unmarshal it does not stop
// at the first problem: it collects every error with its line and column, and remembers where
// each value came from so that validate can point at it too.
type decoder struct {
	errs  []Error
	nodes map[string]*yaml.Node // path ("tabs[0].name") -> the value's node
	keys  map[string]*yaml.Node // path of a map entry ("audiences.admin") -> its key's node
}

func newDecoder() *decoder {
	return &decoder{nodes: map[string]*yaml.Node{}, keys: map[string]*yaml.Node{}}
}

// nodeUnmarshaler is implemented by types with their own syntax (URL, Secret, Monitor…).
type nodeUnmarshaler interface {
	unmarshalNode(d *decoder, n *yaml.Node, path string)
}

// decode fills v from n. path names the value in error messages.
func (d *decoder) decode(v reflect.Value, n *yaml.Node, path string) {
	n = resolveAlias(n)
	if n == nil || isNull(n) {
		return // absent: keep the default; required keys are checked by the parent struct
	}
	d.nodes[path] = n
	if u, ok := v.Addr().Interface().(nodeUnmarshaler); ok {
		u.unmarshalNode(d, n, path)
		return
	}
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			v.Set(reflect.New(v.Type().Elem()))
			applyDefaults(v.Elem())
		}
		d.decode(v.Elem(), n, path)
	case reflect.Struct:
		d.decodeStruct(v, n, path)
	case reflect.Slice:
		d.decodeList(v, n, path)
	case reflect.Map:
		d.decodeMap(v, n, path)
	default:
		d.decodeScalar(v, n, path)
	}
}

// decodeStruct decodes a mapping into a struct: unknown or repeated keys, enum values and
// missing required keys are errors.
func (d *decoder) decodeStruct(v reflect.Value, n *yaml.Node, path string) {
	if n.Kind != yaml.MappingNode {
		d.errorf(n, path, "expected a mapping (key: value), got %s", describe(n))
		return
	}
	d.checkDuplicateKeys(n, path)
	fields := fieldsOf(v.Type())
	present := map[string]*yaml.Node{} // key -> value node
	failed := map[string]bool{}        // keys whose value already got an error
	for i := 0; i+1 < len(n.Content); i += 2 {
		key, val := n.Content[i], resolveAlias(n.Content[i+1])
		idx := slices.IndexFunc(fields, func(f field) bool { return f.name == key.Value })
		if idx < 0 {
			d.errorf(key, path, "unknown key %q%s", key.Value, didYouMean(key.Value, fieldNames(fields)))
			continue
		}
		f := fields[idx]
		p := join(path, f.name)
		before := len(d.errs)
		d.decode(v.Field(f.index), val, p)
		d.checkEnum(f, v.Field(f.index), val, p)
		present[f.name] = val
		failed[f.name] = len(d.errs) > before
	}
	for _, f := range fields {
		if !f.required {
			continue
		}
		val, ok := present[f.name]
		switch {
		case !ok || isNull(val):
			d.errorf(n, path, "missing required key %q", f.name)
		case isEmpty(v.Field(f.index)) && !failed[f.name]:
			d.errorf(val, join(path, f.name), "must not be empty")
		}
	}
}

// checkDuplicateKeys reports each key given a second time in mapping n: YAML would quietly keep the
// last value, which is rarely what the writer meant (a copied block with one line left unedited).
func (d *decoder) checkDuplicateKeys(n *yaml.Node, path string) {
	first := map[string]*yaml.Node{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		key := n.Content[i]
		if prev, ok := first[key.Value]; ok {
			d.errorf(key, path, "duplicate key %q (first at line %d)", key.Value, prev.Line)
			continue
		}
		first[key.Value] = key
	}
}

// checkEnum checks a value against its key's enum tag; for a list of text, each item, at its own
// position.
func (d *decoder) checkEnum(f field, v reflect.Value, n *yaml.Node, path string) {
	if len(f.enum) == 0 {
		return
	}
	switch {
	case v.Kind() == reflect.String:
		d.checkEnumValue(f.enum, v.String(), n, path)
	case v.Kind() == reflect.Slice && v.Type().Elem().Kind() == reflect.String && n.Kind == yaml.SequenceNode:
		for i := range min(v.Len(), len(n.Content)) {
			d.checkEnumValue(f.enum, v.Index(i).String(), resolveAlias(n.Content[i]), fmt.Sprintf("%s[%d]", path, i))
		}
	}
}

func (d *decoder) checkEnumValue(enum []string, s string, n *yaml.Node, path string) {
	if s != "" && !slices.Contains(enum, s) {
		d.errorf(n, path, "unknown value %q%s; one of: %s", s, didYouMean(s, enum), strings.Join(enum, ", "))
	}
}

func (d *decoder) decodeList(v reflect.Value, n *yaml.Node, path string) {
	if n.Kind != yaml.SequenceNode {
		d.errorf(n, path, "expected a list, got %s", describe(n))
		return
	}
	list := reflect.MakeSlice(v.Type(), len(n.Content), len(n.Content))
	for i, item := range n.Content {
		applyDefaults(list.Index(i))
		d.decode(list.Index(i), item, fmt.Sprintf("%s[%d]", path, i))
	}
	v.Set(list)
}

// decodeMap decodes a mapping with names chosen by the user (e.g. audiences).
func (d *decoder) decodeMap(v reflect.Value, n *yaml.Node, path string) {
	if n.Kind != yaml.MappingNode {
		d.errorf(n, path, "expected a mapping (name: ...), got %s", describe(n))
		return
	}
	d.checkDuplicateKeys(n, path)
	m := reflect.MakeMapWithSize(v.Type(), len(n.Content)/2)
	for i := 0; i+1 < len(n.Content); i += 2 {
		key, val := n.Content[i], n.Content[i+1]
		p := join(path, key.Value)
		d.keys[p] = key
		elem := reflect.New(v.Type().Elem()).Elem()
		applyDefaults(elem)
		d.decode(elem, val, p)
		m.SetMapIndex(reflect.ValueOf(key.Value), elem)
	}
	v.Set(m)
}

func (d *decoder) decodeScalar(v reflect.Value, n *yaml.Node, path string) {
	switch v.Kind() {
	case reflect.String:
		if n.Kind != yaml.ScalarNode {
			d.errorf(n, path, "expected text, got %s", describe(n))
			return
		}
		v.SetString(n.Value)
	case reflect.Int:
		i, err := strconv.Atoi(n.Value)
		if n.Kind != yaml.ScalarNode || n.Tag != "!!int" || err != nil {
			d.errorf(n, path, "expected a whole number, got %s", describe(n))
			return
		}
		v.SetInt(int64(i))
	case reflect.Float64:
		f, err := strconv.ParseFloat(n.Value, 64)
		if n.Kind != yaml.ScalarNode || (n.Tag != "!!int" && n.Tag != "!!float") || err != nil {
			d.errorf(n, path, "expected a number, got %s", describe(n))
			return
		}
		v.SetFloat(f)
	case reflect.Bool:
		b, ok := boolValue(n)
		if !ok {
			d.errorf(n, path, "expected true or false, got %s", describe(n))
			return
		}
		v.SetBool(b)
	default:
		panic(fmt.Sprintf("config: unsupported field type %s at %s", v.Type(), path))
	}
}

// boolValue reads n as a boolean if YAML resolves it to one. The YAML library decides which
// spellings count (true, True, TRUE and the false forms); yes, no, on and off stay text.
func boolValue(n *yaml.Node) (value, ok bool) {
	if n.Kind != yaml.ScalarNode || n.Tag != "!!bool" || n.Decode(&value) != nil {
		return false, false
	}
	return value, true
}

func (d *decoder) errorf(n *yaml.Node, path, format string, args ...any) {
	e := Error{Path: path, Msg: fmt.Sprintf(format, args...)}
	if n != nil {
		e.Line, e.Column = n.Line, n.Column
	}
	d.errs = append(d.errs, e)
}

func resolveAlias(n *yaml.Node) *yaml.Node {
	for n != nil && n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	return n
}

func isNull(n *yaml.Node) bool { return n.Kind == yaml.ScalarNode && n.Tag == "!!null" }

func isEmpty(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.String, reflect.Slice, reflect.Map:
		return v.Len() == 0
	}
	return false
}

// describe names a node for an error message: what was found instead of what was expected.
func describe(n *yaml.Node) string {
	switch n.Kind {
	case yaml.MappingNode:
		return "a mapping (key: value)"
	case yaml.SequenceNode:
		return "a list"
	default:
		return strconv.Quote(withoutUserinfo(n.Value)) // a value in the wrong place may be an address
	}
}

func join(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}
