package server

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// cells builds a group's grid from letters: P a plain tile, W a widget tile, E the Other apps entry.
func cells(kinds string) []tileView {
	var out []tileView
	for i, k := range kinds {
		c := tileView{Name: fmt.Sprintf("%c%d", k, i)}
		switch k {
		case 'W':
			c.Widget = &widgetView{}
		case 'E':
			c.OtherApps = &otherAppsView{}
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
		{"PEP", []bool{true, false, true}},
		{"EPP", []bool{false, false, false}},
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

// Where the entry would not fit in what is left of a row, the tile before it takes the rest, at
// each column count where widget tiles take one column.
func TestTileBeforeTheEntryFillsTheHoleItWouldLeave(t *testing.T) {
	for _, tc := range []struct {
		kinds string
		want  map[int][]int // cell -> the column counts it fills at
	}{
		{"EPP", nil},
		{"PE", map[int][]int{0: {2}}},
		{"PEP", map[int][]int{0: {2}}},
		{"PPE", map[int][]int{1: {3}}},
		{"PPPE", map[int][]int{2: {2, 4}}},
		{"PPPPE", map[int][]int{3: {5}}},
		{"PPPPPE", map[int][]int{4: {2, 3, 6}}},
		{"PPPPPPPE", map[int][]int{6: {2, 4}}},
		{"PPPPPPPPPE", map[int][]int{8: {2, 5}}},
		{"PPPPPPPPPPPE", map[int][]int{10: {2, 3, 4, 6}}},
		{"WPE", map[int][]int{1: {3}}},
		{"WWWE", map[int][]int{2: {2, 4}}},
		{"PPP", nil},
	} {
		c := cells(tc.kinds)
		placeInGrid(c)
		got := map[int][]int{}
		for i := range c {
			if c[i].Fills != nil {
				got[i] = c[i].Fills
			}
		}
		if len(tc.want) == 0 && len(got) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: fills %v, want %v", tc.kinds, got, tc.want)
		}
	}
}

// Every row but the last is full in every layout of the grid, wherever the entry is, as page.css
// sizes the cells: where widget tiles take the row (row-wide), and at each count of fillColumns.
func TestNoRowHasAHoleWhereverTheEntryIs(t *testing.T) {
	for _, kinds := range groupsWithAnEntry(12) {
		c := cells(kinds)
		placeInGrid(c)
		wideRows := make([]int, len(c))
		for i := range c {
			wideRows[i] = 1
			if strings.Contains(c[i].CellClass(), "row-wide") || c[i].OtherApps != nil {
				wideRows[i] = 2
			}
		}
		if rows := gridRows(wideRows, 2); !allFull(rows, 2) {
			t.Errorf("%s where widget tiles take the row: rows %v", kinds, rows)
		}
		for _, columns := range fillColumns {
			widths := make([]int, len(c))
			for i := range c {
				widths[i] = 1
				if c[i].OtherApps != nil || strings.Contains(c[i].CellClass(), fmt.Sprintf("fill-%d", columns)) {
					widths[i] = 2
				}
			}
			if rows := gridRows(widths, columns); !allFull(rows[:len(rows)-1], columns) {
				t.Errorf("%s at %d columns: rows %v", kinds, columns, rows)
			}
		}
	}
}

// groupsWithAnEntry lists every grid of up to n cells, plain and widget tiles, with one entry.
func groupsWithAnEntry(n int) []string {
	tiles := []string{""}
	var out []string
	for range n {
		var longer []string
		for _, s := range tiles {
			for i := 0; i <= len(s); i++ {
				out = append(out, s[:i]+"E"+s[i:])
			}
			longer = append(longer, s+"P", s+"W")
		}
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
