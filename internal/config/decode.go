package config

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"sync"

	"go.yaml.in/yaml/v3"
)

// field is a struct field's config metadata, read from its tags.
type field struct {
	name     string
	index    int
	required bool
	def      string
	hasDef   bool
	enum     []string
	doc      string
}

var fieldCache sync.Map // reflect.Type -> []field

func fieldsOf(t reflect.Type) []field {
	if f, ok := fieldCache.Load(t); ok {
		return f.([]field)
	}
	var fields []field
	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		name := sf.Tag.Get("yaml")
		if name == "" || name == "-" || !sf.IsExported() {
			continue
		}
		f := field{name: name, index: i, required: sf.Tag.Get("required") == "true", doc: sf.Tag.Get("doc")}
		f.def, f.hasDef = sf.Tag.Lookup("default")
		if e := sf.Tag.Get("enum"); e != "" {
			f.enum = strings.Split(e, ",")
		}
		fields = append(fields, f)
	}
	fieldCache.Store(t, fields)
	return fields
}

func fieldNames(fields []field) []string {
	names := make([]string, len(fields))
	for i, f := range fields {
		names[i] = f.name
	}
	return names
}

func reflectValue(p any) reflect.Value { return reflect.ValueOf(p).Elem() }

// applyDefaults sets fields with a default tag, recursing into nested structs (not pointers,
// lists or maps: those are absent until written in the file).
func applyDefaults(v reflect.Value) {
	if v.Kind() != reflect.Struct {
		return
	}
	for _, f := range fieldsOf(v.Type()) {
		fv := v.Field(f.index)
		if fv.Kind() == reflect.Struct {
			applyDefaults(fv)
			continue
		}
		if !f.hasDef {
			continue
		}
		switch fv.Kind() {
		case reflect.String:
			fv.SetString(f.def)
		case reflect.Int:
			n, _ := strconv.Atoi(f.def)
			fv.SetInt(int64(n))
		case reflect.Bool:
			fv.SetBool(f.def == "true")
		}
	}
}

// decoder turns a YAML node tree into the config types, collecting every error with its
// position instead of stopping at the first.
type decoder struct {
	errs  []Error
	nodes map[string]*yaml.Node // path -> value node, so validation can point at it
}

func newDecoder() *decoder { return &decoder{nodes: map[string]*yaml.Node{}} }

func (d *decoder) errorf(n *yaml.Node, path, format string, args ...any) {
	e := Error{Path: path, Msg: fmt.Sprintf(format, args...)}
	if n != nil {
		e.Line, e.Column = n.Line, n.Column
	}
	d.errs = append(d.errs, e)
}

// nodeUnmarshaler is implemented by types that decode themselves (URL, Secret, Monitor…).
type nodeUnmarshaler interface {
	unmarshalNode(d *decoder, n *yaml.Node, path string)
}

func resolve(n *yaml.Node) *yaml.Node {
	for n != nil && n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	return n
}

func isNull(n *yaml.Node) bool { return n.Kind == yaml.ScalarNode && n.Tag == "!!null" }

func describe(n *yaml.Node) string {
	switch n.Kind {
	case yaml.MappingNode:
		return "a mapping (key: value)"
	case yaml.SequenceNode:
		return "a list"
	default:
		return strconv.Quote(n.Value)
	}
}

func join(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

func (d *decoder) decode(v reflect.Value, n *yaml.Node, path string) {
	n = resolve(n)
	if n == nil || isNull(n) {
		return
	}
	d.nodes[path] = n
	if v.CanAddr() {
		if u, ok := v.Addr().Interface().(nodeUnmarshaler); ok {
			u.unmarshalNode(d, n, path)
			return
		}
	}
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			v.Set(reflect.New(v.Type().Elem()))
			applyDefaults(v.Elem())
		}
		delete(d.nodes, path) // re-recorded by the element
		d.decode(v.Elem(), n, path)
	case reflect.Struct:
		d.decodeStruct(v, n, path)
	case reflect.Slice:
		if n.Kind != yaml.SequenceNode {
			d.errorf(n, path, "expected a list, got %s", describe(n))
			return
		}
		s := reflect.MakeSlice(v.Type(), len(n.Content), len(n.Content))
		for i, item := range n.Content {
			if v.Type().Elem().Kind() == reflect.Struct {
				applyDefaults(s.Index(i))
			}
			d.decode(s.Index(i), item, fmt.Sprintf("%s[%d]", path, i))
		}
		v.Set(s)
	case reflect.Map:
		if n.Kind != yaml.MappingNode {
			d.errorf(n, path, "expected a mapping (name: ...), got %s", describe(n))
			return
		}
		m := reflect.MakeMapWithSize(v.Type(), len(n.Content)/2)
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, val := n.Content[i], n.Content[i+1]
			elem := reflect.New(v.Type().Elem()).Elem()
			applyDefaults(elem)
			p := join(path, k.Value)
			d.nodes[p+"#key"] = k
			d.decode(elem, val, p)
			m.SetMapIndex(reflect.ValueOf(k.Value), elem)
		}
		v.Set(m)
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
		if n.Kind != yaml.ScalarNode || n.Tag != "!!bool" {
			d.errorf(n, path, "expected true or false, got %s", describe(n))
			return
		}
		v.SetBool(n.Value == "true")
	default:
		panic(fmt.Sprintf("config: unsupported field type %s at %s", v.Type(), path))
	}
}

func (d *decoder) decodeStruct(v reflect.Value, n *yaml.Node, path string) {
	if n.Kind != yaml.MappingNode {
		d.errorf(n, path, "expected a mapping (key: value), got %s", describe(n))
		return
	}
	fields := fieldsOf(v.Type())
	byName := make(map[string]field, len(fields))
	for _, f := range fields {
		byName[f.name] = f
	}
	present := map[string]*yaml.Node{}
	failed := map[string]bool{} // keys whose value already got an error
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, val := n.Content[i], n.Content[i+1]
		f, ok := byName[k.Value]
		if !ok {
			d.errorf(k, path, "unknown key %q%s", k.Value, didYouMean(k.Value, fieldNames(fields)))
			continue
		}
		present[k.Value] = resolve(val)
		p := join(path, f.name)
		before := len(d.errs)
		d.decode(v.Field(f.index), val, p)
		failed[f.name] = len(d.errs) > before
		if len(f.enum) > 0 && v.Field(f.index).Kind() == reflect.String {
			s := v.Field(f.index).String()
			if s != "" && !contains(f.enum, s) {
				d.errorf(resolve(val), p, "unknown value %q%s; one of: %s",
					s, didYouMean(s, f.enum), strings.Join(f.enum, ", "))
			}
		}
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

func isEmpty(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.String, reflect.Slice, reflect.Map:
		return v.Len() == 0
	}
	return false
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
