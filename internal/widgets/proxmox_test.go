package widgets

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tomczykhubert/porch/internal/config"
)

const pveAuth = "PVEAPIToken=porch@pve!dash=s3cret"

var pveSecrets = map[string]string{"token_id": "porch@pve!dash", "token_secret": "s3cret"}

// fakeProxmox answers /api2/json/cluster/resources with body, after checking the token, or with
// handler when it is set.
func fakeProxmox(t *testing.T, body string, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	if handler == nil {
		handler = func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != pveAuth {
				w.WriteHeader(http.StatusUnauthorized) // Proxmox: no body, no Content-Type
				return
			}
			if r.URL.Path != "/api2/json/cluster/resources" {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write([]byte(body))
		}
	}
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return srv
}

func proxmoxAt(t *testing.T, url string) Widget {
	t.Helper()
	w, ok := New(config.Widget{Type: "proxmox", Proxmox: &config.ProxmoxWidget{Type: "proxmox", URL: config.URL(url)}})
	if !ok {
		t.Fatal("proxmox is not a known widget")
	}
	return w
}

func fetchProxmox(t *testing.T, url string, secrets map[string]string) ([]Field, error) {
	t.Helper()
	client := &http.Client{
		Timeout:       Timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return proxmoxAt(t, url).Fetch(context.Background(), client, secrets)
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func TestProxmoxFetch(t *testing.T) {
	for _, tc := range []struct {
		name          string
		file          string
		guests, total float64
		cpu, memory   float64
		memoryWarn    bool
	}{
		{"the recording", "cluster-resources.json", 9, 10, 10.14, 66.45, false},
		{"memory past 90% is marked", "cluster-resources-memory-full.json", 9, 10, 10.14, 95, true},
		{"an offline node's guests count; CPU and memory cover online nodes", "cluster-resources-offline-node.json", 9, 11, 10.14, 66.45, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body, err := os.ReadFile("testdata/proxmox/" + tc.file)
			if err != nil {
				t.Fatal(err)
			}
			got, err := fetchProxmox(t, fakeProxmox(t, string(body), nil).URL, pveSecrets)
			if err != nil || len(got) != 3 {
				t.Fatalf("got %+v, %v", got, err)
			}
			guests, cpu, memory := got[0], got[1], got[2]
			if guests.Label != "widget.proxmox.guests" || guests.Value != tc.guests || guests.Total != tc.total || guests.Unit != Count {
				t.Errorf("guests: %+v", guests)
			}
			if cpu.Label != "widget.proxmox.cpu" || round2(cpu.Value) != tc.cpu || cpu.Unit != Percent || !cpu.Bar || cpu.Warn {
				t.Errorf("cpu: %+v", cpu)
			}
			if memory.Label != "widget.proxmox.memory" || round2(memory.Value) != tc.memory || !memory.Bar ||
				memory.Warn != tc.memoryWarn || memory.WarnWords != "widget.proxmox.memory_warn" {
				t.Errorf("memory: %+v", memory)
			}
		})
	}
}

func TestProxmoxFetchErrors(t *testing.T) {
	var leaked atomic.Bool
	elsewhere := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			leaked.Store(true)
		}
	}))
	t.Cleanup(elsewhere.Close)

	for _, tc := range []struct {
		name    string
		url     string
		secrets map[string]string
	}{
		{"a wrong token: 401 with no body", fakeProxmox(t, `{"data":[]}`, nil).URL, map[string]string{"token_id": "x", "token_secret": "y"}},
		{"no resources at all", fakeProxmox(t, `{"data":[]}`, nil).URL, pveSecrets},
		{"a redirect (an address behind the proxy)", fakeProxmox(t, "", http.RedirectHandler(elsewhere.URL+"/login", http.StatusFound).ServeHTTP).URL, pveSecrets},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := fetchProxmox(t, tc.url, tc.secrets)
			if err == nil {
				t.Fatalf("got %+v, want an error", got)
			}
			if strings.Contains(err.Error(), "s3cret") {
				t.Errorf("error %q contains the token", err)
			}
			// Proxmox hides what a token may not read rather than refusing it: point at the role.
			if tc.name == "no resources at all" && !strings.Contains(err.Error(), "PVEAuditor") {
				t.Errorf("error %q does not point at the token's role", err)
			}
		})
	}
	if leaked.Load() {
		t.Error("the token reached the host the redirect pointed to")
	}
}

func TestProxmoxPlaceholder(t *testing.T) {
	p := proxmoxAt(t, "https://pve.example").Placeholder()
	if len(p) != 3 || p[0].Label != "widget.proxmox.guests" || !p[1].Bar || !p[2].Bar {
		t.Errorf("placeholder: %+v", p)
	}
}
