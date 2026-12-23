package server

// fillColumns are the grid's column counts where a widget tile takes one column. page.css applies
// fill-N at N columns only (TestGridFollowsTheFigureWidth).
var fillColumns = []int{2, 3, 4, 5, 6}

// placeInGrid marks the cells that widen so that no row of a group's grid has a hole. Where widget
// tiles and the Other apps entry take the row, that is Lone; at each column count of fillColumns,
// Fills. The grid places cells in their order, without dense packing, so the visual order stays the
// order of the keyboard.
func placeInGrid(cells []tileView) {
	wide := make([]bool, len(cells))
	widths := make([]int, len(cells))
	for i, c := range cells {
		wide[i] = c.Widget != nil || c.OtherApps != nil
		widths[i] = cellWidth(c)
	}
	for i, lone := range loneTiles(wide) {
		cells[i].Lone = lone
	}
	for _, columns := range fillColumns {
		for i, extra := range holeFills(widths, columns) {
			if extra > 0 {
				cells[i].Fills = append(cells[i].Fills, columns)
			}
		}
	}
}

// cellWidth is how many columns a cell spans where widget tiles take one: two for the Other apps
// entry, one for a tile.
func cellWidth(c tileView) int {
	if c.OtherApps != nil {
		return 2
	}
	return 1
}

// loneTiles marks the last plain tile of an odd run between wide cells. Where those take the whole
// row, that tile has no partner: it spans the row instead of leaving a hole.
func loneTiles(wide []bool) []bool {
	lone := make([]bool, len(wide))
	run := 0
	for i, w := range wide {
		if w {
			run = 0
			continue
		}
		run++
		last := i == len(wide)-1 || wide[i+1]
		lone[i] = last && run%2 == 1
	}
	return lone
}

// holeFills gives, for cells of these widths, the columns each spans beyond its own width so that
// the row it ends is full: a cell that does not fit in what is left of a row starts the next one,
// and the cell before it takes the rest. A row the last cell leaves short is not a hole. With
// one-column tiles and a two-column entry, a fill is one column on a one-column tile, which
// page.css's fill-N makes two.
func holeFills(widths []int, columns int) []int {
	extra := make([]int, len(widths))
	used := 0 // columns taken in the current row; above 0, some cell came before
	for i, w := range widths {
		w = min(w, columns)
		if used+w > columns {
			extra[i-1] = columns - used
			used = 0
		}
		used = (used + w) % columns
	}
	return extra
}
