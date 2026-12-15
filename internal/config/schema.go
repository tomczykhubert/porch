package config

import (
	"encoding/json"
	"reflect"
	"strconv"

	"go.yaml.in/yaml/v3"
)

// SchemaID is where the published schema lives; config files can point their editor at it.
const SchemaID = "https://raw.githubusercontent.com/tomczykhubert/porch/main/schema/porch.schema.json"

type jsonSchemaer interface{ jsonSchema() map[string]any }

// Schema returns the JSON Schema (draft-07) of the config file, derived from the Go types.
func Schema() map[string]any {
	s := schemaFor(reflect.TypeOf(Config{}))
	s["$schema"] = "http://json-schema.org/draft-07/schema#"
	s["$id"] = SchemaID
	s["title"] = "Porch configuration"
	return s
}

// SchemaJSON returns the schema as indented JSON with a trailing newline.
func SchemaJSON() []byte {
	b, err := json.MarshalIndent(Schema(), "", "  ")
	if err != nil {
		panic(err)
	}
	return append(b, '\n')
}

var schemaerType = reflect.TypeOf((*jsonSchemaer)(nil)).Elem()

func schemaFor(t reflect.Type) map[string]any {
	if t.Kind() == reflect.Pointer {
		return schemaFor(t.Elem())
	}
	if t.Implements(schemaerType) {
		return reflect.Zero(t).Interface().(jsonSchemaer).jsonSchema()
	}
	switch t.Kind() {
	case reflect.Struct:
		props := map[string]any{}
		var required []string
		for _, f := range fieldsOf(t) {
			ft := t.Field(f.index).Type
			p := schemaFor(ft)
			if f.doc != "" {
				p["description"] = f.doc
			}
			if f.example != "" {
				p["examples"] = []any{exampleValue(f)}
			}
			if ft.Kind() == reflect.Slice { // the enum is what each item may be; the default, a list
				if len(f.enum) > 0 {
					p["items"].(map[string]any)["enum"] = typedValues(ft.Elem(), f.enum)
				}
				if f.hasDef {
					p["default"] = typedValues(ft.Elem(), f.defaultList())
				}
			} else {
				if len(f.enum) > 0 {
					p["enum"] = typedValues(ft, f.enum)
				}
				if f.hasDef {
					p["default"] = typedValues(ft, []string{f.def})[0]
				}
			}
			props[f.name] = p
			if f.required {
				required = append(required, f.name)
			}
		}
		s := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
		if len(required) > 0 {
			s["required"] = required
		}
		return s
	case reflect.Slice:
		return map[string]any{"type": "array", "items": schemaFor(t.Elem())}
	case reflect.Map:
		return map[string]any{
			"type":                 "object",
			"propertyNames":        map[string]any{"pattern": audienceName.String()},
			"additionalProperties": schemaFor(t.Elem()),
		}
	case reflect.String:
		return map[string]any{"type": "string"}
	case reflect.Int:
		return map[string]any{"type": "integer"}
	case reflect.Float64:
		return map[string]any{"type": "number"}
	case reflect.Bool:
		return map[string]any{"type": "boolean"}
	}
	panic("config: no schema for " + t.String())
}

// exampleValue reads a field's example tag, a YAML value. A tag that is not YAML is a mistake in
// the types, caught by the tests, so it panics like an unknown type does.
func exampleValue(f field) any {
	var v any
	if err := yaml.Unmarshal([]byte(f.example), &v); err != nil {
		panic("config: example of " + f.name + " is not YAML: " + err.Error())
	}
	return v
}

func typedValues(t reflect.Type, values []string) []any {
	out := make([]any, len(values))
	for i, v := range values {
		switch t.Kind() {
		case reflect.Int:
			n, _ := strconv.Atoi(v)
			out[i] = n
		case reflect.Bool:
			out[i] = v == "true"
		default:
			out[i] = v
		}
	}
	return out
}

// jsonSchema states the shape validateAudience checks: exactly one of groups and users, a list of
// at least one name. Each branch is built by hand, so its key's doc and example are added here, as
// schemaFor does.
func (Audience) jsonSchema() map[string]any {
	var branches []any
	for _, f := range fieldsOf(reflect.TypeOf(Audience{})) {
		names := map[string]any{
			"type":        "array",
			"items":       map[string]any{"type": "string"},
			"minItems":    1,
			"description": f.doc,
			"examples":    []any{exampleValue(f)},
		}
		branches = append(branches, map[string]any{
			"type":                 "object",
			"properties":           map[string]any{f.name: names},
			"required":             []string{f.name},
			"additionalProperties": false,
		})
	}
	return map[string]any{"oneOf": branches}
}
