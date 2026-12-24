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

// assetIndex gives each file of the client build an address carrying a version of its content, so
// browsers and the Service Worker may keep it for good
// (docs/development/decisions/session-and-instant-load.md).
type assetIndex struct {
	files    fs.FS
	versions map[string]string // path in the build → hex FNV-1a hash of its content
}

// newAssetIndex reads every file once: the build is embedded, so it never changes while the server
// runs.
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

// URL gives fonts no version: page.css links them under names that already carry their content
// hash (web/build.mjs).
func (a assetIndex) URL(name string) string {
	v, ok := a.versions[name]
	if !ok || isFont(name) {
		return "/assets/" + name
	}
	return "/assets/" + name + "?v=" + v
}

// handler hides dotfiles such as dist/.gitkeep. Only an address naming the current content may be
// kept: a stale ?v= is checked every time, so an old page can never pin new content under it.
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

// precache lists what the Service Worker stores when it installs: not its own script, nor source
// maps, nor the fonts of non-Latin scripts, which it keeps once a page uses them.
func (a assetIndex) precache() []string {
	var urls []string
	for name := range a.versions {
		if name == "sw.js" || path.Ext(name) == ".map" || isNonLatinFont(name) {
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

// isNonLatinFont reads the script from the name the font package gives its files, such as
// inter-latin-ext-wght-normal.
func isNonLatinFont(name string) bool {
	return isFont(name) && !strings.Contains(name, "-latin-")
}

func hasDotSegment(path string) bool {
	return strings.HasPrefix(path, ".") || strings.Contains(path, "/.")
}
