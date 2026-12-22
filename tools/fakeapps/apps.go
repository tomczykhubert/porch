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

var sparkyFitnessFiles = map[string]string{
	"sparkyfitness":       "stats-food-day.json",
	"sparkyfitness-empty": "stats-empty-day.json",
	"sparkyfitness-over":  "stats-over-goal.json",
}

// sureFiles maps a variant and a Sure API path to its answer. The household budget is read by its
// id, which the budgets' answer gives; another id is 404, as a budget gone since the list.
var sureFiles = map[string]map[string]string{
	"sure":      sureAnswers("budget.json"),
	"sure-over": sureAnswers("budget-over.json"),
}

func sureAnswers(household string) map[string]string {
	return map[string]string{
		"/api/v1/budgets": "budgets.json",
		"/api/v1/budgets/0b5e2f7c-8d1a-4c3e-9f60-2a7b4d9e1c35": household,
		"/api/v1/balance_sheet":                                "balance-sheet.json",
	}
}

// seerr-old answers as Overseerr does, without the completed count Seerr added in 3.0 (made by hand
// from the recording).
var seerrFiles = map[string]map[string]string{
	"seerr":      {"/api/v1/request/count": "request-count.json", "/api/v1/issue/count": "issue-count.json"},
	"seerr-busy": {"/api/v1/request/count": "request-count-pending.json", "/api/v1/issue/count": "issue-count-open.json"},
	"seerr-old":  {"/api/v1/request/count": "request-count-overseerr.json", "/api/v1/issue/count": "issue-count.json"},
}

// servarrFiles maps a variant to its app's folder in the test data and to the answer of each API
// path (without its query).
var servarrFiles = map[string]struct {
	app   string
	files map[string]string
}{
	"sonarr":      {"sonarr", servarrAnswers("wanted-missing.json", "queue-status.json", "health.json", "wanted-cutoff.json")},
	"sonarr-busy": {"sonarr", servarrAnswers("wanted-missing-busy.json", "queue-status-busy.json", "health-issues.json", "wanted-cutoff-busy.json")},
	"radarr":      {"radarr", servarrAnswers("wanted-missing.json", "queue-status.json", "health.json", "wanted-cutoff.json")},
	"radarr-busy": {"radarr", servarrAnswers("wanted-missing.json", "queue-status-busy.json", "health-issues.json", "wanted-cutoff-busy.json")},
}

func servarrAnswers(missing, queue, health, cutoff string) map[string]string {
	return map[string]string{
		"/api/v3/wanted/missing": missing,
		"/api/v3/queue/status":   queue,
		"/api/v3/health":         health,
		"/api/v3/wanted/cutoff":  cutoff,
	}
}

var bazarrFiles = map[string]map[string]string{
	"bazarr":      {"/api/badges": "badges.json", "/api/episodes/wanted": "episodes-wanted.json", "/api/movies/wanted": "movies-wanted.json"},
	"bazarr-busy": {"/api/badges": "badges-busy.json", "/api/episodes/wanted": "episodes-wanted-busy.json", "/api/movies/wanted": "movies-wanted-busy.json"},
}

// qbittorrentFiles maps each request the widget sends, path and query, to its answer. Another
// filter is 404, so a misspelt one shows: qBittorrent itself answers it with every torrent.
var qbittorrentFiles = map[string]string{
	"/api/v2/transfer/info":                    "transfer-info-busy.json",
	"/api/v2/torrents/info?filter=downloading": "torrents-downloading.json",
	"/api/v2/torrents/info?filter=errored":     "torrents-none.json",
}

// aurralFiles maps a variant and each request the widget sends, path and query, to its answer.
// Another query is 404, so a misspelt status shows: Aurral's queue ignores one it doesn't know.
var aurralFiles = map[string]map[string]string{
	"aurral":      aurralAnswers("queue-review-none.json"),
	"aurral-busy": aurralAnswers("queue-review-two.json"),
}

func aurralAnswers(queue string) map[string]string {
	return map[string]string{
		"/api/library?kind=artists&pageSize=1&compact=true":               "library-artists.json",
		"/api/library?kind=albums&pageSize=1&compact=true":                "library-albums.json",
		"/api/library?kind=tracks&pageSize=1&compact=true":                "library-tracks.json",
		"/api/library?kind=albums&status=missing&pageSize=1&compact=true": "library-albums-missing.json",
		"/api/requests/page?view=queue&status=review&limit=1":             queue,
	}
}

// bazarrUnauthorized is Bazarr's answer to a wrong or missing key, as recorded.
const bazarrUnauthorized = `{"message":"The server could not verify that you are authorized to access the URL requested. You either supplied the wrong credentials (e.g. a bad password), or your browser doesn't understand how to supply the credentials required."}`

// New answers like the apps, from the answers under dir (internal/widgets/testdata). The first
// segment of a path names an app and its variant. Each app refuses a request without key as the
// real one does; AdGuard Home, Alertmanager and Backrest take no credentials, as with their own
// login off.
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
	mux.HandleFunc("GET /qbittorrent/api/v2/", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+key {
			w.Header().Set("Content-Type", "text/plain; charset=UTF-8") // as qBittorrent: 403, in plain text
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte("Forbidden"))
			return
		}
		file, ok := qbittorrentFiles[strings.TrimPrefix(r.URL.RequestURI(), "/qbittorrent")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		serveFile(w, filepath.Join(dir, "qbittorrent", file))
	})
	for variant, files := range aurralFiles {
		mux.HandleFunc("GET /"+variant+"/api/", func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Api-Key") != key {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":"Unauthorized","code":"AUTH_REQUIRED","message":"Authentication required"}`))
				return
			}
			file, ok := files[strings.TrimPrefix(r.URL.RequestURI(), "/"+variant)]
			if !ok {
				http.NotFound(w, r)
				return
			}
			serveFile(w, filepath.Join(dir, "aurral", file))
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
	for variant, files := range sureFiles {
		mux.HandleFunc("GET /"+variant+"/api/v1/", func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Api-Key") != key {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.WriteHeader(http.StatusUnauthorized)
				body, _ := os.ReadFile(filepath.Join(dir, "sure", "401.json"))
				_, _ = w.Write(body)
				return
			}
			file, ok := files[r.URL.Path[len(variant)+1:]]
			if !ok {
				http.NotFound(w, r)
				return
			}
			serveFile(w, filepath.Join(dir, "sure", file))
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

// serveGroupsMovedToNow moves the recorded last-backup times by as long as has passed since the
// recording, so the example's tile does not turn overdue a day after it.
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

var backrestFiles = map[string]string{
	"backrest":      "summary-dashboard.json",
	"backrest-busy": "summary-dashboard-busy.json",
}

var jellyfinFiles = map[string]string{
	"/Sessions":     "sessions.json",
	"/Items/Counts": "items-counts.json",
}

// backrestRecorded is when the Backrest answers in the test data were recorded.
var backrestRecorded = time.UnixMilli(1797120600000)

// serveBackrestMovedToNow moves the plans' recent backups as serveGroupsMovedToNow does. The days
// Backrest marks overdue stay as recorded: the last one is today.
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

func serveFile(w http.ResponseWriter, path string) {
	body, err := os.ReadFile(path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body)
}
