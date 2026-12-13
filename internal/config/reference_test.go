package config

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

const referenceFile = "../../docs/configuration.md"

func TestReferenceIsUpToDate(t *testing.T) {
	doc, err := os.ReadFile(referenceFile)
	if err != nil {
		t.Fatal(err)
	}
	want, err := SpliceReference(string(doc), Reference())
	if err != nil {
		t.Fatal(err)
	}
	if string(doc) != want {
		t.Error("docs/configuration.md is out of date: run 'make generate' and commit")
	}
}

var (
	sectionHeading = regexp.MustCompile("^#{3,4} (?:`(.+)`|Widget: (.+)|Top level)$")
	keyRow         = regexp.MustCompile("^\\| `([^`]+)` \\|")
)

// referenceKeys reads the generated reference back: for each section's path, the keys it lists.
// A widget's section is "widget:<type>".
func referenceKeys(t *testing.T) map[string][]string {
	t.Helper()
	keys := map[string][]string{}
	path := ""
	for _, line := range strings.Split(Reference(), "\n") {
		if m := sectionHeading.FindStringSubmatch(line); m != nil {
			switch {
			case m[1] != "":
				path = m[1]
			case m[2] != "":
				path = "widget:" + m[2]
			default:
				path = ""
			}
			keys[path] = nil
		} else if m := keyRow.FindStringSubmatch(line); m != nil {
			keys[path] = append(keys[path], m[1])
		}
	}
	return keys
}

// The reference is written from the Go types and the schema from the same types: a key the
// schema lists and the reference lacks means one of the two walks missed a type.
func TestReferenceListsEverySchemaKey(t *testing.T) {
	sections := referenceKeys(t)
	var walk func(path string, node map[string]any)
	walk = func(path string, node map[string]any) {
		if isSecret(node) {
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
			if !hasKey(sections, path, key) {
				t.Errorf("section %q of the reference has no row for %q", path, key)
			}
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

// hasKey reports whether the section of path lists key. A struct used at two paths has one
// section, at the first: a path without a section is checked against the others.
func hasKey(sections map[string][]string, path, key string) bool {
	if keys, ok := sections[path]; ok {
		return contains(keys, key)
	}
	for _, keys := range sections {
		if contains(keys, key) {
			return true
		}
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

func TestReferenceShowsWhatEachKeyNeeds(t *testing.T) {
	ref := Reference()
	for _, want := range []string{
		"| `version` | `1` | **required** |",
		"| `theme` | one of `system`, `dark`, `light` | `system` |",
		"| `trusted_proxies` | list of IP addresses or CIDRs | — |",
		"| `api_key` | [secret](#secrets) | **required** |",
		"| `groups_separator` | string | — | Separator between groups in the groups header. Default: from the preset, else ','. Example: `\"\\|\"` |",
		"| `authentik` | `X-authentik-username` | `X-authentik-groups` | `\\|` |",
		"#### Widget: proxmox",
	} {
		if !strings.Contains(ref, want) {
			t.Errorf("the reference lacks %q", want)
		}
	}
}

func TestSpliceReplacesOnlyTheGeneratedPart(t *testing.T) {
	doc := "before\n" + referenceBegin + "\nold\n" + referenceEnd + "\nafter\n"
	got, err := SpliceReference(doc, "new\n")
	if err != nil {
		t.Fatal(err)
	}
	want := "before\n" + referenceBegin + "\nnew\n" + referenceEnd + "\nafter\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestSpliceRefusesAFileWithoutExactlyOneMarkerPair(t *testing.T) {
	for name, doc := range map[string]string{
		"no markers":     "text\n",
		"only the begin": referenceBegin + "\n",
		"only the end":   referenceEnd + "\n",
		"end first":      referenceEnd + "\n" + referenceBegin + "\n",
		"twice":          referenceBegin + "\n" + referenceEnd + "\n" + referenceBegin + "\n" + referenceEnd + "\n",
	} {
		if _, err := SpliceReference(doc, "x\n"); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
