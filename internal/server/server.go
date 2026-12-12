// Package server wires the HTTP routes: the page, the client assets and the health check.
package server

import (
	"bytes"
	"embed"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"

	"github.com/tomczykhubert/porch/internal/api"
	"github.com/tomczykhubert/porch/internal/config"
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
	mux.HandleFunc("GET /{$}", pageHandler(opts))
	mux.Handle("GET /assets/", http.StripPrefix("/assets/", assetHandler(opts.Assets)))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	})
	return mux
}

func pageHandler(opts Options) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data := struct{ Boot api.BootData }{
			Boot: api.BootData{Version: opts.Version, Locale: opts.Config.Current().Locale},
		}
		var buf bytes.Buffer
		if err := page.Execute(&buf, data); err != nil {
			opts.Logger.Error("render page", "err", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		// The page is per user; never store it in shared caches.
		w.Header().Set("Cache-Control", "private, no-cache")
		_, _ = w.Write(buf.Bytes())
	}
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

func hasDotSegment(path string) bool {
	for i := 0; i < len(path); i++ {
		if path[i] == '.' && (i == 0 || path[i-1] == '/') {
			return true
		}
	}
	return false
}
