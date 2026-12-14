package config

import (
	"reflect"
	"strconv"
	"strings"
	"sync"
)

// field is one struct field's config metadata, read from its tags (see the package comment).
type field struct {
	name     string // the key in the file
	index    int    // the struct field index
	required bool
	def      string
	hasDef   bool
	enum     []string
	doc      string
	example  string // a YAML value
}

var fieldCache sync.Map // reflect.Type -> []field

// fieldsOf returns the config fields of a struct type: those with a yaml tag.
func fieldsOf(t reflect.Type) []field {
	if f, ok := fieldCache.Load(t); ok {
		return f.([]field)
	}
	var fields []field
	for i := range t.NumField() {
		sf := t.Field(i)
		name := sf.Tag.Get("yaml")
		if name == "" || name == "-" || !sf.IsExported() {
			continue
		}
		f := field{name: name, index: i, required: sf.Tag.Get("required") == "true", doc: sf.Tag.Get("doc"), example: sf.Tag.Get("example")}
		f.def, f.hasDef = sf.Tag.Lookup("default")
		if e := sf.Tag.Get("enum"); e != "" {
			f.enum = strings.Split(e, ",")
		}
		fields = append(fields, f)
	}
	fieldCache.Store(t, fields)
	return fields
}

// defaultList reads the default tag of a list: its items, comma-separated.
func (f field) defaultList() []string { return strings.Split(f.def, ",") }

func fieldNames(fields []field) []string {
	names := make([]string, len(fields))
	for i, f := range fields {
		names[i] = f.name
	}
	return names
}

// applyDefaults sets the fields that have a default tag, and recurses into nested structs. A list
// of text takes its default as comma-separated items. Pointers, maps and lists without a default
// stay empty: they exist only when written in the file.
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
		case reflect.Slice:
			fv.Set(reflect.ValueOf(f.defaultList()).Convert(fv.Type()))
		}
	}
}
