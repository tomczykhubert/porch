package server

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// cells builds a group's grid from letters: P a plain tile, W a widget tile.
func cells(kinds string) []tileView {
	var out []tileView
	for i, k := range kinds {
		c := tileView{Name: fmt.Sprintf("%c%d", k, i)}
		if k == 'W' {
			c.Widget = &widgetView{}
		}
		out = append(out, c)
	}
	return out
}

func TestLoneTiles(t *testing.T) {
	for _, tc := range []struct {
		kinds string
		want  []bool
	}{
		{"P", []bool{true}},
		{"PP", []bool{false, false}},
		{"WPW", []bool{false, true, false}},
		{"PPPW", []bool{false, false, true, false}},
		{"PWPPP", []bool{true, false, false, false, true}},
	} {
		got := make([]bool, len(tc.kinds))
		c := cells(tc.kinds)
		placeInGrid(c)
		for i := range c {
			got[i] = c[i].Lone
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: lone %v, want %v", tc.kinds, got, tc.want)
		}
	}
}

// No row has a hole in any group where widget tiles take the row, as page.css sizes the cells.
func TestNoRowHasAHoleWhereWidgetTilesTakeTheRow(t *testing.T) {
	for _, kinds := range groupsOfTiles(12) {
		c := cells(kinds)
		placeInGrid(c)
		widths := make([]int, len(c))
		for i := range c {
			widths[i] = 1
			if strings.Contains(c[i].CellClass(), "row-wide") {
				widths[i] = 2
			}
		}
		if rows := gridRows(widths, 2); !allFull(rows, 2) {
			t.Errorf("%s: rows %v", kinds, rows)
		}
	}
}

// groupsOfTiles lists every grid of up to n cells, plain and widget tiles.
func groupsOfTiles(n int) []string {
	tiles := []string{""}
	var out []string
	for range n {
		var longer []string
		for _, s := range tiles {
			longer = append(longer, s+"P", s+"W")
		}
		out = append(out, longer...)
		tiles = longer
	}
	return out
}

// gridRows places cells of these widths in order, as the grid does without dense packing: a cell
// that does not fit in what is left of a row starts the next one. Each row is its cells' widths.
func gridRows(widths []int, columns int) [][]int {
	rows := [][]int{{}}
	for _, w := range widths {
		last := &rows[len(rows)-1]
		if sum(*last)+w > columns {
			rows = append(rows, []int{})
			last = &rows[len(rows)-1]
		}
		*last = append(*last, w)
	}
	return rows
}

func allFull(rows [][]int, columns int) bool {
	return !slices.ContainsFunc(rows, func(r []int) bool { return sum(r) != columns })
}

func sum(r []int) int {
	n := 0
	for _, w := range r {
		n += w
	}
	return n
}
