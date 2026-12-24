// Package server serves Porch over HTTP: the page, the JSON API the page calls, the Service Worker
// and the static files.
package server

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"sync"

	"github.com/tomczykhubert/porch/internal/config"
	"github.com/tomczykhubert/porch/internal/icons"
	"github.com/tomczykhubert/porch/internal/notifications"
	"github.com/tomczykhubert/porch/internal/status"
	"github.com/tomczykhubert/porch/internal/viewer"
	"github.com/tomczykhubert/porch/internal/weather"
)

//go:embed templates/*.html
var templates embed.FS

//go:embed templates/theme.js
var themeScript string

// inlineScripts are the page's inline scripts, each the bytes the template writes and the policy
// hashes. A new inline script goes in this list, or the browser refuses it.
var inlineScripts = []string{themeScript}

var page = template.Must(template.New("page.html").Funcs(template.FuncMap{
	"themeScript": func() template.JS { return template.JS(themeScript) },
}).ParseFS(templates, "templates/page.html"))

// pagePolicy is the Content-Security-Policy of the page. It is the same for every request, so it
// is built once.
var pagePolicy = contentSecurityPolicy(inlineScripts)

type Options struct {
	Version       string
	Config        *config.Store // read on every request, so a reload applies at once
	Icons         icons.Dir
	Weather       *weather.Service       // nil: no weather
	Status        *status.Service        // nil: no status labels
	Widgets       *Widgets               // nil: no widgets
	Notifications *notifications.Service // nil: no notifications
	Assets        fs.FS
	Logger        *slog.Logger
}

func New(opts Options) http.Handler {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.Config == nil {
		opts.Config = config.NewStore(config.Default())
	}
	if opts.Assets == nil {
		opts.Assets = embed.FS{} // no client build: the page has no script or styles
	}
	// Everything but the health check is for viewers who came through the proxy.
	assets := newAssetIndex(opts.Assets)
	viewers := http.NewServeMux()
	viewers.HandleFunc("GET /{$}", scoped(opts.Config, opts.Logger, pageHandler(opts.Version, assets, opts.Icons, opts.Weather, opts.Status, opts.Widgets, opts.Logger)))
	viewers.HandleFunc("GET /api/status", scoped(opts.Config, opts.Logger, statusHandler(opts.Status)))
	viewers.HandleFunc("GET /api/session", sessionHandler(opts.Config))
	viewers.HandleFunc("GET /api/widgets", scoped(opts.Config, opts.Logger, widgetsHandler(opts.Widgets)))
	viewers.HandleFunc("GET /api/weather", scoped(opts.Config, opts.Logger, weatherHandler(opts.Weather, opts.Logger)))
	viewers.HandleFunc("GET /api/notifications", scoped(opts.Config, opts.Logger, notificationsHandler(opts.Notifications)))
	viewers.HandleFunc("GET /sw.js", workerHandler(opts.Config, assets, opts.Logger))
	viewers.Handle("GET /assets/", http.StripPrefix("/assets/", assets.handler()))
	viewers.Handle("GET /icons/{name}", opts.Icons.Handler())

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthz) // the container health check calls it over loopback
	mux.Handle("/", throughProxy(opts.Config, opts.Logger, viewers))
	return mux
}

// throughProxy refuses, in forward mode, requests that did not come from the proxy for a
// logged-in user.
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

// scopedHandler is given only the part of the config its viewer may see.
type scopedHandler func(w http.ResponseWriter, r *http.Request, visible *config.Config)

// scoped registers every route that shows config items, so no handler can reach the unfiltered
// config by mistake.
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

func pageHandler(version string, assets assetIndex, iconDir icons.Dir, svc *weather.Service, statusSvc *status.Service, widgetSvc *Widgets, logger *slog.Logger) scopedHandler {
	var missing sync.Map // icon names already reported missing
	iconURL := func(name string) string {
		url := iconDir.URL(name)
		if url == "" {
			if _, seen := missing.LoadOrStore(name, true); !seen {
				logger.Warn("icon file not found; showing the initial instead, or the other file of a pair", "icon", name, "dir", string(iconDir))
			}
		}
		return url
	}
	return func(w http.ResponseWriter, r *http.Request, visible *config.Config) {
		view := newPageView(visible, version, iconURL, statesFor(statusSvc, visible), widgetSvc.placeholders(visible))
		view.Boot.Weather = cachedWeather(svc, visible)
		view.CSSURL, view.JSURL = assets.URL("page.css"), assets.URL("main.js")
		view.FaviconURL, view.FaviconPNGURL = assets.URL("favicon.svg"), assets.URL("favicon-32.png")
		view.AppIconURL = assets.URL("apple-touch-icon.png")
		wallpaper := iconView{URL: assets.URL("wallpaper-light.jpg"), DarkURL: assets.URL("wallpaper-dark.jpg")}
		view.Background = newBackgroundView(visible.Background, iconURL, wallpaper)
		view.Boot.User = sessionID(viewer.User(r, visible))
		var buf bytes.Buffer
		if err := page.Execute(&buf, view); err != nil {
			logger.Error("render page", "err", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", pagePolicy)
		// The page is per user; never store it in shared caches.
		w.Header().Set("Cache-Control", "private, no-cache")
		w.Header().Set("Porch-Version", workerVersion(assets, visible.ServiceWorker))
		_, _ = w.Write(buf.Bytes())
	}
}

func contentSecurityPolicy(scripts []string) string {
	scriptSrc := "'self'"
	for _, s := range scripts {
		sum := sha256.Sum256([]byte(s))
		scriptSrc += " 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	}
	return "default-src 'none'; script-src " + scriptSrc + "; style-src 'self'; style-src-attr 'unsafe-inline'; " +
		"img-src 'self'; font-src 'self'; connect-src 'self'; worker-src 'self'; " +
		"base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
}

// healthz needs no config and no auth headers.
func healthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok\n"))
}
