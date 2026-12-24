package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestFakeNtfy(t *testing.T) {
	srv := httptest.NewServer(NewNtfy("../../internal/notifications/testdata", "test-key"))
	t.Cleanup(srv.Close)
	for _, tc := range []struct {
		name, path, token string
		status, lines     int
	}{
		{"everything ntfy keeps of one topic", "/ntfy/home/json?poll=1&since=all", "", 200, 8},
		{"two topics", "/ntfy/home,backups/json?poll=1&since=all", "", 200, 11},
		{"since an hour ago", fmt.Sprintf("/ntfy/home,backups/json?poll=1&since=%d", time.Now().Add(-time.Hour).Unix()), "", 200, 1},
		{"a topic with nothing", "/ntfy/other/json?poll=1&since=all", "", 200, 0},
		{"the protected topic with the token", "/ntfy/servers/json?poll=1&since=all", "test-key", 200, 2},
		{"a wrong token", "/ntfy/home/json?poll=1&since=all", "wrong", 401, 1},
		{"the protected topic without it", "/ntfy/home,servers/json?poll=1&since=all", "", 403, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, _ := http.NewRequest("GET", srv.URL+tc.path, nil)
			if tc.token != "" {
				req.Header.Set("Authorization", "Bearer "+tc.token)
			}
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			lines := 0
			for d := json.NewDecoder(res.Body); d.More(); lines++ {
				var m struct{ Time, Expires int64 }
				if err := d.Decode(&m); err != nil {
					t.Fatal(err)
				}
				if now := time.Now().Unix(); m.Time > now || (m.Expires != 0 && m.Expires < now) {
					t.Errorf("a message from %d that expires at %d, now %d", m.Time, m.Expires, now)
				}
			}
			if res.StatusCode != tc.status || lines != tc.lines {
				t.Errorf("status %d with %d lines, want %d with %d", res.StatusCode, lines, tc.status, tc.lines)
			}
		})
	}
}
