package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tomczykhubert/porch/internal/config"
)

func TestUpdateWritesTheReferenceAndKeepsTheRest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "configuration.md")
	page := "# Configuration\n\nhand-written\n\n<!-- begin generated keys: `make generate` writes this part from internal/config; edit the doc and example tags there -->\nstale\n<!-- end generated keys -->\n\nalso hand-written\n"
	if err := os.WriteFile(path, []byte(page), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := update(path); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"# Configuration\n\nhand-written\n", config.Reference(), "\nalso hand-written\n"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("the page lacks %q", want[:min(len(want), 40)])
		}
	}
	if strings.Contains(string(got), "stale") {
		t.Error("the stale part is still there")
	}
}

func TestUpdateRefusesAFileWithoutMarkers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "configuration.md")
	if err := os.WriteFile(path, []byte("# Configuration\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := update(path); err == nil {
		t.Error("no error")
	}
}
