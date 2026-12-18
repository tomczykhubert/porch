package server

import (
	"hash/fnv"
	"strings"

	"github.com/tomczykhubert/porch/internal/config"
)

// tilePalette is Porch's set of tile colours (docs/development/decisions/ui.md), used for a tile without its
// own `color`. Each keeps white text readable (contrast at least 4.5:1, checked by a test).
var tilePalette = []string{
	"#1d4ed8", // blue
	"#4f46e5", // indigo
	"#7c3aed", // violet
	"#a21caf", // fuchsia
	"#be185d", // pink
	"#b91c1c", // red
	"#c2410c", // orange
	"#b45309", // amber
	"#15803d", // green
	"#0f766e", // teal
	"#0e7490", // cyan
	"#0369a1", // sky
}

// groupColors gives each tile of a group its colour: its own from the config, else a palette
// colour picked by its name, skipping colours already used in the group while any are left, so
// neighbours differ (docs/development/decisions/ui.md).
func groupColors(tiles []config.Tile) []string {
	colors := make([]string, len(tiles))
	used := map[string]bool{}
	for i, t := range tiles {
		if t.Color != "" {
			colors[i] = t.Color
			used[strings.ToLower(t.Color)] = true
		}
	}
	for i, t := range tiles {
		if colors[i] == "" {
			colors[i] = paletteColor(t.Name, used)
			used[colors[i]] = true
		}
	}
	return colors
}

// paletteColor starts at the palette colour the name hashes to and takes the first one not in
// used; if all are used, the hashed one.
func paletteColor(name string, used map[string]bool) string {
	h := fnv.New32a()
	h.Write([]byte(strings.ToLower(strings.TrimSpace(name))))
	start := int(h.Sum32() % uint32(len(tilePalette)))
	for i := range tilePalette {
		if c := tilePalette[(start+i)%len(tilePalette)]; !used[c] {
			return c
		}
	}
	return tilePalette[start]
}
