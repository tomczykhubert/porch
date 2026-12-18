package server

import (
	"fmt"
	"math"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/tomczykhubert/porch/internal/config"
)

// rgba is a colour with channels 0–255 and alpha 0–1.
type rgba struct{ r, g, b, a float64 }

var white = rgba{255, 255, 255, 1}

// parseColor reads the two notations page.css and the palette use: #rrggbb and rgb(r g b / a).
func parseColor(t *testing.T, s string) rgba {
	t.Helper()
	var r, g, b uint8
	if _, err := fmt.Sscanf(s, "#%02x%02x%02x", &r, &g, &b); err == nil {
		return rgba{float64(r), float64(g), float64(b), 1}
	}
	var alpha float64
	if _, err := fmt.Sscanf(s, "rgb(%d %d %d / %g)", &r, &g, &b, &alpha); err == nil {
		return rgba{float64(r), float64(g), float64(b), alpha}
	}
	t.Fatalf("cannot parse colour %q", s)
	return rgba{}
}

// over paints c (with its alpha) over an opaque base.
func over(c, base rgba) rgba {
	mix := func(x, y float64) float64 { return x*c.a + y*(1-c.a) }
	return rgba{mix(c.r, base.r), mix(c.g, base.g), mix(c.b, base.b), 1}
}

// luminance is the WCAG relative luminance of an opaque colour.
func luminance(c rgba) float64 {
	channel := func(v float64) float64 {
		s := v / 255
		if s <= 0.03928 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(c.r) + 0.7152*channel(c.g) + 0.0722*channel(c.b)
}

// contrast is the WCAG contrast ratio of two opaque colours.
func contrast(a, b rgba) float64 {
	la, lb := luminance(a), luminance(b)
	return (math.Max(la, lb) + 0.05) / (math.Min(la, lb) + 0.05)
}

func TestPaletteKeepsWhiteTextReadable(t *testing.T) {
	for _, c := range tilePalette {
		if r := contrast(white, parseColor(t, c)); r < 4.5 {
			t.Errorf("%s: white text contrast %.2f:1, want at least 4.5:1", c, r)
		}
	}
}

func tiles(names ...string) []config.Tile {
	var out []config.Tile
	for _, n := range names {
		out = append(out, config.Tile{Name: n})
	}
	return out
}

func TestGroupColors(t *testing.T) {
	nine := tiles("Photos", "Films", "Music", "Papers", "Recipes", "Bookmarks", "Hypervisor", "Backups", "DNS")
	colors := groupColors(nine)

	t.Run("tiles in a group get different colours", func(t *testing.T) {
		seen := map[string]bool{}
		for _, c := range colors {
			seen[c] = true
		}
		if len(seen) != len(nine) {
			t.Errorf("nine tiles got %d different colours: %v", len(seen), colors)
		}
	})
	t.Run("the same group gets the same colours", func(t *testing.T) {
		if again := groupColors(nine); !reflect.DeepEqual(again, colors) {
			t.Errorf("got %v, then %v", colors, again)
		}
	})
	t.Run("removing later tiles keeps earlier colours", func(t *testing.T) {
		if got := groupColors(nine[:3]); !reflect.DeepEqual(got, colors[:3]) {
			t.Errorf("got %v, want %v", got, colors[:3])
		}
	})
	t.Run("case and spaces in the name do not matter", func(t *testing.T) {
		if groupColors(tiles("  photos "))[0] != groupColors(tiles("Photos"))[0] {
			t.Error("different colours")
		}
	})
	t.Run("an explicit colour is kept and not reused", func(t *testing.T) {
		own := tiles("Photos", "Films")
		own[0].Color = groupColors(tiles("Films"))[0]
		if got := groupColors(own); got[0] != own[0].Color || got[1] == got[0] {
			t.Errorf("got %v", got)
		}
	})
	t.Run("more tiles than colours still all get one", func(t *testing.T) {
		for i, c := range groupColors(tiles("a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l", "m", "n")) {
			if c == "" {
				t.Errorf("tile %d got no colour", i)
			}
		}
	})
}

// themeTokens reads the custom properties of the first CSS block opened by selector.
func themeTokens(t *testing.T, css, selector string) map[string]string {
	t.Helper()
	i := strings.Index(css, selector+" {")
	if i < 0 {
		t.Fatalf("no %q block in page.css", selector)
	}
	block := css[i : i+strings.Index(css[i:], "}")]
	tokens := map[string]string{}
	for _, m := range regexp.MustCompile(`--([a-z0-9-]+):\s*([^;]+);`).FindAllStringSubmatch(block, -1) {
		tokens[m[1]] = m[2]
	}
	return tokens
}

// pageCSS is the page's style sheet, as written (web/src/page.css).
func pageCSS(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("../../web/src/page.css")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The page's colour tokens live in web/src/page.css; their contrast is checked here, next to the
// palette, in both themes and on cards tinted by every palette colour.
func TestThemeContrast(t *testing.T) {
	css := pageCSS(t)
	// The dark tokens are written twice (system dark mode, and data-theme="dark"); they must agree.
	if a, b := themeTokens(t, css, `:root:not([data-theme="light"])`), themeTokens(t, css, `:root[data-theme="dark"]`); !reflect.DeepEqual(a, b) {
		t.Errorf("the two dark theme blocks differ:\n%v\n%v", a, b)
	}
	for theme, selector := range map[string]string{"light": ":root", "dark": `:root[data-theme="dark"]`} {
		tk := themeTokens(t, css, selector)
		color := func(name string) rgba { return parseColor(t, tk[name]) }
		check := func(what string, fg, back rgba, want float64) {
			if r := contrast(fg, back); r < want {
				t.Errorf("%s theme: %s contrast %.2f:1, want at least %.1f:1", theme, what, r, want)
			}
		}
		bg := color("bg")
		card := over(color("card"), bg)
		check("text on a card", color("text"), card, 4.5)
		check("muted text on a card", color("text-muted"), card, 4.5)
		check("muted text on the page", color("text-muted"), bg, 4.5)
		check("muted text on a pill", color("text-muted"), over(color("pill"), bg), 4.5)
		check("active tab", color("pill-active-text"), color("pill-active"), 4.5)
		check("focus ring (accent) on the page", color("accent"), bg, 3)
		for _, label := range []string{"status-up", "status-unknown", "status-down"} {
			check(label+" label on a card", color(label), card, 4.5)
		}
		// Worst case: the card fully tinted (the gradient's start) by each palette colour, with the
		// stronger tint a tile gets on hover.
		for _, back := range tintedCards(t, tk, card, "tint-hover") {
			check("text on "+back.name, color("text"), back.color, 4.5)
			check("muted text on "+back.name, color("text-muted"), back.color, 4.5)
		}
		checkWidgetWarning(t, theme, tk, append([]ground{{"the page", bg}, {"a card", card}},
			append(tintedCards(t, tk, card, "tint"), tintedCards(t, tk, card, "tint-hover")...)...))
	}
}

// ground is a colour a widget's figures may be drawn on, named for the error message.
type ground struct {
	name  string
	color rgba
}

// tintedCards is the card tinted, at the gradient's start, by each palette colour at the tint the
// token names (tint at rest, tint-hover on hover).
func tintedCards(t *testing.T, tk map[string]string, card rgba, token string) []ground {
	t.Helper()
	tint, err := strconv.ParseFloat(strings.TrimSuffix(tk[token], "%"), 64)
	if err != nil {
		t.Fatalf("--%s: %v", token, err)
	}
	var out []ground
	for _, c := range tilePalette {
		tinted := parseColor(t, c)
		tinted.a = tint / 100
		out = append(out, ground{fmt.Sprintf("a card tinted %s (%s)", c, tk[token]), over(tinted, card)})
	}
	return out
}

// checkWidgetWarning checks the widget colours (docs/development/decisions/ui.md): a figure past its
// threshold, its bar and the tile's warning glyph share one colour, which needs 3:1 (big bold
// figures, bars and glyphs) from every ground, from the bars' track and from its glyph's circle;
// and 3:1 from the other figures and bars, so that which figure it is shows in its lightness too,
// not in hue alone (WCAG 1.4.1). A normal bar needs 3:1 from the track.
func checkWidgetWarning(t *testing.T, theme string, tk map[string]string, grounds []ground) {
	t.Helper()
	const circleAlpha = 0.14 // the status circle: color-mix(in srgb, var(--status-color) 14%, transparent)
	warn, figure, track := parseColor(t, tk["warn"]), parseColor(t, tk["figure"]), parseColor(t, tk["bar-track"])
	check := func(what string, fg, back rgba) {
		if r := contrast(fg, back); r < 3 {
			t.Errorf("%s theme: %s contrast %.2f:1, want at least 3:1", theme, what, r)
		}
	}
	check("warning against a normal figure and bar", warn, figure)
	for _, g := range grounds {
		check("warning figure on "+g.name, warn, g.color)
		circle := warn
		circle.a = circleAlpha
		check("warning glyph in its circle on "+g.name, warn, over(circle, g.color))
		check("warning bar against its track on "+g.name, warn, over(track, g.color))
		check("normal bar against its track on "+g.name, figure, over(track, g.color))
	}
}

// Text sizes are in rem, never px; and every rem value (sizes, spacing) is a step of 0.125rem,
// so it is a whole number of pixels at the default 16 px.
func TestRemSteps(t *testing.T) {
	css := pageCSS(t)
	for _, m := range regexp.MustCompile(`font-size:\s*([^;]+);`).FindAllStringSubmatch(css, -1) {
		if !strings.HasSuffix(m[1], "rem") {
			t.Errorf("font-size: %s; want rem", m[1])
		}
	}
	values := regexp.MustCompile(`(\d*\.?\d+)rem\b`).FindAllStringSubmatch(css, -1)
	if len(values) < 10 {
		t.Fatalf("only %d rem values found in page.css", len(values))
	}
	for _, m := range values {
		n, _ := strconv.ParseFloat(m[1], 64)
		if math.Mod(n, 0.125) != 0 {
			t.Errorf("%srem is not a step of 0.125rem (a whole pixel at 16 px)", m[1])
		}
	}
}
