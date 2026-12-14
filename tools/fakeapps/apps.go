package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// immichFiles maps a variant and an Immich API path to its recorded answer in the test data.
var immichFiles = map[string]map[string]string{
	"ok":   {"/api/server/statistics": "statistics.json", "/api/server/storage": "storage.json"},
	"full": {"/api/server/statistics": "statistics.json", "/api/server/storage": "storage-full.json"},
}

// seerrFiles maps a variant and a Seerr API path to its answer in the test data.
var seerrFiles = map[string]map[string]string{
	"seerr":      {"/api/v1/request/count": "request-count.json", "/api/v1/issue/count": "issue-count.json"},
	"seerr-busy": {"/api/v1/request/count": "request-count-pending.json", "/api/v1/issue/count": "issue-count-open.json"},
}

// servarrFiles maps a variant, as it starts the URL, to its app's folder in the test data and to the
// answer of each Sonarr or Radarr API path (without its query).
var servarrFiles = map[string]struct {
	app   string
	files map[string]string
}{
	"sonarr":      {"sonarr", servarrAnswers("wanted-missing.json", "queue-status.json", "health.json", "wanted-cutoff.json")},
	"sonarr-busy": {"sonarr", servarrAnswers("wanted-missing-busy.json", "queue-status-busy.json", "health-issues.json", "wanted-cutoff-busy.json")},
	"radarr":      {"radarr", servarrAnswers("wanted-missing.json", "queue-status.json", "health.json", "wanted-cutoff.json")},
	"radarr-busy": {"radarr", servarrAnswers("wanted-missing.json", "queue-status-busy.json", "health-issues.json", "wanted-cutoff-busy.json")},
}

// servarrAnswers lists the files that answer a Sonarr or Radarr's four API paths.
func servarrAnswers(missing, queue, health, cutoff string) map[string]string {
	return map[string]string{
		"/api/v3/wanted/missing": missing,
		"/api/v3/queue/status":   queue,
		"/api/v3/health":         health,
		"/api/v3/wanted/cutoff":  cutoff,
	}
}

// New answers like the apps, from the recorded answers under dir (internal/widgets/testdata).
// Immich: /ok/... as recorded, /full/... with a disk past the widget's threshold, /down/... with
// 500, and 401 to a request without key. Proxmox: /pve/... as recorded, for any token whose secret
// is key. AdGuard Home: /adguard/... as recorded, with no credentials, as one behind an SSO proxy.
// Seerr: /seerr/... as recorded, /seerr-busy/... with pending requests and an open issue, and 403
// to a request without key. Sonarr and Radarr: /sonarr/... and /radarr/... as recorded, /sonarr-busy/...
// and /radarr-busy/... with a busy queue, unmatched downloads and health issues, and 401 with no body
// to a request without key. Paperless-ngx: /paperless/api/statistics/ as recorded, and 401 to a
// request without "Token " and key in Authorization.
func New(dir, key string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /down/", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "down", http.StatusInternalServerError)
	})
	for variant, files := range immichFiles {
		mux.HandleFunc("GET /"+variant+"/", func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("x-api-key") != key {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"message":"Invalid API key"}`))
				return
			}
			file, ok := files[r.URL.Path[len(variant)+1:]]
			if !ok {
				http.NotFound(w, r)
				return
			}
			serveFile(w, filepath.Join(dir, "immich", file))
		})
	}
	mux.HandleFunc("GET /pve/api2/json/cluster/resources", func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "PVEAPIToken=") ||
			!strings.HasSuffix(r.Header.Get("Authorization"), "="+key) {
			w.WriteHeader(http.StatusUnauthorized) // as Proxmox: no body
			return
		}
		serveFile(w, filepath.Join(dir, "proxmox", "cluster-resources.json"))
	})
	mux.HandleFunc("GET /adguard/control/stats", func(w http.ResponseWriter, _ *http.Request) {
		serveFile(w, filepath.Join(dir, "adguard", "stats.json"))
	})
	mux.HandleFunc("GET /adguard/control/stats/config", func(w http.ResponseWriter, _ *http.Request) {
		serveFile(w, filepath.Join(dir, "adguard", "stats-config.json"))
	})
	for variant, files := range seerrFiles {
		mux.HandleFunc("GET /"+variant+"/", func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Api-Key") != key {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"status":403,"error":"You do not have permission to access this endpoint"}`))
				return
			}
			file, ok := files[r.URL.Path[len(variant)+1:]]
			if !ok {
				http.NotFound(w, r)
				return
			}
			serveFile(w, filepath.Join(dir, "seerr", file))
		})
	}
	for variant, v := range servarrFiles {
		mux.HandleFunc("GET /"+variant+"/", func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Api-Key") != key {
				w.WriteHeader(http.StatusUnauthorized) // as both apps: no body
				return
			}
			file, ok := v.files[r.URL.Path[len(variant)+1:]]
			if !ok {
				http.NotFound(w, r)
				return
			}
			serveFile(w, filepath.Join(dir, v.app, file))
		})
	}
	mux.HandleFunc("GET /paperless/api/statistics/{$}", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Token "+key {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("WWW-Authenticate", "Token")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"detail":"Invalid token."}`))
			return
		}
		serveFile(w, filepath.Join(dir, "paperless", "statistics.json"))
	})
	return mux
}

// serveFile answers with a recorded answer as JSON.
func serveFile(w http.ResponseWriter, path string) {
	body, err := os.ReadFile(path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body)
}
