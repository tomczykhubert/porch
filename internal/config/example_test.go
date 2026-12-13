package config

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"
)

// configStructs returns every struct type the file's keys lead to, each once, widgets included.
func configStructs() []reflect.Type {
	var out []reflect.Type
	seen := map[reflect.Type]bool{}
	var walk func(t reflect.Type)
	walk = func(t reflect.Type) {
		for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Map {
			t = t.Elem()
		}
		if t.Kind() != reflect.Struct || t == reflect.TypeOf(Secret{}) || seen[t] {
			return
		}
		seen[t] = true
		out = append(out, t)
		for _, f := range fieldsOf(t) {
			walk(t.Field(f.index).Type)
		}
	}
	walk(reflect.TypeOf(Config{}))
	for _, w := range widgetConfigs {
		walk(reflect.TypeOf(w.config))
	}
	return out
}

// needsExample reports whether a key holds a value a reader has to invent: free text, a number,
// an address, a secret or a list of those. Enums list their own values, booleans have two, and
// objects have tables of their own.
func needsExample(t reflect.Type, f field) bool {
	if len(f.enum) > 0 {
		return false
	}
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.String, reflect.Int, reflect.Float64:
		return true
	case reflect.Struct:
		return t == reflect.TypeOf(Secret{}) || t == reflect.TypeOf(CIDR{}) || t == reflect.TypeOf(Icon{})
	}
	return false
}

func TestEveryValueKeyHasAnExampleOrDefault(t *testing.T) {
	for _, st := range configStructs() {
		for _, f := range fieldsOf(st) {
			if needsExample(st.Field(f.index).Type, f) && f.example == "" && !f.hasDef {
				t.Errorf("%s.%s has neither an example nor a default", st.Name(), f.name)
			}
		}
	}
}

// An example that does not fit the key's schema would mislead every reader and editor that shows
// it. This checks the type, enum and shape the schema states, not the rules validate.go adds.
func TestExamplesMatchTheirKeys(t *testing.T) {
	for _, st := range configStructs() {
		for _, f := range fieldsOf(st) {
			if f.example == "" {
				continue
			}
			ft := st.Field(f.index).Type
			schema := schemaFor(ft)
			if len(f.enum) > 0 {
				schema["enum"] = typedValues(ft, f.enum)
			}
			compiled := compileOne(t, schema)
			var value any
			if err := yaml.Unmarshal([]byte(f.example), &value); err != nil {
				t.Errorf("%s.%s: example %q is not YAML: %v", st.Name(), f.name, f.example, err)
				continue
			}
			b, _ := json.Marshal(value)
			doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(b))
			if err != nil {
				t.Fatal(err)
			}
			if err := compiled.Validate(doc); err != nil {
				t.Errorf("%s.%s: example %q does not fit the key: %v", st.Name(), f.name, f.example, err)
			}
		}
	}
}

func compileOne(t *testing.T, schema map[string]any) *jsonschema.Schema {
	t.Helper()
	b, _ := json.Marshal(schema)
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource("urn:example", doc); err != nil {
		t.Fatal(err)
	}
	s, err := c.Compile("urn:example")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSchemaPublishesTheMonitorURLExample(t *testing.T) {
	tile := schemaFor(reflect.TypeOf(Tile{}))["properties"].(map[string]any)
	branches := tile["monitor"].(map[string]any)["oneOf"].([]any)
	url := branches[1].(map[string]any)["properties"].(map[string]any)["url"].(map[string]any)
	want := []any{"http://immich:2283/api/server/ping"}
	if got := url["examples"]; !reflect.DeepEqual(got, want) {
		t.Errorf("examples of monitor.url = %#v, want %#v", got, want)
	}
}

func TestSchemaPublishesExamples(t *testing.T) {
	props := schemaFor(reflect.TypeOf(Auth{}))["properties"].(map[string]any)
	got := props["trusted_proxies"].(map[string]any)["examples"]
	want := []any{[]any{"172.18.0.5"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("examples of trusted_proxies = %#v, want %#v", got, want)
	}
}
