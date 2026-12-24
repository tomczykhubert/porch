package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/tomczykhubert/porch/internal/config"
)

// readWorkerScript fetches /sw.js and splits it into its config line and the built worker.
func readWorkerScript(t *testing.T, cfgSrc string, build map[string]string) (*http.Response, workerConfig, string) {
	t.Helper()
	files := fakeBuild()
	for name, content := range build {
		files[name].Data = []byte(content)
	}
	res, body := get(t, serveBuild(t, mustConfig(t, cfgSrc), files), "/sw.js")
	line, rest, _ := strings.Cut(body, "\n")
	const prefix = "const PORCH_WORKER = "
	var wc workerConfig
	if !strings.HasPrefix(line, prefix) || !strings.HasSuffix(line, ";") {
		t.Fatalf("first line %q is not the worker's config", line)
	}
	if err := json.Unmarshal([]byte(strings.TrimSuffix(strings.TrimPrefix(line, prefix), ";")), &wc); err != nil {
		t.Fatalf("worker config: %v", err)
	}
	return res, wc, rest
}

func TestWorkerScriptCarriesPrecacheAndVersion(t *testing.T) {
	res, wc, rest := readWorkerScript(t, "version: 1\n", nil)
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "text/javascript; charset=utf-8" ||
		res.Header.Get("Cache-Control") != "no-cache" {
		t.Errorf("got %d %v", res.StatusCode, res.Header)
	}
	want := []string{
		"/assets/apple-touch-icon.png?v=" + versionOf("png 180"),
		"/assets/favicon-32.png?v=" + versionOf("png 32"),
		"/assets/favicon.svg?v=" + versionOf("<svg/>"),
		"/assets/fonts/x-latin-abc.woff2",
		"/assets/main.js?v=" + versionOf("console.log('porch')"),
		"/assets/page.css?v=" + versionOf("body{}"),
	}
	if strings.Join(wc.Precache, " ") != strings.Join(want, " ") {
		t.Errorf("precache %q, want %q (everything but the worker itself and the non-Latin font)", wc.Precache, want)
	}
	if !wc.Enabled || wc.Version == "" || rest != "// the worker" {
		t.Errorf("config %+v, rest %q", wc, rest)
	}
}

func TestWorkerScriptVersionFollowsBuildAndSwitch(t *testing.T) {
	_, base, _ := readWorkerScript(t, "version: 1\n", nil)
	_, rebuilt, _ := readWorkerScript(t, "version: 1\n", map[string]string{"main.js": "console.log('new')"})
	_, off, _ := readWorkerScript(t, "version: 1\nservice_worker: false\n", nil)
	_, fixed, _ := readWorkerScript(t, "version: 1\n", map[string]string{"sw.js": "// a fixed worker"})
	if rebuilt.Version == base.Version {
		t.Error("a new build must change the version, or browsers keep the old worker")
	}
	if fixed.Version == base.Version {
		t.Error("a change to the worker alone must change the version, so it starts with a clean cache")
	}
	if off.Enabled || off.Version == base.Version {
		t.Errorf("switched off: %+v, base version %s", off, base.Version)
	}
}

func TestWorkerScriptMissingWithoutClientBuild(t *testing.T) {
	files := fakeBuild()
	delete(files, "sw.js")
	if res, _ := get(t, serveBuild(t, config.Default(), files), "/sw.js"); res.StatusCode != http.StatusNotFound {
		t.Errorf("got %d, want 404", res.StatusCode)
	}
}

func TestWorkerScriptBehindProxy(t *testing.T) {
	if status, _ := requestAs(t, audiencesConfig, "/sw.js", nil); status != http.StatusForbidden {
		t.Errorf("without the proxy's user header: %d, want 403", status)
	}
}

func TestPageTellsClientWhetherToRegister(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      bool
	}{
		{"on by default", "version: 1\n", true},
		{"off when the config says so", "version: 1\nservice_worker: false\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if boot := bootData(t, renderPage(t, tc.src)); boot.ServiceWorker != tc.want {
				t.Errorf("serviceWorker %v, want %v", boot.ServiceWorker, tc.want)
			}
		})
	}
}

func TestPageCarriesTheWorkerVersion(t *testing.T) {
	// The worker keeps only a page of its own version: a newer build's page links files its cache
	// does not have.
	srv := newTestServer(t, nil)
	res, _ := get(t, srv, "/")
	_, wc, _ := readWorkerScript(t, "version: 1\n", nil)
	if got := res.Header.Get("Porch-Version"); got == "" || got != wc.Version {
		t.Errorf("page Porch-Version %q, worker version %q", got, wc.Version)
	}
}
