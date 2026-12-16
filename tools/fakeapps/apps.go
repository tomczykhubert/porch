package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// immichFiles maps a variant and an Immich API path to its recorded answer in the test data.
var immichFiles = map[string]map[string]string{
	"ok":   {"/api/server/statistics": "statistics.json", "/api/server/storage": "storage.json"},
	"full": {"/api/server/statistics": "statistics.json", "/api/server/storage": "storage-full.json"},
}

// sparkyFitnessFiles maps a variant to its dashboard answer in the test data.
var sparkyFitnessFiles = map[string]string{
	"sparkyfitness":       "stats-food-day.json",
	"sparkyfitness-empty": "stats-empty-day.json",
	"sparkyfitness-over":  "stats-over-goal.json",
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

// bazarrFiles maps a variant and a Bazarr API path (without its query) to its answer in the test data.
var bazarrFiles = map[string]map[string]string{
	"bazarr":      {"/api/badges": "badges.json", "/api/episodes/wanted": "episodes-wanted.json", "/api/movies/wanted": "movies-wanted.json"},
	"bazarr-busy": {"/api/badges": "badges-busy.json", "/api/episodes/wanted": "episodes-wanted-busy.json", "/api/movies/wanted": "movies-wanted-busy.json"},
}

// bazarrUnauthorized is Bazarr's answer to a wrong or missing key, as recorded.
const bazarrUnauthorized = `{"message":"The server could not verify that you are authorized to access the URL requested. You either supplied the wrong credentials (e.g. a bad password), or your browser doesn't understand how to supply the credentials required."}`

// New answers like the apps, from the answers under dir (internal/widgets/testdata).
// Immich: /ok/... as recorded, /full/... with a disk past the widget's threshold, /down/... with
// 500, and 401 to a request without key. Proxmox: /pve/... as recorded, for any token whose secret
// is key. AdGuard Home: /adguard/... as recorded, with no credentials, as one behind an SSO proxy.
// Alertmanager: /alertmanager/api/v2/alerts as recorded, with no credentials: with a filter, the
// recorded answer to severity!="none" whatever the filter, and 404 to any other path.
// Seerr: /seerr/... as recorded, /seerr-busy/... with pending requests and an open issue, and 403
// to a request without key. Sonarr and Radarr: /sonarr/... and /radarr/... as recorded, /sonarr-busy/...
// and /radarr-busy/... with a busy queue, unmatched downloads and health issues, and 401 with no body
// to a request without key. Bazarr: /bazarr/... as recorded, /bazarr-busy/... with a health issue,
// and 401 with a JSON message to a request without key. Cleanuparr: /cleanuparr/api/v2/stats with a
// busy week, 400 to an hours that is not an integer, and 401 with no body to a request without
// the key in X-Api-Key. Paperless-ngx: /paperless/api/statistics/ as recorded, and 401 to a
// request without "Token " and key in Authorization. Proxmox Backup Server: /pbs/... as recorded and
// /pbs-busy/... with a machine overdue and failed tasks, both with the backups moved to the present,
// whatever the query, and 401 in plain text to a request without a PBSAPIToken header ending in key.
// SparkyFitness: /sparkyfitness/api/dashboard/stats (a day with food), /sparkyfitness-empty/...
// (nothing logged) and /sparkyfitness-over/... (past the goal), 401 with the recorded body to a
// request without key in X-Api-Key, and 500 to any query, as to a date SparkyFitness cannot read.
// Backrest: POST /backrest/v1.Backrest/GetSummaryDashboard as recorded and /backrest-busy/... with a
// plan failing and overdue, both with the backups moved to the present, with no credentials, as a
// Backrest with its login off, and 405 to a GET, as Connect RPC answers it. Jellyfin:
// /jellyfin/Sessions (one stream playing, one paused, one session with nothing on) and
// /jellyfin/Items/Counts, and 401 with no body to a request without MediaBrowser Token="key" in
// Authorization.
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
	mux.HandleFunc("GET /alertmanager/api/v2/alerts", func(w http.ResponseWriter, r *http.Request) {
		file := "alerts.json"
		if r.URL.Query().Has("filter") {
			file = "alerts-filtered.json" // the answer to severity!="none"
		}
		serveFile(w, filepath.Join(dir, "alertmanager", file))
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
	for variant, files := range bazarrFiles {
		mux.HandleFunc("GET /"+variant+"/", func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-API-KEY") != key {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(bazarrUnauthorized))
				return
			}
			file, ok := files[r.URL.Path[len(variant)+1:]]
			if !ok {
				http.NotFound(w, r)
				return
			}
			serveFile(w, filepath.Join(dir, "bazarr", file))
		})
	}
	mux.HandleFunc("GET /cleanuparr/api/v2/stats", func(w http.ResponseWriter, r *http.Request) {
		// Cleanuparr answers 401 with no body to a request without the key, an Authorization header
		// alone included; beside the key, the key wins.
		if r.Header.Get("X-Api-Key") != key {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		// An hours that is not an integer is refused by Cleanuparr's framework, not clamped.
		if r.URL.Query().Has("hours") {
			if _, err := strconv.Atoi(r.URL.Query().Get("hours")); err != nil {
				w.Header().Set("Content-Type", "application/problem+json")
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"title":"One or more validation errors occurred.","status":400}`))
				return
			}
		}
		serveFile(w, filepath.Join(dir, "cleanuparr", "stats.json"))
	})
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
	for variant, file := range sparkyFitnessFiles {
		mux.HandleFunc("GET /"+variant+"/api/dashboard/stats", func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Header.Get("X-Api-Key") != key:
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.WriteHeader(http.StatusUnauthorized)
				body, _ := os.ReadFile(filepath.Join(dir, "sparkyfitness", "401.json"))
				_, _ = w.Write(body)
			case r.URL.RawQuery != "":
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"error":"Internal Server Error"}`))
			default:
				serveFile(w, filepath.Join(dir, "sparkyfitness", file))
			}
		})
	}
	for variant, files := range pbsFiles {
		mux.HandleFunc("GET /"+variant+"/", func(w http.ResponseWriter, r *http.Request) {
			auth := r.Header.Get("Authorization")
			if !strings.HasPrefix(auth, "PBSAPIToken=") || !strings.HasSuffix(auth, ":"+key) {
				w.Header()["Content-Type"] = nil // as PBS: plain text, with no Content-Type
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte("authentication failed"))
				return
			}
			path := r.URL.Path[len(variant)+1:]
			file, ok := files[path]
			switch {
			case !ok:
				http.NotFound(w, r)
			case path == pbsGroupsPath:
				serveGroupsMovedToNow(w, filepath.Join(dir, "pbs", file))
			default:
				serveFile(w, filepath.Join(dir, "pbs", file))
			}
		})
	}
	for variant, file := range backrestFiles {
		mux.HandleFunc("POST /"+variant+"/v1.Backrest/GetSummaryDashboard", func(w http.ResponseWriter, _ *http.Request) {
			serveBackrestMovedToNow(w, filepath.Join(dir, "backrest", file))
		})
	}
	for path, file := range jellyfinFiles {
		mux.HandleFunc("GET /jellyfin"+path, func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != `MediaBrowser Token="`+key+`"` {
				w.Header()["Content-Type"] = nil // as Jellyfin: no body, no Content-Type
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			serveFile(w, filepath.Join(dir, "jellyfin", file))
		})
	}
	return mux
}

// pbsGroupsPath is the path of the groups of the datastore the example's PBS tile shows.
const pbsGroupsPath = "/api2/json/admin/datastore/local/groups"

// pbsFiles maps a variant and a Proxmox Backup Server API path (without its query) to its answer in
// the test data.
var pbsFiles = map[string]map[string]string{
	"pbs": {
		pbsGroupsPath:                       "groups-local.json",
		"/api2/json/status/datastore-usage": "datastore-usage.json",
		"/api2/json/nodes/localhost/tasks":  "tasks-24h.json",
	},
	"pbs-busy": {
		pbsGroupsPath:                       "groups-local-overdue.json",
		"/api2/json/status/datastore-usage": "datastore-usage.json",
		"/api2/json/nodes/localhost/tasks":  "tasks-errors-30d.json",
	},
}

// pbsRecorded is when the PBS answers in the test data were recorded.
var pbsRecorded = time.Unix(1797120600, 0)

// serveGroupsMovedToNow answers with recorded backup groups whose last-backup times are moved by
// as long as has passed since the recording, so the backups are as old now as they were then and
// the example's tile does not turn overdue a day after the recording.
func serveGroupsMovedToNow(w http.ResponseWriter, path string) {
	body, err := os.ReadFile(path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	var groups struct {
		Data []map[string]any `json:"data"`
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber() // keeps the times whole numbers
	if err := decoder.Decode(&groups); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	moved := int64(time.Since(pbsRecorded) / time.Second)
	for _, g := range groups.Data {
		at, _ := g["last-backup"].(json.Number).Int64()
		g["last-backup"] = at + moved
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(groups)
}

// backrestFiles maps a variant to its answer to GetSummaryDashboard in the test data.
var backrestFiles = map[string]string{
	"backrest":      "summary-dashboard.json",
	"backrest-busy": "summary-dashboard-busy.json",
}

// jellyfinFiles maps a Jellyfin API path to its answer in the test data.
var jellyfinFiles = map[string]string{
	"/Sessions":     "sessions.json",
	"/Items/Counts": "items-counts.json",
}

// backrestRecorded is when the Backrest answers in the test data were recorded.
var backrestRecorded = time.UnixMilli(1797120600000)

// serveBackrestMovedToNow answers with a recorded dashboard whose plans' recent backups are moved
// by as long as has passed since the recording, so the example's newest backup is as old now as it
// was then. The days Backrest marks overdue are kept as recorded: the last one is today. The
// repositories' summaries, which the widget does not read, are left as recorded.
func serveBackrestMovedToNow(w http.ResponseWriter, path string) {
	body, err := os.ReadFile(path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	var dashboard map[string]any
	if err := json.Unmarshal(body, &dashboard); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	moved := time.Since(backrestRecorded).Milliseconds()
	plans, _ := dashboard["planSummaries"].([]any)
	for _, plan := range plans {
		recent, _ := plan.(map[string]any)["recentBackups"].(map[string]any)
		times, _ := recent["timestampMs"].([]any)
		for i, at := range times {
			ms, _ := strconv.ParseInt(at.(string), 10, 64) // protobuf writes 64-bit numbers as text
			times[i] = strconv.FormatInt(ms+moved, 10)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(dashboard)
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
