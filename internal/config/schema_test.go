package config

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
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
		"missing version":       "locale: en\n",
		"enum":                  "version: 1\ntheme: drak\n",
		"unknown key":           "version: 1\nauth: { trusted_proxy: [] }\n",
		"URL scheme":            "version: 1\nsites: [{ name: A, url: a.example }]\n",
		"required name":         "version: 1\nsites: [{ url: https://a.example }]\n",
		"monitor shape":         "version: 1\ntabs: [{ name: H, groups: [{ tiles: [{ name: A, url: https://a.example, monitor: [x] }] }] }]\n",
		"other_apps with a key": "version: 1\ntabs: [{ name: H, groups: [{ tiles: [{ other_apps: { rows: 2 } }] }] }]\n",
		"other_apps and a name": "version: 1\ntabs: [{ name: H, groups: [{ tiles: [{ other_apps: {}, name: A }] }] }]\n",
		"widget type":           "version: 1\ntabs: [{ name: H, groups: [{ tiles: [{ name: A, url: https://a.example, widget: { url: x } }] }] }]\n",
		"audience name":         "version: 1\naudiences: { Admins: { groups: [a] } }\n",
		"audience of neither":   "version: 1\naudiences: { admin: {} }\n",
		"audience of both":      userAudienceSrc("{ groups: [family], users: [alice] }"),
		"audience of no users":  userAudienceSrc("{ users: [] }"),
		"an empty user name":    userAudienceSrc(`{ users: [""] }`),
		"icon shape":            "version: 1\nsites: [{ name: A, url: https://a.example, icon: [a.svg] }]\n",
		"icon pair half":        "version: 1\nsites: [{ name: A, url: https://a.example, icon: { light: a.svg } }]\n",
		"icon pair key":         "version: 1\nsites: [{ name: A, url: https://a.example, icon: { light: a.svg, dark: b.svg, size: 2 } }]\n",
		"empty audiences entry": siteAudiencesSrc("[[]]"),
		"nested audiences":      siteAudiencesSrc("[[[admin]]]"),
		"unknown field":         seerrFieldsSrc("[pendng]"),
		"four fields":           seerrFieldsSrc("[pending, total, issues, approved]"),
		"a field twice":         seerrFieldsSrc("[pending, pending]"),
		"no field":              seerrFieldsSrc("[]"),
		"fields as text":        seerrFieldsSrc("pending"),
		"an unquoted value":     alertFilterSrc(" ['severity!=none']"),
		"two matchers in one":   alertFilterSrc(` ['severity!="none",job="x"']`),
		"no matcher":            alertFilterSrc(" []"),
		"an unknown escape":     alertFilterSrc(` ['instance="\x41"']`),
		"a space in a matcher":  alertFilterSrc(` ['severity!= "none"']`),
	} {
		if _, err := Parse("x.yaml", []byte(src)); err == nil {
			t.Errorf("%s: the parser accepts it", name)
		}
		if err := s.Validate(asJSON(t, []byte(src))); err == nil {
			t.Errorf("%s: the schema accepts it", name)
		}
	}
}

// A widget's name is written in widgetConfigs, on its struct's type key and in the decoder's
// switch: this keeps the three in step.
func TestWidgetTypeNameIsTheSameEverywhere(t *testing.T) {
	for _, w := range widgetConfigs {
		var enum []string
		for _, f := range fieldsOf(reflect.TypeOf(w.config)) {
			if f.name == "type" {
				enum = f.enum
			}
		}
		if !slices.Equal(enum, []string{w.name}) {
			t.Errorf("%s: the type key's enum is %v, want [%s]", w.name, enum, w.name)
		}
		src := "version: 1\ntabs: [{ name: T, groups: [{ tiles: [{ name: A, url: 'https://a.example', widget: { type: " + w.name + " } }] }] }]\n"
		if _, err := Parse("x.yaml", []byte(src)); err != nil && strings.Contains(err.Error(), "unknown widget type") {
			t.Errorf("%s: the decoder does not know the type: %v", w.name, err)
		}
	}
}
