package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tomczykhubert/porch/internal/config"
)

// The check that the committed docs are current: every widget type has its keys in exactly one
// page under docs/widgets, and no generated part differs from what the types give.
func TestTheDocsAreUpToDate(t *testing.T) {
	pages, err := generate("../../docs")
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range pages {
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("%s is out of date: run 'make generate' and commit", path)
		}
	}
}

func TestUpdateWritesTheGeneratedPartsAndKeepsTheRest(t *testing.T) {
	docs := writeDocs(t, map[string]string{
		"configuration.md":  "# Configuration\n\nhand-written\n\n" + config.ReferenceBegin + "\nstale\n" + config.ReferenceEnd + "\n\nalso hand-written\n",
		"widgets/apps.md":   "# Apps\n\nabout the apps\n\n" + staleKeysOfEveryType(),
		"widgets/README.md": "# Widgets\n\nno keys here\n",
	})
	if err := update(docs); err != nil {
		t.Fatal(err)
	}
	apps := []string{"# Apps\n\nabout the apps\n"}
	for _, widgetType := range config.WidgetTypes {
		keys, _ := config.WidgetKeys(widgetType)
		apps = append(apps, config.WidgetKeysBegin(widgetType)+"\n"+keys+config.WidgetKeysEnd(widgetType)+"\n\nnotes on "+widgetType+"\n")
	}
	for _, tc := range []struct {
		page string
		want []string
	}{
		{"configuration.md", []string{"# Configuration\n\nhand-written\n", config.Reference(), "\nalso hand-written\n"}},
		{"widgets/apps.md", apps},
		{"widgets/README.md", []string{"# Widgets\n\nno keys here\n"}},
	} {
		got, err := os.ReadFile(filepath.Join(docs, tc.page))
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range tc.want {
			if !strings.Contains(string(got), want) {
				t.Errorf("%s lacks %q", tc.page, want[:min(len(want), 40)])
			}
		}
		if strings.Contains(string(got), "stale") {
			t.Errorf("%s still has its stale part", tc.page)
		}
	}
}

func TestUpdateRefusesDocsItCannotPlaceEveryTableIn(t *testing.T) {
	reference := config.ReferenceBegin + "\n" + config.ReferenceEnd + "\n"
	for _, tc := range []struct {
		name    string
		pages   map[string]string
		wantErr string
	}{
		{
			name:    "configuration.md without markers",
			pages:   map[string]string{"configuration.md": "# Configuration\n", "widgets/apps.md": staleKeysOfEveryType()},
			wantErr: "configuration.md: the page needs each of these markers exactly once",
		},
		{
			name: "a widget type's markers in configuration.md",
			pages: map[string]string{
				"configuration.md": reference + config.WidgetKeysBegin("jellyfin") + "\n" + config.WidgetKeysEnd("jellyfin") + "\n",
				"widgets/apps.md":  staleKeysOfEveryType(),
			},
			wantErr: "configuration.md: a widget type's keys belong in a page of",
		},
		{
			name: "a misspelled marker beside the type's own",
			pages: map[string]string{
				"configuration.md": reference, "widgets/apps.md": staleKeysOfEveryType(),
				"widgets/more.md": "<!-- begin generated keys: Jellyfin; -->\nstale\n<!-- end generated keys: Jellyfin -->\n",
			},
			wantErr: `more.md: a marker names "Jellyfin", which is no widget type`,
		},
		{
			name:    "a widget type with no page",
			pages:   map[string]string{"configuration.md": reference, "widgets/apps.md": withoutKeysOf("jellyfin")},
			wantErr: `holds the keys of widget type "jellyfin"`,
		},
		{
			name: "a widget type in two pages",
			pages: map[string]string{
				"configuration.md": reference, "widgets/apps.md": staleKeysOfEveryType(),
				"widgets/more.md": config.WidgetKeysBegin("jellyfin") + "\n" + config.WidgetKeysEnd("jellyfin") + "\n",
			},
			wantErr: `widget type "jellyfin" has its keys in two pages`,
		},
		{
			name: "a marker for an unknown type",
			pages: map[string]string{
				"configuration.md": reference, "widgets/apps.md": staleKeysOfEveryType(),
				"widgets/more.md": config.WidgetKeysBegin("jelyfin") + "\n" + config.WidgetKeysEnd("jelyfin") + "\n",
			},
			wantErr: `more.md: a marker names "jelyfin", which is no widget type`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			docs := writeDocs(t, tc.pages)
			err := update(docs)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("got error %v, want one with %q", err, tc.wantErr)
			}
			for page, before := range tc.pages {
				after, err := os.ReadFile(filepath.Join(docs, page))
				if err != nil {
					t.Fatal(err)
				}
				if string(after) != before {
					t.Errorf("%s was rewritten although the docs were refused", page)
				}
			}
		})
	}
}

// writeDocs writes pages, by path, into a new docs directory.
func writeDocs(t *testing.T, pages map[string]string) string {
	t.Helper()
	docs := t.TempDir()
	if err := os.Mkdir(filepath.Join(docs, "widgets"), 0o755); err != nil {
		t.Fatal(err)
	}
	for page, text := range pages {
		if err := os.WriteFile(filepath.Join(docs, page), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return docs
}

// staleKeysOfEveryType is the body of a page with every widget type's markers around a stale table.
func staleKeysOfEveryType() string {
	var page strings.Builder
	for _, widgetType := range config.WidgetTypes {
		page.WriteString(config.WidgetKeysBegin(widgetType) + "\nstale\n" + config.WidgetKeysEnd(widgetType) + "\n\nnotes on " + widgetType + "\n\n")
	}
	return page.String()
}

// withoutKeysOf is that body with one type's markers left out.
func withoutKeysOf(widgetType string) string {
	gone := config.WidgetKeysBegin(widgetType) + "\nstale\n" + config.WidgetKeysEnd(widgetType) + "\n"
	return strings.Replace(staleKeysOfEveryType(), gone, "", 1)
}
