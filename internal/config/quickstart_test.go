package config

import (
	"os"
	"regexp"
	"strings"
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
		if !blocks[normaliseLineEndings(string(file))] {
			t.Errorf("README.md has no code block equal to %s", path)
		}
	}
}

// The README's forward-auth snippet is only a fragment, so it is not compared with a file; this
// makes a renamed or removed key fail here instead of silently misleading readers.
func TestReadmeForwardAuthSnippetIsValidConfig(t *testing.T) {
	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	var snippet string
	for text := range fencedBlocks(string(readme)) {
		if strings.HasPrefix(text, "auth:\n  mode: forward") {
			snippet = text
		}
	}
	if snippet == "" {
		t.Fatal("README.md has no code block starting with `auth:` and `mode: forward`")
	}
	if _, err := Parse("README.md", []byte("version: 1\n\n"+snippet)); err != nil {
		t.Errorf("the README's forward-auth snippet is not a valid config: %v", err)
	}
}

// fence matches a fenced code block: its info string (```yaml, ```sh, or none) and its text.
var fence = regexp.MustCompile("(?s)```([^\\n]*)\\n(.*?)```")

// fencedBlock is one fenced code block of a Markdown file.
type fencedBlock struct{ info, text string }

// fencedBlocksWithInfo lists the fenced code blocks of a Markdown file in order, each text with
// its final newline, like a file.
func fencedBlocksWithInfo(markdown string) []fencedBlock {
	var blocks []fencedBlock
	for _, m := range fence.FindAllStringSubmatch(normaliseLineEndings(markdown), -1) {
		blocks = append(blocks, fencedBlock{info: m[1], text: m[2]})
	}
	return blocks
}

// fencedBlocks is the set of the texts of a Markdown file's fenced code blocks.
func fencedBlocks(markdown string) map[string]bool {
	blocks := map[string]bool{}
	for _, b := range fencedBlocksWithInfo(markdown) {
		blocks[b.text] = true
	}
	return blocks
}

// normaliseLineEndings makes a checkout with CRLF line endings compare equal to one with LF.
func normaliseLineEndings(text string) string {
	return strings.ReplaceAll(text, "\r\n", "\n")
}
