// Package server wires the HTTP routes: the page, the client assets and the health check.
package server

import (
	"bytes"
	"embed"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"

	"github.com/tomczykhubert/porch/internal/config"
	"github.com/tomczykhubert/porch/internal/viewer"
)

//go:embed templates/*.html
var templates embed.FS

var page = template.Must(template.ParseFS(templates, "templates/page.html"))

// Options configures the handler.
type Options struct {
	Version string
	Config  *config.Store // read on every request, so a reload applies at once
	Assets  fs.FS
	Logger  *slog.Logger
}

// New returns the handler serving all of Porch's routes.
func New(opts Options) http.Handler {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.Config == nil {
		opts.Config = config.NewStore(config.Default())
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", scoped(opts.Config, pageHandler(opts.Version, opts.Logger)))
	mux.Handle("GET /assets/", http.StripPrefix("/assets/", assetHandler(opts.Assets)))
	mux.HandleFunc("GET /healthz", healthz)
	return mux
}

// scopedHandler serves one viewer and is given only the part of the config they may see.
type scopedHandler func(w http.ResponseWriter, r *http.Request, visible *config.Config)

// scoped is how every route that shows config items is registered: it reads the current config
// once, works out the viewer's audiences and passes the handler only what they may see, so no
// handler can reach the unfiltered config by mistake.
func scoped(store *config.Store, h scopedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cfg := store.Current()
		h(w, r, cfg.ForAudiences(viewer.Audiences(r, cfg)))
	}
}

func pageHandler(version string, logger *slog.Logger) scopedHandler {
	return func(w http.ResponseWriter, r *http.Request, visible *config.Config) {
		view := newPageView(visible, version)
		var buf bytes.Buffer
		if err := page.Execute(&buf, view); err != nil {
			logger.Error("render page", "err", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		// The page is per user; never store it in shared caches.
		w.Header().Set("Cache-Control", "private, no-cache")
		_, _ = w.Write(buf.Bytes())
	}
}

// healthz answers the container health check; it needs no config and no auth headers.
func healthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok\n"))
}

// assetHandler serves the client build output, hiding dotfiles (e.g. dist/.gitkeep).
func assetHandler(assets fs.FS) http.Handler {
	files := http.FileServerFS(assets)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hasDotSegment(r.URL.Path) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "private, no-cache")
		files.ServeHTTP(w, r)
	})
}

// hasDotSegment reports whether any segment of the path starts with a dot.
func hasDotSegment(path string) bool {
	return strings.HasPrefix(path, ".") || strings.Contains(path, "/.")
}
