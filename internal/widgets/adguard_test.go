package widgets

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/tomczykhubert/porch/internal/config"
)

// fakeAdGuard answers /control/stats with body; with user set it also wants that basic auth.
func fakeAdGuard(t *testing.T, body, user, pass string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if (user == "" && r.Header.Get("Authorization") != "") || (user != "" && (!ok || u != user || p != pass)) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/control/stats" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func adguardAt(t *testing.T, url string) Widget {
	t.Helper()
	w, ok := New(config.Widget{Type: "adguard", AdGuard: &config.AdGuardWidget{Type: "adguard", URL: config.URL(url)}})
	if !ok {
		t.Fatal("adguard is not a known widget")
	}
	return w
}

func recorded(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/adguard/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestAdGuardFetch(t *testing.T) {
	for _, tc := range []struct {
		name              string
		body              string
		user, pass        string // what the fake wants, and the widget sends
		queries           float64
		label, labelArg   string
		blocked, avgMilli float64
	}{
		{"the recording, no credentials", recorded(t, "stats.json"), "", "", 283660, "widget.adguard.queries_hours", "24", 2.43, 4.358},
		{"with credentials", recorded(t, "stats.json"), "admin", "pa55", 283660, "widget.adguard.queries_hours", "24", 2.43, 4.358},
		{"a 7-day period", recorded(t, "stats-7-days.json"), "", "", 283660, "widget.adguard.queries_days", "7", 2.43, 4.358},
		{"no queries yet: 0% blocked, not NaN", `{"time_units":"hours","dns_queries":[],"num_dns_queries":0,"num_blocked_filtering":0,"avg_processing_time":0}`,
			"", "", 0, "widget.adguard.queries_hours", "0", 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := fakeAdGuard(t, tc.body, tc.user, tc.pass)
			got, err := adguardAt(t, srv.URL).Fetch(context.Background(), testClient(), map[string]string{"username": tc.user, "password": tc.pass})
			if err != nil || len(got) != 3 {
				t.Fatalf("got %+v, %v", got, err)
			}
			queries, blocked, avg := got[0], got[1], got[2]
			if queries.Value != tc.queries || queries.Unit != Count || queries.Label != tc.label || queries.LabelArg != tc.labelArg {
				t.Errorf("queries: %+v", queries)
			}
			if math.Round(blocked.Value*100)/100 != tc.blocked || blocked.Unit != Percent || !blocked.Bar || blocked.Warn || blocked.Label != "widget.adguard.blocked" {
				t.Errorf("blocked: %+v", blocked)
			}
			if math.Round(avg.Value*1000)/1000 != tc.avgMilli || avg.Unit != Ms || avg.Bar || avg.Label != "widget.adguard.time" {
				t.Errorf("time: %+v", avg)
			}
		})
	}
}

func TestAdGuardFetchErrors(t *testing.T) {
	for _, tc := range []struct{ name, body, user, pass, sendPass string }{
		{"a wrong password", recorded(t, "stats.json"), "admin", "pa55", "wr0ng-pa55"},
		{"a login page answered 200 (behind an SSO proxy)", "<html>login</html>", "", "", ""},
		{"an unknown period", `{"time_units":"weeks","dns_queries":[],"num_dns_queries":1,"num_blocked_filtering":0,"avg_processing_time":0}`, "", "", ""},
		{"an empty answer", `{}`, "", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := fakeAdGuard(t, tc.body, tc.user, tc.pass)
			got, err := adguardAt(t, srv.URL).Fetch(context.Background(), testClient(), map[string]string{"username": tc.user, "password": tc.sendPass})
			if err == nil {
				t.Fatalf("got %+v, want an error", got)
			}
			if tc.sendPass != "" && strings.Contains(err.Error(), tc.sendPass) {
				t.Errorf("error %q contains the password", err)
			}
		})
	}
}

func TestAdGuardPlaceholder(t *testing.T) {
	p := adguardAt(t, "http://adguard").Placeholder()
	if len(p) != 3 || p[0].Label != "widget.adguard.queries_hours" || !p[1].Bar || p[2].Unit != Ms {
		t.Errorf("placeholder: %+v", p)
	}
}

func testClient() *http.Client {
	return &http.Client{Timeout: Timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}
