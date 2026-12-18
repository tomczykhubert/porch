package server

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io/fs"
	"log/slog"
	"net/http"

	"github.com/tomczykhubert/porch/internal/config"
)

// workerConfig is what the Service Worker needs to know about this build and config. The server
// writes it as the first line of /sw.js, so a new build or a change of the switch changes the
// script's bytes, which is how browsers notice a new worker.
type workerConfig struct {
	Version  string   `json:"version"`  // names the worker's cache: porch-<version>
	Precache []string `json:"precache"` // what the page needs to run, stored when the worker installs
	Enabled  bool     `json:"enabled"`  // false: the worker clears its caches and unregisters
}

// workerHandler serves GET /sw.js: the built worker (web/src/sw.ts) after its config line. It is at
// the root because a worker controls only the pages under its own path, and it is behind the proxy
// like everything else (docs/development/decisions/session-and-instant-load.md).
func workerHandler(store *config.Store, assets assetIndex, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		script, err := fs.ReadFile(assets.files, "sw.js")
		if err != nil {
			http.NotFound(w, r) // a Go build without the client: no worker, the page works without it
			return
		}
		line, err := workerConfigLine(assets, store.Current().ServiceWorker)
		if err != nil {
			logger.Error("render worker config", "err", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		// Checked on every update: browsers compare the script's bytes to find a new worker.
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(append(line, script...))
	}
}

// workerConfigLine is the script's first line, `const PORCH_WORKER = {...};`.
func workerConfigLine(assets assetIndex, enabled bool) ([]byte, error) {
	precache := assets.precache()
	data, err := json.Marshal(workerConfig{Version: workerVersion(assets, enabled), Precache: precache, Enabled: enabled})
	if err != nil {
		return nil, err
	}
	return fmt.Appendf(nil, "const PORCH_WORKER = %s;\n", data), nil
}

// workerVersion changes whenever the worker's config or its own code does, so a fixed worker
// starts with a clean cache instead of entries stored under its predecessor's rules. The page
// carries it too (header Porch-Version), so a worker keeps only a page of its own version: a newer
// build's page links files that worker's cache does not have.
func workerVersion(assets assetIndex, enabled bool) string {
	h := fnv.New64a()
	fmt.Fprintf(h, "%v %q %s", enabled, assets.precache(), assets.versions["sw.js"])
	return fmt.Sprintf("%x", h.Sum64())
}
