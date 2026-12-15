package server

import (
	"math"
	"regexp"
	"strconv"
	"testing"
)

// The grid's breakpoints all follow from the width a widget's figure needs (--figure-min), as
// page.css works them out beside the grid: a column above a phone holds a widget tile with three
// figures at the large size. CSS cannot compute a media query, so each breakpoint is written out;
// this test does the sums from --figure-min, so a change of the figure width that leaves a
// breakpoint behind fails here, not only at the band edges the e2e tests measure. Only
// --figure-min is read from the CSS: the gaps, the tile's padding and border, the side padding and
// the scrollbar's allowance are written below as page.css has them, and a change to one of those
// is left to the e2e tests.
func TestGridFollowsTheFigureWidth(t *testing.T) {
	css := pageCSS(t)
	figure := cssNumber(t, css, `\.widget-figures \{\s*--figure-min: ([\d.]+)rem;`)
	content := 3*figure + 2*0.75      // rem: three figures, two gaps of 0.75rem
	column := content*16 + 2*24 + 2*1 // px: the tile's padding (1.5rem each side) and border
	// A window of W holds the columns, the gaps of 1rem between them, the side padding
	// (clamp(16px, 4vw, 56px) each side) and a classic scrollbar of 17 px; up to the next 0.125em.
	em := func(px float64) float64 { return math.Ceil(px/16*8) / 8 }
	four := em(4*column + 3*16 + 2*56 + 17)
	three := em((3*column + 2*16 + 17) / 0.92)
	two := em((2*column + 16 + 17) / 0.92)
	for _, tc := range []struct {
		what    string
		pattern string
		want    float64
	}{
		{"three columns from", `@media \(min-width: ([\d.]+)em\) \{\s*\.bento \{\s*grid-template-columns: repeat\(3,`, three},
		{"four columns from", `@media \(min-width: ([\d.]+)em\) \{\s*\.bento \{\s*grid-template-columns: repeat\(4,`, four},
		{"a widget tile across two columns up to", `@media \(max-width: ([\d.]+)em\) \{\s*\.bento > \.row-wide \{`, two},
		{"the figures smaller in a tile below", `@container \(width < ([\d.]+)rem\)`, content},
	} {
		if got := cssNumber(t, css, tc.pattern); got != tc.want {
			t.Errorf("%s %v, want %v (from --figure-min %vrem)", tc.what, got, tc.want, figure)
		}
	}
}

// cssNumber reads the number the pattern's one group matches in css.
func cssNumber(t *testing.T, css, pattern string) float64 {
	t.Helper()
	m := regexp.MustCompile(pattern).FindStringSubmatch(css)
	if m == nil {
		t.Fatalf("page.css has nothing matching %s", pattern)
	}
	n, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		t.Fatal(err)
	}
	return n
}
