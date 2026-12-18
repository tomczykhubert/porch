package server

import (
	"fmt"
	"hash/fnv"
	"io/fs"
	"net/http"
	"path"
	"slices"
	"strings"
)

// assetIndex knows the client build output (web/ built into internal/assets/dist) and gives each
// file an address carrying a version of its content, as icons have: a versioned address names one
// exact file, so browsers and the Service Worker may keep it for good, and a new build changes the
// addresses the page links (docs/development/decisions/session-and-instant-load.md).
type assetIndex struct {
	files    fs.FS
	versions map[string]string // path in the build → hex FNV-1a hash of its content
}

// newAssetIndex reads every file of the build once; the build is embedded, so it never changes
// while the server runs.
func newAssetIndex(files fs.FS) assetIndex {
	a := assetIndex{files: files, versions: map[string]string{}}
	_ = fs.WalkDir(files, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || hasDotSegment(p) {
			return nil // an unreadable entry is simply not offered
		}
		data, err := fs.ReadFile(files, p)
		if err != nil {
			return nil
		}
		h := fnv.New64a()
		h.Write(data)
		a.versions[p] = fmt.Sprintf("%x", h.Sum64())
		return nil
	})
	return a
}

// URL returns the address the page uses for a file of the build. Fonts are linked by page.css
// under names that already carry their content hash (web/build.mjs), so they need no version.
func (a assetIndex) URL(name string) string {
	v, ok := a.versions[name]
	if !ok || isFont(name) {
		return "/assets/" + name
	}
	return "/assets/" + name + "?v=" + v
}

// handler serves the build under /assets/ (the prefix already stripped), hiding dotfiles such as
// dist/.gitkeep. Only an address naming the current content may be kept: a stale ?v= is checked
// every time, so an old page can never pin new content under its old address.
func (a assetIndex) handler() http.Handler {
	files := http.FileServerFS(a.files)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hasDotSegment(r.URL.Path) {
			http.NotFound(w, r)
			return
		}
		v, known := a.versions[r.URL.Path]
		if isFont(r.URL.Path) || (known && r.URL.Query().Get("v") == v) {
			w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "private, no-cache")
		}
		files.ServeHTTP(w, r)
	})
}

// precache lists the addresses the Service Worker stores when it installs: everything the page
// may need to run, but not the worker's own script or source maps.
func (a assetIndex) precache() []string {
	var urls []string
	for name := range a.versions {
		if name == "sw.js" || path.Ext(name) == ".map" {
			continue
		}
		urls = append(urls, a.URL(name))
	}
	slices.Sort(urls)
	return urls
}

func isFont(name string) bool {
	return strings.HasPrefix(name, "fonts/")
}

// hasDotSegment reports whether any segment of the path starts with a dot.
func hasDotSegment(path string) bool {
	return strings.HasPrefix(path, ".") || strings.Contains(path, "/.")
}
