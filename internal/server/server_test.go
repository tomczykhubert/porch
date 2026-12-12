package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/tomczykhubert/porch/internal/api"
	"github.com/tomczykhubert/porch/internal/config"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	assets := fstest.MapFS{
		"main.js":  {Data: []byte("console.log('porch')")},
		".gitkeep": {Data: nil},
	}
	srv := httptest.NewServer(New(Options{Version: "v1.2.3-test", Assets: assets}))
	t.Cleanup(srv.Close)
	return srv
}

func get(t *testing.T, srv *httptest.Server, path string) (*http.Response, string) {
	t.Helper()
	res, err := http.Get(srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res, string(body)
}

func TestHealthz(t *testing.T) {
	res, body := get(t, newTestServer(t), "/healthz")
	if res.StatusCode != http.StatusOK || body != "ok\n" {
		t.Fatalf("got %d %q, want 200 \"ok\\n\"", res.StatusCode, body)
	}
}

func TestPageEmbedsBootData(t *testing.T) {
	res, body := get(t, newTestServer(t), "/")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type %q", ct)
	}
	if cc := res.Header.Get("Cache-Control"); !strings.Contains(cc, "private") {
		t.Errorf("Cache-Control %q must be private", cc)
	}
	m := regexp.MustCompile(`<script type="application/json" id="porch-boot">(.*?)</script>`).FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("boot data not found in page:\n%s", body)
	}
	var boot api.BootData
	if err := json.Unmarshal([]byte(m[1]), &boot); err != nil {
		t.Fatalf("boot data is not JSON: %v (%s)", err, m[1])
	}
	if boot.Version != "v1.2.3-test" || boot.Locale != "en" {
		t.Errorf("boot data %+v", boot)
	}
	if !strings.Contains(body, `<script type="module" src="/assets/main.js">`) {
		t.Error("page does not load the client bundle")
	}
}

func TestAssets(t *testing.T) {
	srv := newTestServer(t)
	res, body := get(t, srv, "/assets/main.js")
	if res.StatusCode != http.StatusOK || body != "console.log('porch')" {
		t.Fatalf("main.js: %d %q", res.StatusCode, body)
	}
	for _, path := range []string{"/assets/.gitkeep", "/assets/missing.js", "/nope"} {
		if res, _ := get(t, srv, path); res.StatusCode != http.StatusNotFound {
			t.Errorf("%s: got %d, want 404", path, res.StatusCode)
		}
	}
}

func TestPageUsesConfiguredLocale(t *testing.T) {
	cfg := config.Default()
	cfg.Locale = "pl"
	srv := httptest.NewServer(New(Options{Version: "dev", Config: config.NewStore(cfg), Assets: fstest.MapFS{}}))
	defer srv.Close()
	_, body := get(t, srv, "/")
	if !strings.Contains(body, `<html lang="pl">`) || !strings.Contains(body, `"locale":"pl"`) {
		t.Errorf("locale not applied:\n%s", body)
	}
}
