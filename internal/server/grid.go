package server

// placeInGrid marks the cells that widen so that no row of a group's grid has a hole. Where widget
// tiles take the row, a plain tile with no partner in its row is Lone and spans it. The grid places
// cells in their order, without dense packing, so the visual order stays the order of the keyboard.
func placeInGrid(cells []tileView) {
	wide := make([]bool, len(cells))
	for i, c := range cells {
		wide[i] = c.Widget != nil
	}
	for i, lone := range loneTiles(wide) {
		cells[i].Lone = lone
	}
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
