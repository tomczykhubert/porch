package config

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// Error is one problem in the config file.
type Error struct {
	Line, Column int
	// Path is where the problem is, e.g. "tabs[0].groups[1].tiles[2].url"; empty for the root.
	Path string
	Msg  string
}

func (e Error) String() string {
	pos := fmt.Sprintf("%d:%d", e.Line, e.Column)
	if e.Line == 0 {
		pos = "-"
	}
	if e.Path == "" {
		return fmt.Sprintf("%-6s %s", pos, e.Msg)
	}
	return fmt.Sprintf("%-6s %s: %s", pos, e.Path, e.Msg)
}

// Errors is every problem found in a config file, in the order they appear in it. Parse returns
// it as its error.
type Errors struct {
	File string
	List []Error
}

func newErrors(file string, list []Error) *Errors {
	slices.SortStableFunc(list, func(a, b Error) int {
		return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Column, b.Column))
	})
	return &Errors{File: file, List: list}
}

func (e *Errors) Error() string {
	var b strings.Builder
	noun := "errors"
	if len(e.List) == 1 {
		noun = "error"
	}
	fmt.Fprintf(&b, "%s: %d %s", e.File, len(e.List), noun)
	for _, err := range e.List {
		b.WriteString("\n  ")
		b.WriteString(err.String())
	}
	return b.String()
}
