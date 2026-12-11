package config

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"
)

const schemaFile = "../../schema/porch.schema.json"

func TestSchemaFileIsUpToDate(t *testing.T) {
	got, err := os.ReadFile(schemaFile)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, SchemaJSON()) {
		t.Error("schema/porch.schema.json is out of date: run 'make generate' and commit")
	}
}

func compileSchema(t *testing.T) *jsonschema.Schema {
	t.Helper()
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(SchemaJSON()))
	if err != nil {
		t.Fatal(err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource(SchemaID, doc); err != nil {
		t.Fatal(err)
	}
	s, err := c.Compile(SchemaID)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// asJSON converts YAML to the generic JSON values the validator expects.
func asJSON(t *testing.T, src []byte) any {
	t.Helper()
	var v any
	if err := yaml.Unmarshal(src, &v); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	out, err := jsonschema.UnmarshalJSON(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// The schema editors use must agree with the server: it accepts the full example and rejects
// what the server rejects structurally.
func TestSchemaAgreesWithParser(t *testing.T) {
	s := compileSchema(t)
	full, err := os.ReadFile("testdata/full.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Validate(asJSON(t, full)); err != nil {
		t.Errorf("full example rejected by the schema: %v", err)
	}
	for name, src := range map[string]string{
		"missing version": "locale: en\n",
		"enum":            "version: 1\ntheme: drak\n",
		"unknown key":     "version: 1\nauth: { trusted_proxy: [] }\n",
		"URL scheme":      "version: 1\nsites: [{ name: A, url: a.example }]\n",
		"required name":   "version: 1\nsites: [{ url: https://a.example }]\n",
		"monitor shape":   "version: 1\ntabs: [{ name: H, groups: [{ tiles: [{ name: A, url: https://a.example, monitor: [x] }] }] }]\n",
		"widget type":     "version: 1\ntabs: [{ name: H, groups: [{ tiles: [{ name: A, url: https://a.example, widget: { url: x } }] }] }]\n",
		"audience name":   "version: 1\naudiences: { Admins: { groups: [a] } }\n",
	} {
		if _, err := Parse("x.yaml", []byte(src)); err == nil {
			t.Errorf("%s: the parser accepts it", name)
		}
		if err := s.Validate(asJSON(t, []byte(src))); err == nil {
			t.Errorf("%s: the schema accepts it", name)
		}
	}
}
