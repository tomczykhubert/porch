package server

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"hash/fnv"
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

// newTestServer serves cfg (nil: the default config) with a fake client build.
func newTestServer(t *testing.T, cfg *config.Config) *httptest.Server {
	t.Helper()
	if cfg == nil {
		cfg = config.Default()
	}
	return serveBuild(t, cfg, fakeBuild())
}

// serveBuild serves cfg with the given client build.
func serveBuild(t *testing.T, cfg *config.Config, build fstest.MapFS) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(New(Options{Version: "v1.2.3-test", Config: config.NewStore(cfg), Assets: build}))
	t.Cleanup(srv.Close)
	return srv
}

// fakeBuild stands in for the client build output (internal/assets/dist).
func fakeBuild() fstest.MapFS {
	return fstest.MapFS{
		"main.js":              {Data: []byte("console.log('porch')")},
		"page.css":             {Data: []byte("body{}")},
		"fonts/x-abc.woff2":    {Data: []byte("font")},
		"favicon.svg":          {Data: []byte("<svg/>")},
		"favicon-32.png":       {Data: []byte("png 32")},
		"apple-touch-icon.png": {Data: []byte("png 180")},
		"sw.js":                {Data: []byte("// the worker")},
		".gitkeep":             {Data: nil},
	}
}

// versionOf is the version a client file's address carries: the FNV-1a hash of its content.
func versionOf(content string) string {
	h := fnv.New64a()
	h.Write([]byte(content))
	return fmt.Sprintf("%x", h.Sum64())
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
	res, body := get(t, newTestServer(t, nil), "/healthz")
	if res.StatusCode != http.StatusOK || body != "ok\n" {
		t.Fatalf("got %d %q, want 200 \"ok\\n\"", res.StatusCode, body)
	}
}

func TestPageEmbedsBootData(t *testing.T) {
	res, body := get(t, newTestServer(t, nil), "/")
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
	// The words the widgets' client shows when it has no figures.
	if boot.Labels["widget.unavailable"] != "No data" || boot.Labels["widget.offline"] != "Offline" {
		t.Errorf("labels %v, want the widgets' words", boot.Labels)
	}
}

func TestPageLinksVersionedAssets(t *testing.T) {
	_, body := get(t, newTestServer(t, nil), "/")
	for _, want := range []string{
		`<link rel="stylesheet" href="/assets/page.css?v=` + versionOf("body{}") + `">`,
		`<script type="module" src="/assets/main.js?v=` + versionOf("console.log('porch')") + `">`,
		`<link rel="icon" type="image/png" sizes="32x32" href="/assets/favicon-32.png?v=` + versionOf("png 32") + `">`,
		`<link rel="icon" type="image/svg+xml" href="/assets/favicon.svg?v=` + versionOf("<svg/>") + `">`,
		`<link rel="apple-touch-icon" href="/assets/apple-touch-icon.png?v=` + versionOf("png 180") + `">`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %s", want)
		}
	}
}

// Regression test for #127: the page carries a strict Content-Security-Policy, and the hashes in
// it name the page's only inline script and style, so editing either without updating the policy
// fails here instead of in the browser.
func TestPageContentSecurityPolicy(t *testing.T) {
	res, body := get(t, newTestServer(t, nil), "/")
	policy := res.Header.Get("Content-Security-Policy")
	for _, want := range []string{
		"default-src 'none'",
		"script-src 'self' 'sha256-",
		"style-src 'self' 'sha256-",
		"style-src-attr 'unsafe-inline'",
		"img-src 'self'",
		"font-src 'self'",
		"connect-src 'self'",
		"worker-src 'self'",
		"manifest-src 'self'",
		"base-uri 'none'",
		"form-action 'none'",
		"frame-ancestors 'none'",
	} {
		if !strings.Contains(policy, want) {
			t.Errorf("policy %q lacks %q", policy, want)
		}
	}
	if strings.Contains(policy, "script-src 'self' 'unsafe-inline'") || strings.Contains(policy, "'unsafe-eval'") {
		t.Errorf("policy %q lets injected scripts run", policy)
	}
	// Every inline script and style in the page is allowed by its hash, and nothing else is.
	for _, block := range []struct{ name, pattern string }{
		{"theme script", `(?s)<script>(.*?)</script>`},
		{"noscript style", `<noscript><style>(.*?)</style></noscript>`},
	} {
		m := regexp.MustCompile(block.pattern).FindStringSubmatch(body)
		if m == nil {
			t.Fatalf("%s not found in page:\n%s", block.name, body)
		}
		sum := sha256.Sum256([]byte(m[1]))
		hash := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
		if !strings.Contains(policy, hash) {
			t.Errorf("policy %q lacks the %s hash %s", policy, block.name, hash)
		}
	}
}

func TestAssetCacheControl(t *testing.T) {
	srv := newTestServer(t, nil)
	const kept, checked = "private, max-age=31536000, immutable", "private, no-cache"
	for _, tc := range []struct{ name, path, want string }{
		{"the current version is kept", "/assets/main.js?v=" + versionOf("console.log('porch')"), kept},
		{"a stale version is checked, so it cannot pin new content", "/assets/main.js?v=stale", checked},
		{"an unversioned address is checked", "/assets/main.js", checked},
		{"a font is named by its content, so it is kept", "/assets/fonts/x-abc.woff2", kept},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, _ := get(t, srv, tc.path)
			if res.StatusCode != http.StatusOK || res.Header.Get("Cache-Control") != tc.want {
				t.Errorf("%s: %d %q, want 200 %q", tc.path, res.StatusCode, res.Header.Get("Cache-Control"), tc.want)
			}
		})
	}
}

func TestPageIconsAreServedAsImagesAndKept(t *testing.T) {
	srv := newTestServer(t, nil)
	for _, tc := range []struct{ path, contentType string }{
		{"/assets/favicon.svg?v=" + versionOf("<svg/>"), "image/svg+xml"},
		{"/assets/favicon-32.png?v=" + versionOf("png 32"), "image/png"},
		{"/assets/apple-touch-icon.png?v=" + versionOf("png 180"), "image/png"},
	} {
		res, _ := get(t, srv, tc.path)
		if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != tc.contentType ||
			res.Header.Get("Cache-Control") != "private, max-age=31536000, immutable" {
			t.Errorf("%s: %d %q %q, want 200 %q and an immutable Cache-Control", tc.path, res.StatusCode,
				res.Header.Get("Content-Type"), res.Header.Get("Cache-Control"), tc.contentType)
		}
	}
}

func TestAssets(t *testing.T) {
	srv := newTestServer(t, nil)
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
	body := renderPage(t, "version: 1\nlocale: pl\n")
	if !strings.Contains(body, `<html lang="pl" data-theme="system">`) || !strings.Contains(body, `"locale":"pl"`) {
		t.Errorf("locale not applied:\n%s", body)
	}
}
