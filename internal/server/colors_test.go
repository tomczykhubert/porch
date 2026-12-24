package server

import (
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"maps"
	"math"
	"os"
	"path/filepath"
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

// scaleTokens are the tokens of the block after the themes' (the last :root block), the same in
// every theme: the radii, shadows and the hover's wash.
func scaleTokens(t *testing.T, css string) map[string]string {
	t.Helper()
	i := strings.LastIndex(css, ":root {")
	if i < 0 || i == strings.Index(css, ":root {") {
		t.Fatal("page.css has no :root block of scales after the light theme's")
	}
	return themeTokens(t, css[i:], ":root")
}

// pageCSS is the page's style sheet, as written: the files web/src/page.css imports, joined in the
// order it imports them, which is the order of the built page.css.
func pageCSS(t *testing.T) string {
	t.Helper()
	entry, err := os.ReadFile("../../web/src/page.css")
	if err != nil {
		t.Fatal(err)
	}
	var css strings.Builder
	for _, m := range regexp.MustCompile(`@import "([^"]+)";`).FindAllStringSubmatch(string(entry), -1) {
		part, err := os.ReadFile(filepath.Join("../../web/src", m[1]))
		if err != nil {
			t.Fatal(err)
		}
		css.Write(part)
		css.WriteString("\n")
	}
	if css.Len() == 0 {
		t.Fatal("web/src/page.css imports no file")
	}
	return css.String()
}

// The colour tokens of web/src/styles are checked here, next to the palette, on cards tinted by
// every palette colour.
func TestThemeContrast(t *testing.T) {
	css := pageCSS(t)
	// The dark tokens are written twice (system dark mode, and data-theme="dark"); they must agree.
	checkBlocksAgree(t, css, `:root:not([data-theme="light"])`, `:root[data-theme="dark"]`)
	for theme, selector := range map[string]string{"light": ":root", "dark": `:root[data-theme="dark"]`} {
		tk := themeTokens(t, css, selector)
		maps.Copy(tk, scaleTokens(t, css))
		page := solid("the page", parseColor(t, tk["bg"]))
		card := checkText(t, theme+" theme", tk, page)
		grounds := append([]ground{page, card}, append(tintedCards(t, tk, card, "tint"), tintedCards(t, tk, card, "tint-hover")...)...)
		checkWidgetWarning(t, theme+" theme", tk, grounds)
		palette := paletteGrounds(t, tk, append([]ground{page, card}, tintedCards(t, tk, card, "tint")...))
		checkPreviewPane(t, theme+" theme", tk, palette)
		checkOtherAppsButton(t, theme+" theme", tk)
	}
}

// Porch guarantees contrast on its own wallpaper (docs/development/decisions/ui.md#the-page): every
// check of TestThemeContrast holds over each file, under the theme's scrim, and in the fades at the
// top and bottom, where the page's colour shows through. Two checks are left out over an image:
// nothing warning-coloured sits on the page itself, and a warning is checked on a tile at rest. Under
// the pointer, the stronger tint puts its glyph (and, in the light theme, its bar) below 3:1 against
// its circle and track on any ground darker than the page's colour; text there still passes.
func TestWallpaperContrast(t *testing.T) {
	css := pageCSS(t)
	checkBlocksAgree(t, css, `:root[data-background="image"]:not([data-theme="light"])`, `:root[data-background="image"][data-theme="dark"]`)
	for theme, file := range map[string]string{"light": "wallpaper-light.jpg", "dark": "wallpaper-dark.jpg"} {
		tk := imageTokens(t, css, theme)
		bg := parseColor(t, tk["bg"])
		dim, err := strconv.ParseFloat(strings.TrimSuffix(tk["dim"], "%"), 64)
		if err != nil {
			t.Fatalf("--dim: %v", err)
		}
		scrim := bg
		scrim.a = dim / 100
		pixels := imageColors(t, "../../web/wallpaper/"+file)
		page := ground{"the page over " + file, over(scrim, pixels.dark), over(scrim, pixels.light)}
		card := checkText(t, theme+" theme", tk, page.widenedTo(bg))
		checkWidgetWarning(t, theme+" theme", tk, append([]ground{card}, tintedCards(t, tk, card, "tint")...))
		palette := paletteGrounds(t, tk, append([]ground{page.widenedTo(bg), card}, tintedCards(t, tk, card, "tint")...))
		checkPreviewPane(t, theme+" theme", tk, palette)
	}
}

// checkBlocksAgree: a theme's tokens written twice (for the system's mode and for data-theme) must be
// the same.
func checkBlocksAgree(t *testing.T, css, a, b string) {
	t.Helper()
	if ta, tb := themeTokens(t, css, a), themeTokens(t, css, b); !reflect.DeepEqual(ta, tb) {
		t.Errorf("the blocks %s and %s differ:\n%v\n%v", a, b, ta, tb)
	}
}

// imageTokens are the theme's tokens over an image: the theme's own, then those an image changes.
// The light block over an image comes before the dark blocks, which must set its tokens again (but
// --dim, which the dark block over an image sets), so in the dark theme they win.
func imageTokens(t *testing.T, css, theme string) map[string]string {
	t.Helper()
	light := themeTokens(t, css, `:root[data-background="image"]`)
	if theme == "light" {
		tk := themeTokens(t, css, ":root")
		maps.Copy(tk, light)
		maps.Copy(tk, scaleTokens(t, css))
		return tk
	}
	tk := themeTokens(t, css, `:root[data-theme="dark"]`)
	maps.Copy(tk, themeTokens(t, css, `:root[data-background="image"][data-theme="dark"]`))
	for name := range light {
		if _, set := tk[name]; !set {
			t.Errorf("--%s over an image is not set again in the dark theme, so its light value applies there", name)
		}
	}
	maps.Copy(tk, scaleTokens(t, css))
	return tk
}

// region is the side, in the wallpaper's pixels, of the smallest area an element over it covers: a
// widget's bar is 5 px tall, which holds 4 of the image's pixels while the image is drawn at most
// 1.25 times its size, max(width / 2560, height / 1600). Larger (windows wider than about 3200 px at
// 16:10, or very tall), the bound is lenient. A text glyph covers more. A single pixel would be
// stricter than any reader: a star smaller than a letter's stroke is not its background.
const region = 4

// imageColors is the darkest and the lightest colour, channel by channel, of the image's areas of
// region × region pixels, at every pixel offset: every such area lies between them.
func imageColors(t *testing.T, path string) ground {
	t.Helper()
	img := decodeRGBA(t, path)
	w, h := img.Rect.Dx(), img.Rect.Dy()
	g := ground{path, rgba{255, 255, 255, 1}, rgba{0, 0, 0, 1}}
	for y := range h - region + 1 {
		for x := range w - region + 1 {
			var sum [3]int
			for dy := range region {
				row := img.Pix[(y+dy)*img.Stride+x*4:]
				for dx := range region {
					for c := range 3 {
						sum[c] += int(row[dx*4+c])
					}
				}
			}
			const n = region * region
			mean := rgba{float64(sum[0]) / n, float64(sum[1]) / n, float64(sum[2]) / n, 1}
			g = g.widenedTo(mean)
		}
	}
	return g
}

// decodeRGBA reads a JPEG into plain RGBA pixels, once, rather than a conversion per pixel read.
func decodeRGBA(t *testing.T, path string) *image.RGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	src, err := jpeg.Decode(f)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	img := image.NewRGBA(image.Rect(0, 0, src.Bounds().Dx(), src.Bounds().Dy()))
	draw.Draw(img, img.Rect, src, src.Bounds().Min, draw.Src)
	return img
}

// checkText checks the text, the pills at rest and under the pointer (a wash of the text colour
// over the pill), the focus ring and the status labels on the page's ground, and returns a card's
// ground on it.
func checkText(t *testing.T, theme string, tk map[string]string, page ground) ground {
	t.Helper()
	color := func(name string) rgba { return parseColor(t, tk[name]) }
	check := func(what string, fg rgba, back ground, want float64) {
		if r := worstContrast(fg, back); r < want {
			t.Errorf("%s: %s on %s contrast %.2f:1, want at least %.1f:1", theme, what, back.name, r, want)
		}
	}
	card := page.under("a card", color("card"))
	check("text", color("text"), card, 4.5)
	check("muted text", color("text-muted"), card, 4.5)
	check("muted text", color("text-muted"), page, 4.5)
	pill := page.under("a pill", color("pill"))
	check("muted text", color("text-muted"), pill, 4.5)
	check("text", color("text"), pill.under("a hovered pill", washed(t, tk, color("text"))), 4.5)
	check("the active tab's text", color("pill-active-text"), solid("its pill", color("pill-active")), 4.5)
	check("focus ring (accent)", color("accent"), page, 3)
	hovered := card.under("a hovered card", washed(t, tk, color("text"))) // the notifications'
	check("text", color("text"), hovered, 4.5)
	check("muted text", color("text-muted"), hovered, 4.5)
	for _, label := range []string{"status-up", "status-unknown", "status-down"} {
		check(label+" label", color(label), card, 4.5)
	}
	// Worst case: the card fully tinted (the gradient's start) by each palette colour, with the
	// stronger tint a tile gets on hover.
	for _, back := range tintedCards(t, tk, card, "tint-hover") {
		check("text", color("text"), back, 4.5)
		check("muted text", color("text-muted"), back, 4.5)
	}
	return card
}

// checkOtherAppsButton checks the text of the Other apps button on its translucent ground (the page's
// colour at 85%, the rest showing what is behind it), at rest and under the pointer (a wash of the
// text colour). What is behind it is anything from black to white, so the worst case is taken.
func checkOtherAppsButton(t *testing.T, theme string, tk map[string]string) {
	t.Helper()
	color := func(name string) rgba { return parseColor(t, tk[name]) }
	behind := ground{"anything behind it", rgba{0, 0, 0, 1}, white}
	bg := color("bg")
	rest := behind.under("the button", rgba{bg.r, bg.g, bg.b, 0.85})
	hover := rest.under("the button hovered", washed(t, tk, color("text")))
	for _, back := range []ground{rest, hover} {
		for _, name := range []string{"text", "text-muted"} {
			if r := worstContrast(color(name), back); r < 4.5 {
				t.Errorf("%s: %s on %s contrast %.2f:1, want at least 4.5:1", theme, name, back.name, r)
			}
		}
	}
}

// washed is c at the strength of the hover's wash (--hover-wash), to paint over a ground.
func washed(t *testing.T, tk map[string]string, c rgba) rgba {
	t.Helper()
	wash, err := strconv.ParseFloat(strings.TrimSuffix(tk["hover-wash"], "%"), 64)
	if err != nil {
		t.Fatalf("--hover-wash: %v", err)
	}
	c.a = wash / 100
	return c
}

// paletteGrounds are the palette's: a card over the dimmed backdrop over each ground it can cover
// (the page, a card, a tinted tile). The palette's saturate() is left out.
func paletteGrounds(t *testing.T, tk map[string]string, grounds []ground) []ground {
	t.Helper()
	color := func(name string) rgba { return parseColor(t, tk[name]) }
	var out []ground
	for _, g := range grounds {
		out = append(out, g.under("the backdrop", color("backdrop")).under("the palette over "+g.name, color("card")))
	}
	return out
}

// checkPreviewPane checks the preview pane on the palette's grounds: the copy of a tile's figures,
// bars and warning (checkWidgetWarning), and the rest of a widget's menu, whose labels are muted
// text and whose values are figures, past a threshold in the warning colour, and the text of its
// buttons at rest and under the pointer.
func checkPreviewPane(t *testing.T, theme string, tk map[string]string, grounds []ground) {
	t.Helper()
	checkWidgetWarning(t, theme+", the preview pane", tk, grounds)
	button := tk["pill-modal"]
	if button == "var(--pill)" {
		button = tk["pill"]
	}
	text := parseColor(t, tk["text"])
	for _, palette := range grounds {
		rest := palette.under("a button on "+palette.name, parseColor(t, button))
		for _, back := range []ground{rest, rest.under(rest.name+", hovered", washed(t, tk, text))} {
			if r := worstContrast(text, back); r < 4.5 {
				t.Errorf("%s: text on %s contrast %.2f:1, want at least 4.5:1", theme, back.name, r)
			}
			// The key's name beside the label is the text at 75%.
			key := rgba{text.r, text.g, text.b, 0.75}
			if r := min(contrast(over(key, back.dark), back.dark), contrast(over(key, back.light), back.light)); r < 4.5 {
				t.Errorf("%s: a key's name on %s contrast %.2f:1, want at least 4.5:1", theme, back.name, r)
			}
		}
		for _, fg := range []struct{ what, token string }{
			{"a menu's label", "text-muted"}, {"a menu's figure", "figure"}, {"a menu's warning figure", "warn"},
		} {
			if r := worstContrast(parseColor(t, tk[fg.token]), palette); r < 4.5 {
				t.Errorf("%s: %s on %s contrast %.2f:1, want at least 4.5:1", theme, fg.what, palette.name, r)
			}
		}
	}
}

// ground is what an element may be drawn on: every colour from dark to light, channel by channel.
type ground struct {
	name        string
	dark, light rgba
}

// solid is a ground of one colour.
func solid(name string, c rgba) ground { return ground{name, c, c} }

// under is the ground under c, painted over this one. Painting keeps each channel's order, so the
// ground's ends stay its ends.
func (g ground) under(name string, c rgba) ground {
	return ground{name, over(c, g.dark), over(c, g.light)}
}

// widenedTo also holds c. The fades mix the page with the page's colour, which keeps each channel
// between the two, so widening the page to that colour covers them.
func (g ground) widenedTo(c rgba) ground {
	g.dark = rgba{min(g.dark.r, c.r), min(g.dark.g, c.g), min(g.dark.b, c.b), 1}
	g.light = rgba{max(g.light.r, c.r), max(g.light.g, c.g), max(g.light.b, c.b), 1}
	return g
}

// worstContrast is fg's least contrast with any colour of the ground. Luminance grows with each
// channel, so the ground's luminances span those of its ends; a foreground in between can meet its
// own luminance, a contrast of 1.
func worstContrast(fg rgba, g ground) float64 {
	lf, ld, ll := luminance(fg), luminance(g.dark), luminance(g.light)
	if lf > min(ld, ll) && lf < max(ld, ll) {
		return 1
	}
	return min(contrast(fg, g.dark), contrast(fg, g.light))
}

// tintedCards is the card at the gradient's start, tinted by each palette colour at the tint the
// token names.
func tintedCards(t *testing.T, tk map[string]string, card ground, token string) []ground {
	t.Helper()
	tint, err := strconv.ParseFloat(strings.TrimSuffix(tk[token], "%"), 64)
	if err != nil {
		t.Fatalf("--%s: %v", token, err)
	}
	var out []ground
	for _, c := range tilePalette {
		tinted := parseColor(t, c)
		tinted.a = tint / 100
		out = append(out, card.under(fmt.Sprintf("a card tinted %s (%s)", c, tk[token]), tinted))
	}
	return out
}

// checkWidgetWarning: a figure past its threshold, its bar and the tile's warning glyph share one
// colour. It needs 3:1 from every ground, from the bars' track and from its glyph's circle, and 3:1
// from the other figures and bars, so the warning shows in lightness too, not in hue alone (WCAG
// 1.4.1). A normal bar needs 3:1 from the track (docs/development/decisions/ui.md).
func checkWidgetWarning(t *testing.T, theme string, tk map[string]string, grounds []ground) {
	t.Helper()
	const circleAlpha = 0.14 // the status circle: color-mix(in srgb, var(--status-color) 14%, transparent)
	warn, figure, track := parseColor(t, tk["warn"]), parseColor(t, tk["figure"]), parseColor(t, tk["bar-track"])
	check := func(what string, fg rgba, back ground) {
		if r := worstContrast(fg, back); r < 3 {
			t.Errorf("%s: %s contrast %.2f:1, want at least 3:1", theme, what, r)
		}
	}
	check("warning against a normal figure and bar", warn, solid("", figure))
	circle := warn
	circle.a = circleAlpha
	for _, g := range grounds {
		check("warning figure on "+g.name, warn, g)
		check("warning glyph in its circle on "+g.name, warn, g.under("", circle))
		check("warning bar against its track on "+g.name, warn, g.under("", track))
		check("normal bar against its track on "+g.name, figure, g.under("", track))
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
