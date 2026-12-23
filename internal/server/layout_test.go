package server

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"testing"
)

// CSS cannot compute a media query, so page.css writes each breakpoint out. This test does the sums
// from --figure-min, so a change of the figure width that leaves a breakpoint behind fails here.
// Only --figure-min is read from the CSS: the gaps, paddings, border and scrollbar allowance are
// written below as page.css has them, and a change to one of those is left to the e2e tests.
func TestGridFollowsTheFigureWidth(t *testing.T) {
	css := pageCSS(t)
	figure := cssNumber(t, css, `\.widget-figures \{\s*--figure-min: ([\d.]+)rem;`)
	content := 3*figure + 2*0.75      // rem: three figures, two gaps of 0.75rem
	column := content*16 + 2*24 + 2*1 // px: the tile's padding (1.5rem each side) and border
	// A window of W holds the columns, the gaps of 1rem between them, the side padding
	// (clamp(16px, 4vw, 56px) each side) and a classic scrollbar of 17 px; up to the next 0.125em.
	em := func(px float64) float64 { return math.Ceil(px/16*8) / 8 }
	four := em(4*column + 3*16 + 2*56 + 17)
	five := em(5*column + 4*16 + 2*56 + 17)
	six := em(6*column + 5*16 + 2*56 + 17)
	capWidth := math.Floor((7*column+6*16)/16*8) / 8 // rem, down to 0.125rem: where a seventh column would fit
	three := em((3*column + 2*16 + 17) / 0.92)
	two := em((2*column + 16 + 17) / 0.92)
	for _, tc := range []struct {
		what    string
		pattern string
		want    float64
	}{
		{"three columns from", `@media \(min-width: ([\d.]+)em\) \{\s*\.bento \{\s*grid-template-columns: repeat\(3,`, three},
		{"four columns from", `@media \(min-width: ([\d.]+)em\) \{\s*\.bento \{\s*grid-template-columns: repeat\(4,`, four},
		{"five columns from", `@media \(min-width: ([\d.]+)em\) \{\s*\.bento \{\s*grid-template-columns: repeat\(5,`, five},
		{"six columns from", `@media \(min-width: ([\d.]+)em\) \{\s*\.bento \{\s*grid-template-columns: repeat\(6,`, six},
		{"the page's width, in rem, at most", `--page-max: ([\d.]+)rem;`, capWidth},
		{"a widget tile across two columns up to", `@media \(max-width: ([\d.]+)em\) \{\s*\.bento > \.row-wide \{`, two},
		// One column holds a widget tile from there, and the preview pane is that tile's width.
		{"the preview pane from", `@media \(min-width: ([\d.]+)em\) and \(min-height: [\d.]+em\) \{\s*\.palette \{`, two},
		{"the preview pane as wide as a tile, in rem,", `\.palette-preview \{[^}]*\swidth: ([\d.]+)rem;`, column / 16},
	} {
		if got := cssNumber(t, css, tc.pattern); got != tc.want {
			t.Errorf("%s %v, want %v (from --figure-min %vrem)", tc.what, got, tc.want, figure)
		}
	}
	// The tile before the Other apps entry widens at a column count (placeInGrid) only while the
	// grid has that many columns and a widget tile takes one.
	columns := map[int][]string{ // the media queries around the rule, outermost first
		2: {fmt.Sprintf("not all and (max-width: %vem)", two), fmt.Sprintf("not all and (min-width: %vem)", three)},
		3: {fmt.Sprintf("(min-width: %vem)", three), fmt.Sprintf("not all and (min-width: %vem)", four)},
		4: {fmt.Sprintf("(min-width: %vem)", four), fmt.Sprintf("not all and (min-width: %vem)", five)},
		5: {fmt.Sprintf("(min-width: %vem)", five), fmt.Sprintf("not all and (min-width: %vem)", six)},
		6: {fmt.Sprintf("(min-width: %vem)", six)},
	}
	for _, n := range fillColumns {
		rule := ""
		for _, q := range columns[n] {
			rule += `@media ` + regexp.QuoteMeta(q) + ` \{\s*`
		}
		rule += fmt.Sprintf(`\.bento > \.fill-%d \{`, n)
		if !regexp.MustCompile(rule).MatchString(css) {
			t.Errorf("page.css has no fill-%d rule within %q (from --figure-min %vrem)", n, columns[n], figure)
		}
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
