package main

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// openAPI is an app's published description of its API, OpenAPI 3 or Swagger 2, in YAML or JSON,
// which YAML includes. It is untrusted: read as a tree, with references followed only within it.
type openAPI struct{ root *yaml.Node }

func parseOpenAPI(data []byte) (openAPI, error) {
	var file yaml.Node
	if err := yaml.Unmarshal(data, &file); err != nil {
		return openAPI{}, fmt.Errorf("parse the spec: %w", err)
	}
	if len(file.Content) == 0 || child(file.Content[0], "paths") == nil {
		return openAPI{}, errors.New("parse the spec: it has no paths")
	}
	return openAPI{file.Content[0]}, nil
}

// changes lists where the spec no longer has what a widget reads.
func (o openAPI) changes(reads []read) []string {
	var changes []string
	for _, r := range reads {
		if change := o.change(r); change != "" {
			changes = append(changes, r.method+" "+r.path+": "+change)
		}
	}
	slices.Sort(changes)
	return slices.Compact(changes)
}

func (o openAPI) change(r read) string {
	item := o.pathItem(r.path)
	if item == nil {
		return "the path is gone"
	}
	operation := o.at(item, strings.ToLower(r.method))
	if operation == nil {
		return "the method is gone"
	}
	schemas := o.alternatives(o.answer(operation))
	if len(schemas) == 0 {
		return "no JSON answer with status 200 is described"
	}
	for i, key := range r.keys {
		if schemas = o.below(schemas, key); len(schemas) > 0 {
			continue
		}
		if i < len(r.keys)-1 {
			return "" // the read of that key says so
		}
		return where(r.keys) + " is gone"
	}
	described := types(schemas)
	for _, recorded := range r.types {
		if len(described) > 0 && !slices.Contains(described, recorded) {
			return fmt.Sprintf("%s is described as %s, and the widget reads %s", where(r.keys), strings.Join(described, " or "), recorded)
		}
	}
	return ""
}

func where(keys []string) string {
	if len(keys) == 0 {
		return "the answer"
	}
	return strings.Join(keys, " → ")
}

// pathItem finds a path as the widget asks it. A {parameter} stands only for a segment with a
// digit, an id: else /issue/{issueId} would pass for /issue/count once that is gone.
func (o openAPI) pathItem(path string) *yaml.Node {
	paths := o.at(o.root, "paths")
	for _, base := range o.basePaths() {
		rest, ok := strings.CutPrefix(path, base)
		if !ok {
			continue
		}
		if item := o.at(paths, rest); item != nil {
			return item
		}
		for i := 0; i+1 < len(paths.Content); i += 2 {
			if matchesTemplate(paths.Content[i].Value, rest) {
				return o.resolve(paths.Content[i+1])
			}
		}
	}
	return nil
}

func matchesTemplate(template, path string) bool {
	return slices.EqualFunc(strings.Split(template, "/"), strings.Split(path, "/"), func(t, p string) bool {
		return t == p || strings.HasPrefix(t, "{") && strings.ContainsAny(p, "0123456789")
	})
}

// basePaths are the paths the API is served under: Swagger 2's basePath, or that of each server of
// OpenAPI 3, whose address may have variables.
func (o openAPI) basePaths() []string {
	if base := child(o.root, "basePath"); base != nil {
		return []string{strings.TrimSuffix(base.Value, "/")}
	}
	servers := child(o.root, "servers")
	if servers == nil {
		return []string{""}
	}
	var bases []string
	for _, server := range servers.Content {
		address := child(server, "url")
		if address == nil {
			continue
		}
		filled := address.Value
		if variables := child(server, "variables"); variables != nil {
			for i := 0; i+1 < len(variables.Content); i += 2 {
				if value := child(variables.Content[i+1], "default"); value != nil {
					filled = strings.ReplaceAll(filled, "{"+variables.Content[i].Value+"}", value.Value)
				}
			}
		}
		if u, err := url.Parse(filled); err == nil {
			bases = append(bases, strings.TrimSuffix(u.Path, "/"))
		}
	}
	return bases
}

// answer is the schema of an operation's answer with status 200, the only one a widget takes.
func (o openAPI) answer(operation *yaml.Node) *yaml.Node {
	response := o.at(operation, "responses", "200")
	if schema := o.at(response, "schema"); schema != nil { // Swagger 2
		return schema
	}
	return o.at(response, "content", "application/json", "schema")
}

// below lists what the schemas say about one step down: a key, or eachItem.
func (o openAPI) below(schemas []*yaml.Node, step string) []*yaml.Node {
	path := []string{"properties", step}
	if step == eachItem {
		path = []string{"items"}
	}
	var found []*yaml.Node
	for _, schema := range schemas {
		found = append(found, o.alternatives(o.at(schema, path...))...)
	}
	return found
}

// alternatives is a schema with every schema it is made of. A key in any of them counts as
// described: allOf adds them up, and in oneOf and anyOf the answer may be any.
func (o openAPI) alternatives(schema *yaml.Node) []*yaml.Node {
	var found []*yaml.Node
	var add func(*yaml.Node)
	add = func(n *yaml.Node) {
		if n = o.resolve(n); n == nil || slices.Contains(found, n) {
			return
		}
		found = append(found, n)
		for _, key := range []string{"allOf", "oneOf", "anyOf"} {
			if parts := child(n, key); parts != nil {
				for _, part := range parts.Content {
					add(part)
				}
			}
		}
	}
	add(schema)
	return found
}

// types lists the JSON types the schemas allow, an integer as a number; none when they name none,
// so anything fits.
func types(schemas []*yaml.Node) []string {
	var types []string
	for _, schema := range schemas {
		if named := child(schema, "type"); named != nil {
			for _, t := range append([]*yaml.Node{named}, named.Content...) { // OpenAPI 3.1 may have a list of them
				if t.Kind == yaml.ScalarNode {
					types = append(types, strings.Replace(t.Value, "integer", "number", 1))
				}
			}
		}
	}
	for _, schema := range schemas {
		if nullable := child(schema, "nullable"); nullable != nil && nullable.Value == "true" && len(types) > 0 {
			types = append(types, "null")
		}
	}
	slices.Sort(types)
	return slices.Compact(types)
}

// at follows keys down from n, through references; nil when one is missing.
func (o openAPI) at(n *yaml.Node, keys ...string) *yaml.Node {
	n = o.resolve(n)
	for _, key := range keys {
		n = o.resolve(child(n, key))
	}
	return n
}

// resolve follows references ("#/components/schemas/Stats") to what they name; nil for one that
// names nothing in the spec. The limit ends a circle of them.
func (o openAPI) resolve(n *yaml.Node) *yaml.Node {
	for range 20 {
		ref := child(n, "$ref")
		if ref == nil || ref.Kind != yaml.ScalarNode {
			return n
		}
		pointer, ok := strings.CutPrefix(ref.Value, "#/")
		if !ok {
			return nil
		}
		n = o.root
		for step := range strings.SplitSeq(pointer, "/") {
			n = child(n, strings.NewReplacer("~1", "/", "~0", "~").Replace(step))
		}
	}
	return nil
}

// child is the value of key in an object; nil when n is not an object with that key.
func child(n *yaml.Node, key string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			if n.Content[i+1].Kind == yaml.AliasNode {
				return n.Content[i+1].Alias
			}
			return n.Content[i+1]
		}
	}
	return nil
}

// testSpec describes one path with the answer's schema, which starts at the end.
const testSpec = `
openapi: 3.0.3
servers: [{url: "{server}/api/v1", variables: {server: {default: "http://localhost:80"}}}]
components:
  schemas:
    Stats: {type: object, properties: {count: {type: integer}, status: {$ref: "#/components/schemas/Status"}}}
    Status: {type: object, properties: {state: {type: string}}}
    Circle: {allOf: [{$ref: "#/components/schemas/Circle"}]}
    Loop: {$ref: "#/components/schemas/Loop"}
paths:
  /stats/{id}: {get: {responses: {200: {content: {application/json: {schema: {type: object}}}}}}}
  /stats:
    get:
      responses:
        200:
          content:
            application/json:
              schema: `

func TestOpenAPIChanges(t *testing.T) {
	const stats = `{$ref: "#/components/schemas/Stats"}`
	get := func(types string, keys ...string) read {
		return read{"GET", "/api/v1/stats", keys, strings.Fields(types)}
	}
	for _, tc := range []struct {
		name, schema string
		read         read
		want         string // after the method and path; "" when nothing changed
	}{
		{"a key behind a reference", stats, get("number", "count"), ""},
		{"a key behind two references", stats, get("string", "status", "state"), ""},
		{"a missing path", stats, read{"GET", "/api/v1/other", nil, nil}, "the path is gone"},
		{"a missing path beside one with a parameter", stats, read{"GET", "/api/v1/stats/count", nil, nil}, "the path is gone"},
		{"a path with an id", stats, read{"GET", "/api/v1/stats/0b5e2f7c", nil, []string{"object"}}, ""},
		{"a path outside the server's base path", stats, read{"GET", "/stats", nil, nil}, "the path is gone"},
		{"a missing method", stats, read{"POST", "/api/v1/stats", nil, nil}, "the method is gone"},
		{"no answer described", `{$ref: "#/components/schemas/None"}`, get("object"), "no JSON answer with status 200 is described"},
		{"a missing key", stats, get("number", "total"), "total is gone"},
		{"a missing key below another", stats, get("string", "status", "name"), "status → name is gone"},
		{"a key below a missing one, which is reported itself", stats, get("string", "health", "state"), ""},
		{"a changed type", stats, get("string", "count"), "count is described as number, and the widget reads string"},
		{"an object where a list was", stats, get("array"), "the answer is described as object, and the widget reads array"},
		{"a key of one part of allOf", `{allOf: [{type: object, properties: {a: {type: string}}}, ` + stats + `]}`, get("number", "count"), ""},
		{"a key in no part of allOf", `{allOf: [{type: object, properties: {a: {type: string}}}, ` + stats + `]}`, get("number", "b"), "b is gone"},
		{"a key of one alternative", `{oneOf: [{type: "null"}, ` + stats + `]}`, get("number", "count"), ""},
		{"a list", `{type: array, items: ` + stats + `}`, get("array"), ""},
		{"a key of a list's items", `{type: array, items: ` + stats + `}`, get("number", eachItem, "count"), ""},
		{"a missing key of a list's items", `{type: array, items: ` + stats + `}`, get("number", eachItem, "total"), "[] → total is gone"},
		{"a nullable key", `{properties: {a: {type: string, nullable: true}}}`, get("null string", "a"), ""},
		{"a nullable reference in allOf", `{properties: {a: {allOf: [` + stats + `], nullable: true}}}`, get("null object", "a"), ""},
		{"a null among the types", `{properties: {a: {type: [string, "null"]}}}`, get("null", "a"), ""},
		{"a key that is null no more", `{properties: {a: {type: string}}}`, get("null string", "a"), "a is described as string, and the widget reads null"},
		{"a key without a type", `{properties: {a: {description: Anything}}}`, get("number", "a"), ""},
		{"a schema made of itself", `{$ref: "#/components/schemas/Circle"}`, get("number", "a"), "a is gone"},
		{"a reference to itself", `{$ref: "#/components/schemas/Loop"}`, get("object"), "no JSON answer with status 200 is described"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spec, err := parseOpenAPI([]byte(testSpec + tc.schema))
			if err != nil {
				t.Fatal(err)
			}
			if got := spec.change(tc.read); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestOpenAPIReadsSwagger2(t *testing.T) {
	spec, err := parseOpenAPI([]byte(`{"swagger": "2.0", "basePath": "/api/v2/",
		"paths": {"/alerts": {"get": {"responses": {"200": {"schema": {"$ref": "#/definitions/alerts"}}}}}},
		"definitions": {"alerts": {"type": "array", "items": {"properties": {"state": {"type": "string"}}}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	got := spec.changes([]read{
		{"GET", "/api/v2/alerts", []string{eachItem, "state"}, []string{"string"}},
		{"GET", "/api/v2/alerts", []string{eachItem, "mutedBy"}, []string{"array"}},
	})
	if want := []string{"GET /api/v2/alerts: [] → mutedBy is gone"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestParseOpenAPIRefusesAnythingElse(t *testing.T) {
	for _, data := range []string{"", "<html></html>", "[1]", "{a: 1}", "\t{"} {
		if _, err := parseOpenAPI([]byte(data)); err == nil {
			t.Errorf("%q was taken for a spec", data)
		}
	}
}
