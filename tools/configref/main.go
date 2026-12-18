// Command configref writes the configuration reference into the docs: the general keys into
// docs/configuration.md (config.Reference) and each widget type's keys into its page under
// docs/widgets (config.WidgetKeys), between the pages' markers. It is a development tool, run by
// `make generate`; the rest of each page is hand-written and left alone.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/tomczykhubert/porch/internal/config"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: configref <path to docs>")
		os.Exit(2)
	}
	if err := update(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, "configref:", err)
		os.Exit(1)
	}
}

// update rewrites the generated parts of the pages under docs. Nothing is written when a page is
// refused. A write that fails stops the run with the pages before it already written: the next
// run writes them all again.
func update(docs string) error {
	pages, err := generate(docs)
	if err != nil {
		return err
	}
	for path, page := range pages {
		if err := os.WriteFile(path, []byte(page), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// generate returns the pages under docs that hold generated keys, by path, as they should read.
func generate(docs string) (map[string]string, error) {
	path := filepath.Join(docs, "configuration.md")
	doc, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	page, err := config.SpliceReference(string(doc), config.Reference())
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	// Only the pages under docs/widgets are searched for a widget type's markers, so a pair here
	// would hold a table that is never written.
	if _, types, err := config.SpliceWidgetKeys(string(doc)); err != nil || len(types) > 0 {
		return nil, fmt.Errorf("%s: a widget type's keys belong in a page of %s, not here", path, filepath.Join(docs, "widgets"))
	}
	pages := map[string]string{path: page}
	if err := generateWidgetPages(filepath.Join(docs, "widgets"), pages); err != nil {
		return nil, err
	}
	return pages, nil
}

// generateWidgetPages adds the pages of dir that hold widget keys. A widget type's page is the one
// with its markers, so every type needs them in exactly one page.
func generateWidgetPages(dir string, pages map[string]string) error {
	paths, err := filepath.Glob(filepath.Join(dir, "*.md"))
	if err != nil {
		return err
	}
	pageOf := map[string]string{}
	for _, path := range paths {
		doc, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		page, types, err := config.SpliceWidgetKeys(string(doc))
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if len(types) > 0 {
			pages[path] = page
		}
		for _, widgetType := range types {
			if other, ok := pageOf[widgetType]; ok {
				return fmt.Errorf("widget type %q has its keys in two pages, %s and %s", widgetType, other, path)
			}
			pageOf[widgetType] = path
		}
	}
	for _, widgetType := range config.WidgetTypes {
		if _, ok := pageOf[widgetType]; !ok {
			return fmt.Errorf("no page in %s holds the keys of widget type %q: add these markers to its page:\n%s\n%s",
				dir, widgetType, config.WidgetKeysBegin(widgetType), config.WidgetKeysEnd(widgetType))
		}
	}
	return nil
}
