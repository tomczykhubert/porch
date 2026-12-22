package server

import (
	"encoding/json"
	"net/http"

	"github.com/tomczykhubert/porch/internal/api"
	"github.com/tomczykhubert/porch/internal/config"
	"github.com/tomczykhubert/porch/internal/status"
)

// monitorURL is the address checked for a tile's status; "" when monitor is false, and for the
// Other apps entry.
func monitorURL(t config.Tile) string {
	switch {
	case t.OtherApps, t.Monitor != nil && t.Monitor.Disabled:
		return ""
	case t.Monitor != nil && t.Monitor.URL != "":
		return string(t.Monitor.URL)
	}
	return string(t.URL)
}

func monitoredURLs(cfg *config.Config) []string {
	var urls []string
	for _, tab := range cfg.Tabs {
		for _, g := range tab.Groups {
			for _, t := range g.Tiles {
				if u := monitorURL(t); u != "" {
					urls = append(urls, u)
				}
			}
		}
	}
	return urls
}

// statesFor starts checks where due; nil without a status service.
func statesFor(svc *status.Service, cfg *config.Config) map[string]status.State {
	if svc == nil {
		return nil
	}
	return svc.States(monitoredURLs(cfg))
}

// statusHandler serves GET /api/status. Only keys go out, never the checked addresses.
func statusHandler(svc *status.Service) scopedHandler {
	return func(w http.ResponseWriter, r *http.Request, visible *config.Config) {
		out := api.Statuses{}
		for url, st := range statesFor(svc, visible) {
			out[status.Key(url)] = string(st)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "private, no-cache")
		_ = json.NewEncoder(w).Encode(out)
	}
}
