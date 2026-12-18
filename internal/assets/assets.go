// Package assets embeds the client build output (web/ is built into dist/ by `make client`).
// dist/.gitkeep is committed, so Go builds and tests work without a client build; the page then
// has no script.
package assets

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// FS returns the client assets, rooted at the build output directory.
func FS() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // dist is embedded at compile time; this cannot fail
	}
	return sub
}
