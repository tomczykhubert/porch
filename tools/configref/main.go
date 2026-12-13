// Command configref writes the configuration reference into docs/configuration.md: the part
// between the page's two markers, from the Go types (config.Reference). It is a development tool,
// run by `make generate`; the rest of the page is hand-written and left alone.
package main

import (
	"fmt"
	"os"

	"github.com/tomczykhubert/porch/internal/config"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: configref <path to configuration.md>")
		os.Exit(2)
	}
	if err := update(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, "configref:", err)
		os.Exit(1)
	}
}

// update rewrites the generated part of the page at path.
func update(path string) error {
	doc, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	out, err := config.SpliceReference(string(doc), config.Reference())
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return os.WriteFile(path, []byte(out), 0o644)
}
