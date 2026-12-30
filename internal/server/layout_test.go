package server

import (
	"math"
	"regexp"
	"strconv"
	"testing"
)

// CSS cannot compute a media query, so page.css writes the breakpoint out. This test does the sum
// from --figure-min, so a change of the figure width that leaves a breakpoint or the columns'
// width behind fails here. Only --figure-min is read from the CSS: the gaps, paddings, border and
// scrollbar allowance are written below as page.css has them, and a change to one of those is left
// to the e2e tests.
func TestGridFollowsTheFigureWidth(t *testing.T) {
	css := pageCSS(t)
	figure := cssNumber(t, css, `\.widget-figures \{\s*--figure-min: ([\d.]+)rem;`)
	content := 3*figure + 2*0.75      // rem: three figures, two gaps of 0.75rem
	column := content*16 + 2*24 + 2*1 // px: the tile's padding (1.5rem each side) and border
	// A window of W holds the columns, the gaps of 1rem between them, the side padding
	// (clamp(16px, 4vw, 56px) each side) and a classic scrollbar of 17 px; up to the next 0.125em.
	em := func(px float64) float64 { return math.Ceil(px/16*8) / 8 }
	three := em((3*column + 2*16 + 17) / 0.92)
	// The side padding is at its 56 px there.
	four := em(4*column + 3*16 + 17 + 2*56)
	two := em((2*column + 16 + 17) / 0.92)
	for _, tc := range []struct {
		what    string
		pattern string
		want    float64
	}{
		{"as many columns as fit from", `@media \(min-width: ([\d.]+)em\) \{\s*\.bento \{\s*grid-template-columns: repeat\(\s*auto-fill,`, three},
		{"the notifications beside the clock from", `@media \(min-width: ([\d.]+)em\) \{\s*\.notifications \{`, three},
		{"no column narrower than, in rem,", `\.bento \{\s*grid-template-columns: repeat\(\s*auto-fill,\s*minmax\(max\(([\d.]+)rem,`, column / 16},
		{"a widget tile across two columns up to", `@media \(max-width: ([\d.]+)em\) \{\s*\.bento > \.row-wide \{`, two},
		// One column holds a widget tile from there, and the preview pane is that tile's width.
		{"the preview pane from", `@media \(min-width: ([\d.]+)em\) and \(min-height: [\d.]+em\) \{\s*\.palette \{`, two},
		{"the preview pane as wide as a tile, in rem,", `\.palette-preview \{[^}]*\swidth: ([\d.]+)rem;`, column / 16},
		{"the newest notification large from", `@media \(min-width: ([\d.]+)em\) \{\s*\.notifications-list \{`, four},
	} {
		if got := cssNumber(t, css, tc.pattern); got != tc.want {
			t.Errorf("%s %v, want %v (from --figure-min %vrem)", tc.what, got, tc.want, figure)
		}
	}
	// At the breakpoint, in the narrowest case (a scrollbar of 17 px), the page holds three columns.
	window := three * 16
	side := math.Min(math.Max(16, 0.04*window), 56)
	if room := window - 2*side - 17; room < 3*column+2*16 {
		t.Errorf("at %vem the page is %vpx wide, less than three columns of %vpx and two gaps", three, room, column)
	}
}

// Each step of the figures' size starts where three figures of the one above, with their gaps, stop
// fitting. The smallest still fits three in the narrowest window the page is drawn for, in a tile
// across the row.
func TestFigureStepsFollowEachOther(t *testing.T) {
	css := pageCSS(t)
	above := cssNumber(t, css, `\.widget-figures \{\s*--figure-min: ([\d.]+)rem;`)
	steps := regexp.MustCompile(`@container \(width < ([\d.]+)rem\) \{\s*\.widget-figures \{\s*--figure-min: ([\d.]+)rem;`).
		FindAllStringSubmatch(css, -1)
	if len(steps) == 0 {
		t.Fatal("page.css has no smaller figure step")
	}
	for _, step := range steps {
		below, _ := strconv.ParseFloat(step[1], 64)
		if want := 3*above + 2*0.75; below != want {
			t.Errorf("a step for tiles below %vrem, want below %vrem (three of %vrem and two gaps)", below, want, above)
		}
		above, _ = strconv.ParseFloat(step[2], 64)
	}
	if narrowest := (320.0 - 2*16 - 2*18 - 2) / 16; 3*above+2*0.75 > narrowest {
		t.Errorf("three of the smallest figures (%vrem) and two gaps need %vrem, more than a tile at 320 px (%vrem)",
			above, 3*above+2*0.75, narrowest)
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
