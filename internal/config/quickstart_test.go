package config

import (
	"os"
	"regexp"
	"testing"
)

// The README shows the quick start's two files in full, so that a reader sees exactly what they
// run. This keeps those copies equal to the files CI starts.
func TestReadmeShowsTheQuickStartFilesVerbatim(t *testing.T) {
	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	blocks := fencedBlocks(string(readme))

	for _, path := range []string{
		"../../examples/quickstart/compose.yaml",
		"../../examples/quickstart/config/porch.yaml",
	} {
		file, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !blocks[string(file)] {
			t.Errorf("README.md has no code block equal to %s", path)
		}
	}
}

var fence = regexp.MustCompile("(?s)```[a-z]*\\n(.*?)```")

// fencedBlocks is the set of the texts of the README's fenced code blocks, each with its final
// newline, like a file.
func fencedBlocks(markdown string) map[string]bool {
	blocks := map[string]bool{}
	for _, m := range fence.FindAllStringSubmatch(markdown, -1) {
		blocks[m[1]] = true
	}
	return blocks
}
