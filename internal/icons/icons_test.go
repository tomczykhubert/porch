package icons

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1"><rect width="1" height="1"/></svg>`

func newDir(t *testing.T) Dir {
	t.Helper()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "photos.svg"), svg, time.Unix(1000, 0))
	write(t, filepath.Join(dir, "films.png"), "\x89PNG fake", time.Unix(1000, 0))
	write(t, filepath.Join(dir, "notes.txt"), "not an icon", time.Unix(1000, 0))
	return Dir(dir)
}

func write(t *testing.T, path, content string, mtime time.Time) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatal(err)
	}
}

func TestURL(t *testing.T) {
	d := newDir(t)
	url := d.URL("photos.svg")
	if !regexp.MustCompile(`^/icons/photos\.svg\?v=[0-9a-f]+$`).MatchString(url) {
		t.Fatalf("URL = %q", url)
	}
	for _, name := range []string{"missing.svg", "notes.txt", "../photos.svg", "sub/photos.svg", ".hidden.svg", ""} {
		if got := d.URL(name); got != "" {
			t.Errorf("URL(%q) = %q, want none", name, got)
		}
	}
	if Dir(filepath.Join(t.TempDir(), "absent")).URL("photos.svg") != "" {
		t.Error("a missing directory must give no URL")
	}

	// Replacing the file changes the version, so browsers fetch the new one.
	write(t, filepath.Join(string(d), "photos.svg"), strings.Replace(svg, "rect", "circle", 2), time.Unix(2000, 0))
	if again := d.URL("photos.svg"); again == url || again == "" {
		t.Errorf("URL after the file changed: %q (was %q)", again, url)
	}
}

func serve(t *testing.T, d Dir, target string) *http.Response {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle("GET /icons/{name}", d.Handler())
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", target, nil))
	return rec.Result()
}

func TestHandler(t *testing.T) {
	d := newDir(t)

	res := serve(t, d, d.URL("photos.svg"))
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 || string(body) != svg {
		t.Fatalf("photos.svg: %d %q", res.StatusCode, body)
	}
	for header, want := range map[string]string{
		"Content-Type":            "image/svg+xml",
		"Cache-Control":           "private, max-age=31536000, immutable",
		"Content-Security-Policy": "default-src 'none'; style-src 'unsafe-inline'; sandbox",
		"X-Content-Type-Options":  "nosniff",
	} {
		if got := res.Header.Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}

	if res := serve(t, d, "/icons/films.png"); res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/png" || res.Header.Get("Cache-Control") != "private, no-cache" {
		t.Errorf("films.png without a version: %d %v", res.StatusCode, res.Header)
	}
	for _, target := range []string{"/icons/missing.svg", "/icons/notes.txt", "/icons/..%2Fphotos.svg", "/icons/.hidden.svg"} {
		if res := serve(t, d, target); res.StatusCode != http.StatusNotFound {
			t.Errorf("%s: %d, want 404", target, res.StatusCode)
		}
	}
}

// A symbolic link in the icons directory must not reach files outside it.
func TestSymlinkOutsideIsRefused(t *testing.T) {
	d := newDir(t)
	secret := filepath.Join(t.TempDir(), "secret.svg")
	write(t, secret, "<svg>secret</svg>", time.Unix(1000, 0))
	if err := os.Symlink(secret, filepath.Join(string(d), "escape.svg")); err != nil {
		t.Skip("symlinks not supported:", err)
	}
	if res := serve(t, d, "/icons/escape.svg"); res.StatusCode != http.StatusNotFound {
		t.Errorf("symlink out of the directory served: %d", res.StatusCode)
	}
}

// Regression test for #134: an old or missing version was served `immutable`, so a browser
// holding an old address could keep the file's new content under it for good.
func TestOnlyTheCurrentVersionIsKeptForGood(t *testing.T) {
	d := newDir(t)
	old := d.URL("photos.svg")
	write(t, filepath.Join(string(d), "photos.svg"), strings.Replace(svg, "rect", "circle", 2), time.Unix(2000, 0))
	current := d.URL("photos.svg")

	tests := []struct {
		name   string
		target string
		want   string
	}{
		{"the current version is kept for good", current, "private, max-age=31536000, immutable"},
		{"an old version is checked every time", old, "private, no-cache"},
		{"a made-up version is checked every time", "/icons/photos.svg?v=1", "private, no-cache"},
		{"an empty version is checked every time", "/icons/photos.svg?v=", "private, no-cache"},
		{"a missing version is checked every time", "/icons/photos.svg", "private, no-cache"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res := serve(t, d, tc.target)
			if res.StatusCode != 200 {
				t.Fatalf("status %d, want 200 with the file's content", res.StatusCode)
			}
			if got := res.Header.Get("Cache-Control"); got != tc.want {
				t.Errorf("Cache-Control = %q, want %q", got, tc.want)
			}
		})
	}
}
