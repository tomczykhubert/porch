package config

import (
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const referenceFile = "../../docs/configuration.md"

var (
	sectionHeading = regexp.MustCompile("^### (?:`(.+)`|Top level)$")
	keyRow         = regexp.MustCompile("^\\| `([^`]+)` \\|")
)

// referenceKeys reads the generated tables back: for each section's path, the keys it lists.
// A widget type's table is "widget:<type>".
func referenceKeys(t *testing.T) map[string][]string {
	t.Helper()
	keys := map[string][]string{}
	path := ""
	inKeys := false // in a table of keys, not the table of presets
	for _, line := range strings.Split(Reference(), "\n") {
		if strings.HasPrefix(line, "| Key |") || strings.HasPrefix(line, "| Preset |") {
			inKeys = strings.HasPrefix(line, "| Key |")
		}
		if m := sectionHeading.FindStringSubmatch(line); m != nil {
			path = m[1]
			keys[path] = nil
		} else if m := keyRow.FindStringSubmatch(line); m != nil && inKeys {
			keys[path] = append(keys[path], m[1])
		}
	}
	for _, widgetType := range WidgetTypes {
		table, _ := WidgetKeys(widgetType)
		for _, line := range strings.Split(table, "\n") {
			if m := keyRow.FindStringSubmatch(line); m != nil {
				keys["widget:"+widgetType] = append(keys["widget:"+widgetType], m[1])
			}
		}
	}
	return keys
}

// The reference is written from the Go types and the schema from the same types: each object
// the schema describes must have a table listing exactly its keys, so a walk that skips a type, or
// a key, shows up here. An object used at two paths (Link) has one table, at the first path.
func TestReferenceHasATablePerSchemaObject(t *testing.T) {
	want := map[string][]string{} // path -> keys the schema lists there
	var walk func(path string, node map[string]any)
	walk = func(path string, node map[string]any) {
		if isSecret(node) || isIcon(node) {
			return
		}
		if branches, ok := node["oneOf"].([]any); ok {
			for _, b := range branches {
				branch := b.(map[string]any)
				if enum := typeEnum(branch); enum != "" {
					walk("widget:"+enum, branch)
				} else {
					walk(path, branch)
				}
			}
			return
		}
		if items, ok := node["items"].(map[string]any); ok {
			walk(path+"[]", items)
		}
		if extra, ok := node["additionalProperties"].(map[string]any); ok {
			walk(path+".<name>", extra)
		}
		props, _ := node["properties"].(map[string]any)
		for key, p := range props {
			want[path] = append(want[path], key)
			child := key
			if path != "" {
				child = path + "." + key
			}
			if strings.HasPrefix(path, "widget:") {
				child = path // a widget's keys are all leaves: nothing below to name
			}
			walk(child, p.(map[string]any))
		}
	}
	walk("", Schema())

	got := referenceKeys(t)
	for path, keys := range want {
		if listed, ok := got[path]; ok {
			if !sameKeys(listed, keys) {
				t.Errorf("table %q lists %v, the schema has %v", path, listed, keys)
			}
		} else if !anyTableHas(got, keys) {
			t.Errorf("no table lists the keys of %q: %v", path, keys)
		}
	}
	for path := range got {
		if _, ok := want[path]; !ok {
			t.Errorf("table %q is not an object of the schema", path)
		}
	}
}

// anyTableHas reports whether some table lists exactly keys.
func anyTableHas(tables map[string][]string, keys []string) bool {
	for _, listed := range tables {
		if sameKeys(listed, keys) {
			return true
		}
	}
	return false
}

func sameKeys(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}

var (
	sectionLink = regexp.MustCompile(`\]\(([^)#]*)#([^)]*)\)`)
	pageHeading = regexp.MustCompile("^#{2,4} (.+)$")
)

// Every link in the generated tables to a section of docs/configuration.md must reach a heading
// there, of a generated table or of the hand-written parts: within the page from the reference,
// and by the way to it from a widget's page under docs/widgets.
func TestGeneratedLinksReachAHeadingOfTheReferencePage(t *testing.T) {
	doc, err := os.ReadFile(referenceFile)
	if err != nil {
		t.Fatal(err)
	}
	page, err := SpliceReference(string(doc), Reference())
	if err != nil {
		t.Fatal(err)
	}
	headings := map[string]bool{}
	for _, line := range strings.Split(page, "\n") {
		if m := pageHeading.FindStringSubmatch(line); m != nil {
			headings[anchor(m[1])] = true
		}
	}
	tables := map[string]string{"": Reference()} // the way to the reference page -> the tables that link by it
	for _, widgetType := range WidgetTypes {
		keys, _ := WidgetKeys(widgetType)
		tables["../configuration.md"] += keys
	}
	for wantPage, generated := range tables {
		links := sectionLink.FindAllStringSubmatch(generated, -1)
		if len(links) == 0 {
			t.Fatalf("the tables linking by %q have no links to a section: the pattern is wrong", wantPage)
		}
		for _, m := range links {
			if m[1] != wantPage {
				t.Errorf("a table links to %s#%s, want the page %q", m[1], m[2], wantPage)
			}
			if !headings[m[2]] {
				t.Errorf("a table links to #%s, which is no heading of docs/configuration.md", m[2])
			}
		}
	}
}

// isSecret reports whether a schema node is a secret's: its keys, env and file, have no section.
func isSecret(node map[string]any) bool {
	branches, _ := node["oneOf"].([]any)
	if len(branches) != 2 {
		return false
	}
	for _, b := range branches {
		props, _ := b.(map[string]any)["properties"].(map[string]any)
		_, env := props["env"]
		_, file := props["file"]
		if !env && !file {
			return false
		}
	}
	return true
}

// isIcon reports whether a schema node is an icon's: its pair's keys, light and dark, have no
// section (the hand-written Icons part of the page describes them).
func isIcon(node map[string]any) bool {
	return reflect.DeepEqual(node["oneOf"], Icon{}.jsonSchema()["oneOf"])
}

// typeEnum returns the widget type a schema branch is for, or "".
func typeEnum(branch map[string]any) string {
	props, _ := branch["properties"].(map[string]any)
	typ, _ := props["type"].(map[string]any)
	enum, _ := typ["enum"].([]any)
	if len(enum) == 1 {
		s, _ := enum[0].(string)
		return s
	}
	return ""
}

func TestReferenceShowsWhatEachKeyNeeds(t *testing.T) {
	ref := Reference()
	for _, want := range []string{
		"| `version` | `1` | **required** |",
		"| `theme` | one of `system`, `dark`, `light` | `system` |",
		"| `trusted_proxies` | list of IP addresses or CIDRs | — |",
		"| `widget` | [widget](#widgets) | — |",
		"| `groups_separator` | string | — | Separator between groups in the groups header. Default: from the preset, else ','. Example: `\"\\|\"` |",
		"| `authentik` | `X-authentik-username` | `X-authentik-groups` | `\\|` |",
		"| `audiences` | [audiences](#audiences) | — |",
	} {
		if !strings.Contains(ref, want) {
			t.Errorf("the reference lacks %q", want)
		}
	}
}

func TestReferenceLeavesTheWidgetTypesKeysToTheirPages(t *testing.T) {
	if ref := Reference(); strings.Contains(ref, "| `type` |") || !strings.Contains(ref, "(widgets/README.md)") {
		t.Error("the reference should link to docs/widgets and hold no widget type's table")
	}
}

func TestWidgetKeysShowWhatEachKeyNeeds(t *testing.T) {
	for _, tc := range []struct{ widgetType, want string }{
		{"proxmox", "| `type` | `proxmox` | **required** |"},
		{"immich", "| `api_key` | [secret](../configuration.md#secrets) | **required** |"},
		{"immich", "| `url` | [URL](../configuration.md#addresses) | **required** |"},
		{"immich", "| `audiences` | [audiences](../configuration.md#audiences) | — |"},
		{"seerr", "| `fields` | list of any of `pending`, `processing`, `issues`, `approved`, `completed`, `total` | `[pending, processing, issues]` |"},
	} {
		keys, ok := WidgetKeys(tc.widgetType)
		if !ok {
			t.Fatalf("no keys for %q", tc.widgetType)
		}
		if !strings.Contains(keys, tc.want) {
			t.Errorf("the keys of %s lack %q", tc.widgetType, tc.want)
		}
	}
	if _, ok := WidgetKeys("nonesuch"); ok {
		t.Error("keys for a type that does not exist")
	}
}

func TestReferenceNamesEveryPathOfASharedTable(t *testing.T) {
	want := "The same keys at `header.links[]` and `tabs[].groups[].links[]`."
	if !strings.Contains(Reference(), want) {
		t.Errorf("the reference lacks %q", want)
	}
}

func TestReferenceListsPresetsInTheOrderOfTheEnum(t *testing.T) {
	var enum []string
	for _, f := range fieldsOf(reflect.TypeOf(Auth{})) {
		if f.name == "preset" {
			enum = f.enum
		}
	}
	var rows []string
	for _, line := range strings.Split(Reference(), "\n") {
		for _, name := range enum {
			if strings.HasPrefix(line, "| `"+name+"` | `") {
				rows = append(rows, name)
			}
		}
	}
	if !slices.Equal(rows, enum) {
		t.Errorf("presets table lists %v, want the enum's order %v", rows, enum)
	}
}

func TestSpliceReplacesOnlyTheGeneratedPart(t *testing.T) {
	doc := "before\n" + ReferenceBegin + "\nold\n" + ReferenceEnd + "\nafter\n"
	got, err := SpliceReference(doc, "new\n")
	if err != nil {
		t.Fatal(err)
	}
	want := "before\n" + ReferenceBegin + "\nnew\n" + ReferenceEnd + "\nafter\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestSpliceRefusesAFileWithoutExactlyOneMarkerPair(t *testing.T) {
	for name, doc := range map[string]string{
		"no markers":     "text\n",
		"only the begin": ReferenceBegin + "\n",
		"only the end":   ReferenceEnd + "\n",
		"end first":      ReferenceEnd + "\n" + ReferenceBegin + "\n",
		"twice":          ReferenceBegin + "\n" + ReferenceEnd + "\n" + ReferenceBegin + "\n" + ReferenceEnd + "\n",
	} {
		if _, err := SpliceReference(doc, "x\n"); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestSpliceWidgetKeysRewritesEachTypesTableAndNothingElse(t *testing.T) {
	sonarr, _ := WidgetKeys("sonarr")
	radarr, _ := WidgetKeys("radarr")
	page := "# Sonarr and Radarr\n\n" + WidgetKeysBegin("sonarr") + "\nold\n" + WidgetKeysEnd("sonarr") +
		"\n\nbetween\n\n" + WidgetKeysBegin("radarr") + "\n" + WidgetKeysEnd("radarr") + "\n\nafter\n"
	got, types, err := SpliceWidgetKeys(page)
	if err != nil {
		t.Fatal(err)
	}
	want := "# Sonarr and Radarr\n\n" + WidgetKeysBegin("sonarr") + "\n" + sonarr + WidgetKeysEnd("sonarr") +
		"\n\nbetween\n\n" + WidgetKeysBegin("radarr") + "\n" + radarr + WidgetKeysEnd("radarr") + "\n\nafter\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if !slices.Equal(types, []string{"sonarr", "radarr"}) {
		t.Errorf("got the types %v, want sonarr and radarr", types)
	}
}

func TestSpliceWidgetKeysLeavesAPageWithoutMarkersAlone(t *testing.T) {
	page := "# Widgets\n\n" + ReferenceBegin + "\n" + ReferenceEnd + "\n"
	got, types, err := SpliceWidgetKeys(page)
	if err != nil || got != page || len(types) != 0 {
		t.Errorf("got %q, types %v, error %v; want the page as it was", got, types, err)
	}
}

func TestSpliceWidgetKeysRefusesMarkersItCannotFill(t *testing.T) {
	begin, end := WidgetKeysBegin("immich"), WidgetKeysEnd("immich")
	for _, tc := range []struct{ name, page, wantErr string }{
		{"an unknown type", WidgetKeysBegin("imich") + "\n" + WidgetKeysEnd("imich") + "\n", `a marker names "imich", which is no widget type`},
		{"a type in capitals", WidgetKeysBegin("Immich") + "\n" + WidgetKeysEnd("Immich") + "\n", `a marker names "Immich", which is no widget type`},
		{"a type with a hyphen, beside the type's own markers", begin + "\n" + end + "\n" + WidgetKeysBegin("im-mich") + "\n" + WidgetKeysEnd("im-mich") + "\n", `a marker names "im-mich", which is no widget type`},
		{"no space before the type", "<!-- begin generated keys:immich; -->\n<!-- end generated keys:immich -->\n", "each of these markers exactly once"},
		{"an end closed without a space", begin + "\n<!-- end generated keys: immich-->\n", "each of these markers exactly once"},
		{"only the begin", begin + "\n", "each of these markers exactly once"},
		{"only the end", end + "\n", "each of these markers exactly once"},
		{"a begin with other words", "<!-- begin generated keys: immich -->\n" + end + "\n", "each of these markers exactly once"},
		{"end first", end + "\n" + begin + "\n", "comes before"},
		{"twice", begin + "\n" + end + "\n" + begin + "\n" + end + "\n", "each of these markers exactly once"},
	} {
		_, _, err := SpliceWidgetKeys(tc.page)
		if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
			t.Errorf("%s: got error %v, want one with %q", tc.name, err, tc.wantErr)
		}
	}
}
