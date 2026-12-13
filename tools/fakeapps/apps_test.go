package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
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
