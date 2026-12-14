// Package icons serves the deployer's icon files (the icons directory next to the config file),
// so the browser never fetches an icon from a third party.
package icons

import (
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"
)

// contentTypes are the icon formats served, by extension (the config accepts the same ones).
var contentTypes = map[string]string{
	".svg":  "image/svg+xml",
	".png":  "image/png",
	".webp": "image/webp",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".ico":  "image/x-icon",
}

// Dir is a directory of icon files. It is read on every call, so icons added or replaced while
// the server runs are picked up without a restart.
type Dir string

// URL returns the address of the named icon, with a version that changes when the file does, so
// browsers may cache it for good; "" if there is no such icon.
func (d Dir) URL(name string) string {
	info, err := d.stat(name)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("/icons/%s?v=%s", name, version(info))
}

// version names the file's current content: it changes when the file is replaced.
func version(info fs.FileInfo) string {
	h := fnv.New64a()
	fmt.Fprintf(h, "%d/%d", info.ModTime().UnixNano(), info.Size())
	return fmt.Sprintf("%x", h.Sum64())
}

// Handler serves GET /icons/{name}.
func (d Dir) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		f, info, err := d.open(name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		h := w.Header()
		h.Set("Content-Type", contentTypes[path.Ext(name)])
		h.Set("X-Content-Type-Options", "nosniff")
		// An SVG can hold scripts; if one is opened on its own, nothing in it may run.
		h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
		// Only an address naming the file as it is now can be kept: a stale or missing version is
		// checked every time, so an old page can never pin new content under its old address.
		if r.URL.Query().Get("v") == version(info) {
			h.Set("Cache-Control", "private, max-age=31536000, immutable")
		} else {
			h.Set("Cache-Control", "private, no-cache")
		}
		http.ServeContent(w, r, name, info.ModTime(), f.(io.ReadSeeker))
	})
}

var errNotIcon = errors.New("not an icon")

func (d Dir) stat(name string) (fs.FileInfo, error) {
	f, info, err := d.open(name)
	if err != nil {
		return nil, err
	}
	f.Close()
	return info, nil
}

// open opens an icon by plain file name. os.Root keeps the lookup inside the directory, even
// through symbolic links.
func (d Dir) open(name string) (fs.File, fs.FileInfo, error) {
	if _, ok := contentTypes[path.Ext(name)]; !ok || strings.ContainsAny(name, `/\`) || strings.HasPrefix(name, ".") {
		return nil, nil, errNotIcon
	}
	root, err := os.OpenRoot(string(d))
	if err != nil {
		return nil, nil, err
	}
	defer root.Close()
	f, err := root.Open(name)
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		f.Close()
		return nil, nil, errNotIcon
	}
	return f, info, nil
}
