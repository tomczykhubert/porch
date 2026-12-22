package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestFakeImmich(t *testing.T) {
	srv := httptest.NewServer(New("../../internal/widgets/testdata", "test-key"))
	t.Cleanup(srv.Close)
	for _, tc := range []struct {
		name, path, key string
		status          int
		disk            float64 // diskUsagePercentage, when the answer is the storage
	}{
		{"the recorded statistics", "/ok/api/server/statistics", "test-key", 200, 0},
		{"the recorded storage", "/ok/api/server/storage", "test-key", 200, 12.05},
		{"a full disk", "/full/api/server/storage", "test-key", 200, 96.1},
		{"an app that fails", "/down/api/server/statistics", "test-key", 500, 0},
		{"a wrong key", "/ok/api/server/statistics", "wrong", 401, 0},
		{"an unknown path", "/ok/api/other", "test-key", 404, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, _ := http.NewRequest("GET", srv.URL+tc.path, nil)
			req.Header.Set("x-api-key", tc.key)
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if res.StatusCode != tc.status {
				t.Fatalf("status %d, want %d", res.StatusCode, tc.status)
			}
			if tc.disk != 0 {
				var body struct{ DiskUsagePercentage float64 }
				if err := json.NewDecoder(res.Body).Decode(&body); err != nil || body.DiskUsagePercentage != tc.disk {
					t.Errorf("disk %v (%v), want %v", body.DiskUsagePercentage, err, tc.disk)
				}
			}
		})
	}
}

func TestFakeProxmox(t *testing.T) {
	srv := httptest.NewServer(New("../../internal/widgets/testdata", "test-key"))
	t.Cleanup(srv.Close)
	for _, tc := range []struct {
		name, auth string
		status     int
	}{
		{"the recorded cluster", "PVEAPIToken=porch@pve!dev=test-key", 200},
		{"a wrong token secret", "PVEAPIToken=porch@pve!dev=wrong", 401},
		{"no token", "", 401},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, _ := http.NewRequest("GET", srv.URL+"/pve/api2/json/cluster/resources", nil)
			req.Header.Set("Authorization", tc.auth)
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			var body struct{ Data []map[string]any }
			_ = json.NewDecoder(res.Body).Decode(&body)
			if res.StatusCode != tc.status || (tc.status == 200 && len(body.Data) == 0) {
				t.Errorf("status %d with %d resources, want %d", res.StatusCode, len(body.Data), tc.status)
			}
		})
	}
}

func TestFakeSeerr(t *testing.T) {
	srv := httptest.NewServer(New("../../internal/widgets/testdata", "test-key"))
	t.Cleanup(srv.Close)
	for _, tc := range []struct {
		name, path, key string
		status          int
		count, want     string // a count in the answer and its value, when it is 200
	}{
		{"the recorded request counts", "/seerr/api/v1/request/count", "test-key", 200, "completed", "21"},
		{"the recorded issue counts", "/seerr/api/v1/issue/count", "test-key", 200, "open", "0"},
		{"pending requests", "/seerr-busy/api/v1/request/count", "test-key", 200, "pending", "2"},
		{"an open issue", "/seerr-busy/api/v1/issue/count", "test-key", 200, "open", "1"},
		{"no completed count, as Overseerr", "/seerr-old/api/v1/request/count", "test-key", 200, "completed", ""},
		{"a wrong key, refused as Seerr does", "/seerr/api/v1/request/count", "wrong", 403, "", ""},
		{"an unknown path", "/seerr/api/v1/status", "test-key", 404, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, _ := http.NewRequest("GET", srv.URL+tc.path, nil)
			req.Header.Set("X-Api-Key", tc.key)
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if res.StatusCode != tc.status {
				t.Fatalf("status %d, want %d", res.StatusCode, tc.status)
			}
			if tc.count != "" {
				var body map[string]json.Number
				if err := json.NewDecoder(res.Body).Decode(&body); err != nil || body[tc.count].String() != tc.want {
					t.Errorf("%s %v (%v), want %s", tc.count, body[tc.count], err, tc.want)
				}
			}
		})
	}
}

func TestFakeBazarr(t *testing.T) {
	srv := httptest.NewServer(New("../../internal/widgets/testdata", "test-key"))
	t.Cleanup(srv.Close)
	for _, tc := range []struct {
		name, path, key string
		status          int
		figure          string  // a number in the answer, when it is 200
		want            float64 // and its value
	}{
		{"the recorded badges", "/bazarr/api/badges", "test-key", 200, "episodes", 145},
		{"a busy Bazarr's health issues", "/bazarr-busy/api/badges", "test-key", 200, "status", 1},
		{"the wanted episodes, with the query the widget sends", "/bazarr/api/episodes/wanted?length=1", "test-key", 200, "total", 144},
		{"a busy Bazarr's wanted movies", "/bazarr-busy/api/movies/wanted?length=1", "test-key", 200, "total", 7},
		{"a wrong key, refused as Bazarr does", "/bazarr/api/badges", "wrong", 401, "", 0},
		{"an unknown path", "/bazarr/api/system/status", "test-key", 404, "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, _ := http.NewRequest("GET", srv.URL+tc.path, nil)
			req.Header.Set("X-API-KEY", tc.key)
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if res.StatusCode != tc.status {
				t.Fatalf("status %d, want %d", res.StatusCode, tc.status)
			}
			if tc.status == 401 && res.Header.Get("Content-Type") != "application/json" {
				t.Errorf("a refused request got %q, want JSON as Bazarr answers", res.Header.Get("Content-Type"))
			}
			if tc.figure != "" {
				var body map[string]any
				if err := json.NewDecoder(res.Body).Decode(&body); err != nil || body[tc.figure] != tc.want {
					t.Errorf("%s %v (%v), want %v", tc.figure, body[tc.figure], err, tc.want)
				}
			}
		})
	}
}

func TestFakeCleanuparr(t *testing.T) {
	srv := httptest.NewServer(New("../../internal/widgets/testdata", "test-key"))
	t.Cleanup(srv.Close)
	for _, tc := range []struct {
		name, path, key, authorization string
		status                         int
	}{
		{"the stats, with the query the widget sends", "/cleanuparr/api/v2/stats?hours=168", "test-key", "", 200},
		{"a window that is not an integer, refused as Cleanuparr does", "/cleanuparr/api/v2/stats?hours=abc", "test-key", "", 400},
		{"a wrong key, refused with no body", "/cleanuparr/api/v2/stats?hours=168", "wrong", "", 401},
		{"an empty key, refused too", "/cleanuparr/api/v2/stats?hours=168", "empty", "", 401},
		{"an Authorization header without the key", "/cleanuparr/api/v2/stats?hours=168", "", "Bearer x", 401},
		{"an Authorization header beside the right key: the key wins", "/cleanuparr/api/v2/stats?hours=168", "test-key", "Bearer x", 200},
		{"an unknown path", "/cleanuparr/api/status", "test-key", "", 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, _ := http.NewRequest("GET", srv.URL+tc.path, nil)
			switch tc.key {
			case "":
			case "empty":
				req.Header.Set("X-Api-Key", "")
			default:
				req.Header.Set("X-Api-Key", tc.key)
			}
			if tc.authorization != "" {
				req.Header.Set("Authorization", tc.authorization)
			}
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if res.StatusCode != tc.status {
				t.Fatalf("status %d, want %d", res.StatusCode, tc.status)
			}
			if tc.status == 200 {
				var body struct{ Removals struct{ Total float64 } }
				if err := json.NewDecoder(res.Body).Decode(&body); err != nil || body.Removals.Total != 14 {
					t.Errorf("removals.total %v (%v), want 14", body.Removals.Total, err)
				}
			}
			if tc.status == 401 && res.Header.Get("Content-Type") != "" {
				t.Errorf("a refused request got Content-Type %q, want none as Cleanuparr answers", res.Header.Get("Content-Type"))
			}
		})
	}
}

func TestFakeQBittorrent(t *testing.T) {
	srv := httptest.NewServer(New("../../internal/widgets/testdata", "test-key"))
	t.Cleanup(srv.Close)
	for _, tc := range []struct {
		name, path, authorization string
		status                    int
		want                      float64 // the download speed, or the number of torrents, when it is 200
	}{
		{"the speeds, while downloading", "/qbittorrent/api/v2/transfer/info", "Bearer test-key", 200, 5_400_000},
		{"the unfinished torrents", "/qbittorrent/api/v2/torrents/info?filter=downloading", "Bearer test-key", 200, 5},
		{"no torrent in error", "/qbittorrent/api/v2/torrents/info?filter=errored", "Bearer test-key", 200, 0},
		{"every torrent, which the widget never asks", "/qbittorrent/api/v2/torrents/info", "Bearer test-key", 404, 0},
		{"a filter the widget doesn't ask", "/qbittorrent/api/v2/torrents/info?filter=seeding", "Bearer test-key", 404, 0},
		{"a wrong key, refused as qBittorrent does", "/qbittorrent/api/v2/transfer/info", "Bearer wrong", 403, 0},
		{"the key without its scheme", "/qbittorrent/api/v2/transfer/info", "test-key", 403, 0},
		{"no key", "/qbittorrent/api/v2/transfer/info", "", 403, 0},
		{"an unknown path", "/qbittorrent/api/v2/app/version", "Bearer test-key", 404, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, _ := http.NewRequest("GET", srv.URL+tc.path, nil)
			req.Header.Set("Authorization", tc.authorization)
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if res.StatusCode != tc.status {
				t.Fatalf("status %d, want %d", res.StatusCode, tc.status)
			}
			body, _ := io.ReadAll(res.Body)
			if tc.status == 403 && (string(body) != "Forbidden" || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/plain")) {
				t.Errorf("a refused request got %q (%s), want Forbidden as plain text", body, res.Header.Get("Content-Type"))
			}
			if tc.status == 200 {
				if got := qbittorrentFigure(t, body); got != tc.want {
					t.Errorf("got %v, want %v", got, tc.want)
				}
			}
		})
	}
}

// qbittorrentFigure reads dl_info_speed of the transfer info, or the length of a torrent list.
func qbittorrentFigure(t *testing.T, body []byte) float64 {
	t.Helper()
	var answer any
	if err := json.Unmarshal(body, &answer); err != nil {
		t.Fatal(err)
	}
	if list, ok := answer.([]any); ok {
		return float64(len(list))
	}
	speed, _ := answer.(map[string]any)["dl_info_speed"].(float64)
	return speed
}

func TestFakeAurral(t *testing.T) {
	srv := httptest.NewServer(New("../../internal/widgets/testdata", "test-key"))
	t.Cleanup(srv.Close)
	const queue = "/api/requests/page?view=queue&status=review&limit=1"
	for _, tc := range []struct {
		name, path, key string
		status          int
		want            float64 // "total", or "matching" for a queue, when it is 200
	}{
		{"the artists", "/aurral/api/library?kind=artists&pageSize=1&compact=true", "test-key", 200, 35},
		{"the albums that miss a track", "/aurral/api/library?kind=albums&status=missing&pageSize=1&compact=true", "test-key", 200, 29},
		{"nothing to review", "/aurral" + queue, "test-key", 200, 0},
		{"two downloads to review", "/aurral-busy" + queue, "test-key", 200, 2},
		{"the queue without a status, which Aurral would count whole", "/aurral/api/requests/page?view=queue&limit=1", "test-key", 404, 0},
		{"a status Aurral doesn't know", "/aurral/api/library?kind=albums&status=missng&pageSize=1&compact=true", "test-key", 404, 0},
		{"a wrong key, refused as Aurral does", "/aurral/api/library?kind=artists&pageSize=1&compact=true", "wrong", 401, 0},
		{"no key", "/aurral" + queue, "", 401, 0},
		{"an unknown path", "/aurral/api/health", "test-key", 404, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, _ := http.NewRequest("GET", srv.URL+tc.path, nil)
			req.Header.Set("X-Api-Key", tc.key)
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if res.StatusCode != tc.status {
				t.Fatalf("status %d, want %d", res.StatusCode, tc.status)
			}
			if tc.status != 200 {
				return
			}
			var page map[string]any
			body, _ := io.ReadAll(res.Body)
			if err := json.Unmarshal(body, &page); err != nil {
				t.Fatal(err)
			}
			key := "total"
			if strings.Contains(tc.path, "view=queue") {
				key = "matching"
			}
			if got, _ := page[key].(float64); got != tc.want {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestFakeServarr(t *testing.T) {
	srv := httptest.NewServer(New("../../internal/widgets/testdata", "test-key"))
	t.Cleanup(srv.Close)
	for _, tc := range []struct {
		name, path, key string
		status          int
		want            string // the answer's total (or its number of entries, for a list), when it is 200
	}{
		{"Sonarr's recorded queue", "/sonarr/api/v3/queue/status?x=1", "test-key", 200, "0"},
		{"Radarr's recorded missing movies", "/radarr/api/v3/wanted/missing?pageSize=1", "test-key", 200, "3"},
		{"Sonarr's recorded health", "/sonarr/api/v3/health", "test-key", 200, "0"},
		{"a busy Sonarr's missing episodes", "/sonarr-busy/api/v3/wanted/missing?pageSize=1", "test-key", 200, "12"},
		{"a busy Sonarr's cutoff list", "/sonarr-busy/api/v3/wanted/cutoff?pageSize=1", "test-key", 200, "5"},
		{"a busy Radarr's health issues", "/radarr-busy/api/v3/health", "test-key", 200, "2"},
		{"a busy Radarr's queue", "/radarr-busy/api/v3/queue/status", "test-key", 200, "3"},
		{"a wrong key, refused as both apps do", "/sonarr/api/v3/queue/status", "wrong", 401, ""},
		{"an unknown path", "/radarr/api/v3/system/status", "test-key", 404, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, _ := http.NewRequest("GET", srv.URL+tc.path, nil)
			req.Header.Set("X-Api-Key", tc.key)
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if res.StatusCode != tc.status {
				t.Fatalf("status %d, want %d", res.StatusCode, tc.status)
			}
			body, _ := io.ReadAll(res.Body)
			if tc.status == 401 && (len(body) != 0 || res.Header.Get("Content-Type") != "") {
				t.Errorf("a refused request got %q (%s), want an empty answer", body, res.Header.Get("Content-Type"))
			}
			if tc.want != "" && servarrTotal(t, body) != tc.want {
				t.Errorf("total %s, want %s", servarrTotal(t, body), tc.want)
			}
		})
	}
}

// servarrTotal reads totalCount of the queue, totalRecords of a wanted list, or the length of the
// health list.
func servarrTotal(t *testing.T, body []byte) string {
	t.Helper()
	var answer any
	if err := json.Unmarshal(body, &answer); err != nil {
		t.Fatal(err)
	}
	if list, ok := answer.([]any); ok {
		return strconv.Itoa(len(list))
	}
	object, _ := answer.(map[string]any)
	for _, key := range []string{"totalRecords", "totalCount"} {
		if n, ok := object[key].(float64); ok {
			return strconv.Itoa(int(n))
		}
	}
	return ""
}

func TestFakePaperless(t *testing.T) {
	srv := httptest.NewServer(New("../../internal/widgets/testdata", "test-key"))
	t.Cleanup(srv.Close)
	for _, tc := range []struct {
		name, path, authorization string
		status                    int
		wantDocuments             float64 // documents_total of a 200 answer
	}{
		{"the recorded statistics", "/paperless/api/statistics/", "Token test-key", 200, 100},
		{"a wrong token, refused as Paperless-ngx does", "/paperless/api/statistics/", "Token wrong", 401, 0},
		{"the key without Token", "/paperless/api/statistics/", "test-key", 401, 0},
		{"an unknown path", "/paperless/api/documents/", "Token test-key", 404, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, _ := http.NewRequest("GET", srv.URL+tc.path, nil)
			req.Header.Set("Authorization", tc.authorization)
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if res.StatusCode != tc.status {
				t.Fatalf("status %d, want %d", res.StatusCode, tc.status)
			}
			if tc.status == 401 {
				body, _ := io.ReadAll(res.Body)
				if string(body) != `{"detail":"Invalid token."}` || res.Header.Get("WWW-Authenticate") != "Token" {
					t.Errorf("a refused request got %q with WWW-Authenticate %q", body, res.Header.Get("WWW-Authenticate"))
				}
			}
			if tc.status == 200 {
				var body map[string]any
				if err := json.NewDecoder(res.Body).Decode(&body); err != nil || body["documents_total"] != tc.wantDocuments {
					t.Errorf("documents_total %v (%v), want %v", body["documents_total"], err, tc.wantDocuments)
				}
			}
		})
	}
}

func TestFakeSparkyFitness(t *testing.T) {
	srv := httptest.NewServer(New("../../internal/widgets/testdata", "test-key"))
	t.Cleanup(srv.Close)
	for _, tc := range []struct {
		name, path, key string
		status          int
		wantEaten       float64 // of a 200 answer
		wantBody        string  // of an error
	}{
		{"a day with food", "/sparkyfitness/api/dashboard/stats", "test-key", 200, 1240, ""},
		{"a day with nothing logged", "/sparkyfitness-empty/api/dashboard/stats", "test-key", 200, 0, ""},
		{"a day past the goal", "/sparkyfitness-over/api/dashboard/stats", "test-key", 200, 2400, ""},
		{"no key, refused with the recorded body", "/sparkyfitness/api/dashboard/stats", "", 401, 0, `{"error":"Authentication required."}`},
		{"a wrong key", "/sparkyfitness/api/dashboard/stats", "wrong", 401, 0, `{"error":"Authentication required."}`},
		{"any query, as a date SparkyFitness cannot read", "/sparkyfitness/api/dashboard/stats?date=2020-01-01", "test-key", 500, 0, `{"error":"Internal Server Error"}`},
		{"an unknown path", "/sparkyfitness/api/daily-summary", "test-key", 404, 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, _ := http.NewRequest("GET", srv.URL+tc.path, nil)
			if tc.key != "" {
				req.Header.Set("X-Api-Key", tc.key)
			}
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if res.StatusCode != tc.status {
				t.Fatalf("status %d, want %d", res.StatusCode, tc.status)
			}
			body, _ := io.ReadAll(res.Body)
			if tc.wantBody != "" && strings.TrimSpace(string(body)) != tc.wantBody {
				t.Errorf("body %q, want %q", body, tc.wantBody)
			}
			if tc.status == 200 {
				var stats map[string]any
				if err := json.Unmarshal(body, &stats); err != nil || stats["eaten"] != tc.wantEaten {
					t.Errorf("eaten %v (%v), want %v", stats["eaten"], err, tc.wantEaten)
				}
			}
		})
	}
}

func TestFakeSure(t *testing.T) {
	srv := httptest.NewServer(New("../../internal/widgets/testdata", "test-key"))
	t.Cleanup(srv.Close)
	const household = "/api/v1/budgets/0b5e2f7c-8d1a-4c3e-9f60-2a7b4d9e1c35"
	for _, tc := range []struct {
		name, path, key string
		status          int
		wantSpent       float64 // actual_spending_cents of the household budget
	}{
		{"the budgets", "/sure/api/v1/budgets?per_page=100", "test-key", 200, 0},
		{"the household budget, under its amount", "/sure" + household, "test-key", 200, 265030},
		{"the household budget, past its amount", "/sure-over" + household, "test-key", 200, 431245},
		{"the balance sheet", "/sure/api/v1/balance_sheet", "test-key", 200, 0},
		{"member-1's own budget, which the widget never reads", "/sure/api/v1/budgets/9a3f6e28-1c4b-4d7a-b5e3-7f2c8a1d6b90", "test-key", 404, 0},
		{"no key, refused as Sure does", "/sure/api/v1/budgets", "", 401, 0},
		{"a wrong key", "/sure/api/v1/balance_sheet", "wrong", 401, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, _ := http.NewRequest("GET", srv.URL+tc.path, nil)
			if tc.key != "" {
				req.Header.Set("X-Api-Key", tc.key)
			}
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if res.StatusCode != tc.status {
				t.Fatalf("status %d, want %d", res.StatusCode, tc.status)
			}
			var body map[string]any
			if tc.status != 404 {
				if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
					t.Fatal(err)
				}
			}
			if tc.status == 401 && body["error"] != "unauthorized" {
				t.Errorf("a refused request got %v", body)
			}
			if tc.wantSpent != 0 && body["actual_spending_cents"] != tc.wantSpent {
				t.Errorf("actual_spending_cents %v, want %v", body["actual_spending_cents"], tc.wantSpent)
			}
		})
	}
}

func TestFakeAdGuard(t *testing.T) {
	srv := httptest.NewServer(New("../../internal/widgets/testdata", "test-key"))
	t.Cleanup(srv.Close)
	res, err := http.Get(srv.URL + "/adguard/control/stats") // no credentials: AdGuard behind SSO
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var body struct {
		NumDNSQueries float64 `json:"num_dns_queries"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil || res.StatusCode != 200 || body.NumDNSQueries != 283660 {
		t.Errorf("status %d, queries %v, %v", res.StatusCode, body.NumDNSQueries, err)
	}
}

func TestFakeAlertmanager(t *testing.T) {
	srv := httptest.NewServer(New("../../internal/widgets/testdata", "test-key"))
	t.Cleanup(srv.Close)
	for _, tc := range []struct {
		name, path string
		status     int
		alerts     int
	}{
		{"every alert, as recorded", "/alertmanager/api/v2/alerts", 200, 5},
		{"with a filter, the recorded answer to it", "/alertmanager/api/v2/alerts?filter=" + url.QueryEscape(`severity!="none"`), 200, 3},
		{"the status, never served", "/alertmanager/api/v2/status", 404, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := http.Get(srv.URL + tc.path) // no credentials: Alertmanager's default
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			var alerts []any
			if res.StatusCode == 200 {
				err = json.NewDecoder(res.Body).Decode(&alerts)
			}
			if err != nil || res.StatusCode != tc.status || len(alerts) != tc.alerts {
				t.Errorf("status %d with %d alerts (%v), want %d with %d", res.StatusCode, len(alerts), err, tc.status, tc.alerts)
			}
		})
	}
}

func TestFakeAdGuardStatsConfig(t *testing.T) {
	srv := httptest.NewServer(New("../../internal/widgets/testdata", "test-key"))
	t.Cleanup(srv.Close)
	res, err := http.Get(srv.URL + "/adguard/control/stats/config")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var body struct {
		Interval int64 `json:"interval"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil || res.StatusCode != 200 || body.Interval != 86400000 {
		t.Errorf("status %d, interval %v, %v", res.StatusCode, body.Interval, err)
	}
}

func TestFakePBS(t *testing.T) {
	srv := httptest.NewServer(New("../../internal/widgets/testdata", "test-key"))
	t.Cleanup(srv.Close)
	const token = "PBSAPIToken=porch@pbs!dev:test-key"
	for _, tc := range []struct {
		name, path, auth string
		status           int
		items            int
	}{
		{"the recorded groups", "/pbs/api2/json/admin/datastore/local/groups", token, 200, 7},
		{"the usage of every store", "/pbs/api2/json/status/datastore-usage", token, 200, 2},
		{"the tasks, whatever the query", "/pbs/api2/json/nodes/localhost/tasks?since=1&errors=1&limit=500", token, 200, 21},
		{"busy: the failed tasks", "/pbs-busy/api2/json/nodes/localhost/tasks", token, 200, 16},
		{"a wrong token secret", "/pbs/api2/json/status/datastore-usage", "PBSAPIToken=porch@pbs!dev:wrong", 401, 0},
		{"Proxmox VE's header", "/pbs/api2/json/status/datastore-usage", "PVEAPIToken=porch@pbs!dev=test-key", 401, 0},
		{"another datastore", "/pbs/api2/json/admin/datastore/offsite/groups", token, 404, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, _ := http.NewRequest("GET", srv.URL+tc.path, nil)
			req.Header.Set("Authorization", tc.auth)
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			var body struct{ Data []any }
			if res.StatusCode == 200 {
				err = json.NewDecoder(res.Body).Decode(&body)
			}
			if err != nil || res.StatusCode != tc.status || len(body.Data) != tc.items {
				t.Errorf("status %d with %d items (%v), want %d with %d", res.StatusCode, len(body.Data), err, tc.status, tc.items)
			}
			if res.StatusCode == 401 && res.Header.Get("Content-Type") != "" {
				t.Errorf("a 401 with the Content-Type %q, want none, as PBS", res.Header.Get("Content-Type"))
			}
		})
	}
}

// Otherwise the example's tile would turn overdue a day after the recording.
func TestFakePBSMovesTheBackupsToNow(t *testing.T) {
	srv := httptest.NewServer(New("../../internal/widgets/testdata", "test-key"))
	t.Cleanup(srv.Close)
	req, _ := http.NewRequest("GET", srv.URL+"/pbs/api2/json/admin/datastore/local/groups", nil)
	req.Header.Set("Authorization", "PBSAPIToken=porch@pbs!dev:test-key")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var body struct {
		Data []struct {
			LastBackup int64 `json:"last-backup"`
		}
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	newest := int64(0)
	for _, g := range body.Data {
		newest = max(newest, g.LastBackup)
	}
	// The newest recorded backup was 515 s old when recorded.
	if age := time.Now().Unix() - newest; age < 510 || age > 520 {
		t.Errorf("the newest backup is %d s old, want 515", age)
	}
}

func TestFakeBackrest(t *testing.T) {
	srv := httptest.NewServer(New("../../internal/widgets/testdata", "test-key"))
	t.Cleanup(srv.Close)
	for _, tc := range []struct {
		name, method, path string
		status             int
		plans              int
		firstStatus        string // of plan-1's newest backup
	}{
		{"as recorded", "POST", "/backrest/v1.Backrest/GetSummaryDashboard", 200, 2, "STATUS_SUCCESS"},
		{"busy: plan-1's newest backup failed", "POST", "/backrest-busy/v1.Backrest/GetSummaryDashboard", 200, 2, "STATUS_ERROR"},
		{"a GET, which Connect refuses here", "GET", "/backrest/v1.Backrest/GetSummaryDashboard", 405, 0, ""},
		{"another RPC", "POST", "/backrest/v1.Backrest/GetConfig", 404, 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := http.DefaultClient.Do(mustRequest(t, tc.method, srv.URL+tc.path, "{}"))
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			var body struct {
				PlanSummaries []struct {
					RecentBackups struct{ Status []string }
				}
			}
			if res.StatusCode == 200 {
				err = json.NewDecoder(res.Body).Decode(&body)
			}
			first := ""
			if len(body.PlanSummaries) > 0 {
				first = body.PlanSummaries[0].RecentBackups.Status[0]
			}
			if err != nil || res.StatusCode != tc.status || len(body.PlanSummaries) != tc.plans || first != tc.firstStatus {
				t.Errorf("status %d with %d plans, the first's newest backup %q (%v); want %d with %d, %q",
					res.StatusCode, len(body.PlanSummaries), first, err, tc.status, tc.plans, tc.firstStatus)
			}
		})
	}
}

// plan-1's newest backup began 21 h 40 min before the recording.
func TestFakeBackrestMovesTheBackupsToNow(t *testing.T) {
	srv := httptest.NewServer(New("../../internal/widgets/testdata", "test-key"))
	t.Cleanup(srv.Close)
	res, err := http.DefaultClient.Do(mustRequest(t, "POST", srv.URL+"/backrest/v1.Backrest/GetSummaryDashboard", "{}"))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var body struct {
		PlanSummaries []struct {
			RecentBackups struct {
				TimestampMs []string
			}
		}
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil || len(body.PlanSummaries) == 0 {
		t.Fatalf("%+v, %v", body, err)
	}
	newest, _ := strconv.ParseInt(body.PlanSummaries[0].RecentBackups.TimestampMs[0], 10, 64)
	const want = 21*time.Hour + 40*time.Minute
	if age := time.Since(time.UnixMilli(newest)); age < want-5*time.Second || age > want+5*time.Second {
		t.Errorf("the newest backup is %v old, want %v", age, want)
	}
}

func TestFakeJellyfin(t *testing.T) {
	srv := httptest.NewServer(New("../../internal/widgets/testdata", "test-key"))
	t.Cleanup(srv.Close)
	const key = `MediaBrowser Token="test-key"`
	for _, tc := range []struct {
		name, path, authorization string
		status                    int
	}{
		{"the sessions", "/jellyfin/Sessions", key, 200},
		{"the library counts", "/jellyfin/Items/Counts", key, 200},
		{"a wrong key, refused as Jellyfin does", "/jellyfin/Sessions", `MediaBrowser Token="wrong"`, 401},
		{"the key in a legacy scheme", "/jellyfin/Items/Counts", `Emby Token="test-key"`, 401},
		{"an unknown path", "/jellyfin/System/Info/Public", key, 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, _ := http.NewRequest("GET", srv.URL+tc.path, nil)
			req.Header.Set("Authorization", tc.authorization)
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			body, _ := io.ReadAll(res.Body)
			if res.StatusCode != tc.status {
				t.Fatalf("status %d, want %d", res.StatusCode, tc.status)
			}
			if tc.status == 401 && (len(body) != 0 || res.Header.Get("Content-Type") != "") {
				t.Errorf("a refused request got %q as %q, want no body", body, res.Header.Get("Content-Type"))
			}
			if tc.status == 200 && !json.Valid(body) {
				t.Errorf("the answer is not JSON: %.80q", body)
			}
		})
	}
}

// mustRequest is a request with body, as Connect takes it: JSON.
func mustRequest(t *testing.T, method, url, body string) *http.Request {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	return req
}
