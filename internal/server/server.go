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
	"sync"

	"github.com/tomczykhubert/porch/internal/config"
	"github.com/tomczykhubert/porch/internal/icons"
	"github.com/tomczykhubert/porch/internal/status"
	"github.com/tomczykhubert/porch/internal/viewer"
	"github.com/tomczykhubert/porch/internal/weather"
)

//go:embed templates/*.html
var templates embed.FS

var page = template.Must(template.ParseFS(templates, "templates/page.html"))

// Options configures the handler.
type Options struct {
	Version string
	Config  *config.Store // read on every request, so a reload applies at once
	Icons   icons.Dir
	Weather *weather.Service // nil: no weather
	Status  *status.Service  // nil: no status dots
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
	// Everything but the health check is for viewers who came through the proxy.
	viewers := http.NewServeMux()
	viewers.HandleFunc("GET /{$}", scoped(opts.Config, opts.Logger, pageHandler(opts.Version, opts.Icons, opts.Weather, opts.Status, opts.Logger)))
	viewers.HandleFunc("GET /api/status", scoped(opts.Config, opts.Logger, statusHandler(opts.Status)))
	viewers.HandleFunc("GET /api/weather", scoped(opts.Config, opts.Logger, weatherHandler(opts.Weather, opts.Logger)))
	viewers.Handle("GET /assets/", http.StripPrefix("/assets/", assetHandler(opts.Assets)))
	viewers.Handle("GET /icons/{name}", opts.Icons.Handler())

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthz) // the container health check calls it over loopback
	mux.Handle("/", throughProxy(opts.Config, opts.Logger, viewers))
	return mux
}

// throughProxy refuses, in forward mode, requests that did not come from the proxy for a
// logged-in user (see viewer.Audiences).
func throughProxy(store *config.Store, logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := viewer.Audiences(r, store.Current()); err != nil {
			refuse(w, r, logger, err)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func refuse(w http.ResponseWriter, r *http.Request, logger *slog.Logger, err error) {
	logger.Warn("refused: Porch must be reached through the forward-auth proxy",
		"remote", r.RemoteAddr, "path", r.URL.Path, "reason", err)
	http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
}

// scopedHandler serves one viewer and is given only the part of the config they may see.
type scopedHandler func(w http.ResponseWriter, r *http.Request, visible *config.Config)

// scoped is how every route that shows config items is registered: it reads the current config
// once, works out the viewer's audiences and passes the handler only what they may see, so no
// handler can reach the unfiltered config by mistake.
func scoped(store *config.Store, logger *slog.Logger, h scopedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cfg := store.Current() // read once: a reload between the checks cannot mix two configs
		audiences, err := viewer.Audiences(r, cfg)
		if err != nil {
			refuse(w, r, logger, err)
			return
		}
		h(w, r, cfg.ForAudiences(audiences))
	}
}

func pageHandler(version string, iconDir icons.Dir, svc *weather.Service, statusSvc *status.Service, logger *slog.Logger) scopedHandler {
	var missing sync.Map // icon names already reported missing
	iconURL := func(name string) string {
		url := iconDir.URL(name)
		if url == "" {
			if _, seen := missing.LoadOrStore(name, true); !seen {
				logger.Warn("icon file not found; showing the initial instead", "icon", name, "dir", string(iconDir))
			}
		}
		return url
	}
	return func(w http.ResponseWriter, r *http.Request, visible *config.Config) {
		view := newPageView(visible, version, iconURL, statesFor(statusSvc, visible))
		view.Boot.Weather = cachedWeather(svc, visible)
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
		if strings.HasPrefix(r.URL.Path, "fonts/") {
			// Font files are named by their content (web/build.mjs), so a name never changes meaning.
			w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "private, no-cache")
		}
		files.ServeHTTP(w, r)
	})
}

// hasDotSegment reports whether any segment of the path starts with a dot.
func hasDotSegment(path string) bool {
	return strings.HasPrefix(path, ".") || strings.Contains(path, "/.")
}
