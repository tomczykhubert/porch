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
