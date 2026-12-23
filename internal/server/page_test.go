package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/tomczykhubert/porch/internal/config"
	"github.com/tomczykhubert/porch/internal/icons"
)

const twoTabs = `version: 1
tabs:
  - name: Home
    groups:
      - name: Media
        tiles:
          - name: Photos
            description: Family photo library
            url: https://photos.example.com
            color: "#4250af"
          - name: films
            url: https://films.example.com
      - tiles:
          - name: Łódź maps
            url: https://maps.example.com
  - name: Server
    groups:
      - name: Infrastructure
        tiles:
          - name: Hypervisor
            url: https://pve.example.com:8006
`

const oneTab = `version: 1
tabs:
  - name: Home
    groups:
      - tiles:
          - name: A
            url: https://a.example.com
`

const htmlInNames = `version: 1
tabs:
  - name: "<b>Tab</b>"
    groups:
      - name: "<script>alert(1)</script>"
        tiles:
          - name: "A & B"
            description: '"quoted"'
            url: https://a.example.com/?q=1&r="2"
`

func mustConfig(t *testing.T, src string) *config.Config {
	t.Helper()
	c, err := config.Parse("test.yaml", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestNewPageView(t *testing.T) {
	cfg := mustConfig(t, twoTabs)
	v := newPageView(cfg, "v1", func(string) string { return "" }, nil, nil)
	// Tiles without a colour get one from the palette (colors_test.go covers how).
	home := cfg.Tabs[0].Groups
	films := groupColors(home[0].Tiles)[1]
	maps := groupColors(home[1].Tiles)[0]
	hypervisor := groupColors(cfg.Tabs[1].Groups[0].Tiles)[0]
	want := []tabView{
		{ID: "tab-home", Name: "Home", Groups: []groupView{
			{Name: "Media", Tiles: []tileView{
				{Name: "Photos", Description: "Family photo library", URL: "https://photos.example.com", Initial: "P", Color: "#4250af"},
				{Name: "films", URL: "https://films.example.com", Initial: "F", Color: films},
			}},
			{Tiles: []tileView{{Name: "Łódź maps", URL: "https://maps.example.com", Initial: "Ł", Color: maps, Lone: true}}},
		}},
		{ID: "tab-server", Name: "Server", Groups: []groupView{
			{Name: "Infrastructure", Tiles: []tileView{{Name: "Hypervisor", URL: "https://pve.example.com:8006", Initial: "H", Color: hypervisor, Lone: true}}},
		}},
	}
	if !reflect.DeepEqual(v.Tabs, want) {
		t.Errorf("got  %+v\nwant %+v", v.Tabs, want)
	}
	if v.Boot.Version != "v1" || v.Boot.Locale != "en" {
		t.Errorf("boot %+v", v.Boot)
	}
}

func renderPage(t *testing.T, src string) string {
	t.Helper()
	_, body := get(t, newTestServer(t, mustConfig(t, src)), "/")
	return body
}

func TestPageRendersTabsGroupsAndTiles(t *testing.T) {
	body := renderPage(t, twoTabs)
	for _, want := range []string{
		`<a href="#tab-home"><span class="tab-name">Home</span></a>`,
		`<a href="#tab-server"><span class="tab-name">Server</span></a>`,
		`<section class="tab" id="tab-home" aria-label="Home">`,
		`<h2>Media</h2>`,
		`<a class="tile card" href="https://photos.example.com" style="--tile-color: #4250af">`,
		`<span class="tile-icon tile-initial" aria-hidden="true">P</span>`,
		`<span class="tile-name">Photos</span>`,
		`<span class="tile-description">Family photo library</span>`,
		`<a class="tile card" href="https://films.example.com" style="--tile-color: #`,
		`<span class="tile-icon tile-initial" aria-hidden="true">Ł</span>`,
		`<section class="tab" id="tab-server" aria-label="Server">`,
		`<a class="tile card tile-lone" href="https://pve.example.com:8006" style="--tile-color: #`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %s", want)
		}
	}
	// A group without a name has no heading; a tile without a description no description.
	if n := strings.Count(body, "<h2>"); n != 2 {
		t.Errorf("%d group headings, want 2", n)
	}
	if n := strings.Count(body, `class="tile-description"`); n != 1 {
		t.Errorf("%d descriptions, want 1", n)
	}
}

func TestPageRendersShortcuts(t *testing.T) {
	body := renderPage(t, `version: 1
tabs:
  - name: Home
    groups:
      - name: Tools
        links:
          - { name: Backups, url: "https://backups.example.com" }
`)
	for _, want := range []string{
		`<ul class="links">`,
		`<li><a href="https://backups.example.com">Backups</a></li>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %s", want)
		}
	}
	// A group with links only has no (empty) tile list.
	if strings.Contains(body, `<ul class="bento">`) {
		t.Error("an empty tile list was rendered")
	}
}

func TestThemeSwitch(t *testing.T) {
	body := renderPage(t, "version: 1\nlocale: pl\ntheme: dark\n")
	for _, want := range []string{
		`<html lang="pl" data-theme="dark"`,
		`localStorage.getItem("porch-theme")`,
		`<button class="theme-switch" type="button" aria-label="Motyw: ciemny" title="Motyw: ciemny"`,
		`data-label-system="Motyw: systemowy" data-label-light="Motyw: jasny" data-label-dark="Motyw: ciemny"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %s", want)
		}
	}

	// theme_switch: false: no button, and no saved choice applied (no head script).
	body = renderPage(t, "version: 1\ntheme: dark\ntheme_switch: false\n")
	if strings.Contains(body, "theme-switch") || strings.Contains(body, "localStorage") {
		t.Error("theme_switch: false should leave out the switch and the head script")
	}
	if !strings.Contains(body, `data-theme="dark"`) {
		t.Error("the configured theme is missing")
	}
}

// Both are hidden until the script fits the bar.
func TestPageTabBarHasAMenuOfEveryTab(t *testing.T) {
	body := renderPage(t, twoTabs+"locale: pl\n")
	for _, want := range []string{
		`<button class="tab-more" type="button" aria-expanded="false" aria-controls="tabs-more" hidden>`,
		`<span class="tab-more-word">Więcej</span>`,
		`<ul class="tab-menu" id="tabs-more" aria-label="Pozostałe zakładki" hidden>`,
		`<li><a href="#tab-home">Home</a></li>`,
		`<li><a href="#tab-server">Server</a></li>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %s", want)
		}
	}
}

// Tab panels' ids are tab-<slug of the name>; the menu's id is of another form, so no name takes it.
func TestTabMenuIdTakesNoTabsName(t *testing.T) {
	body := renderPage(t, `version: 1
tabs:
  - name: Menu
    groups: [{ links: [{ name: A, url: "https://a.example.com" }] }]
  - name: More
    groups: [{ links: [{ name: B, url: "https://b.example.com" }] }]
`)
	ids := regexp.MustCompile(`id="([^"]+)"`).FindAllStringSubmatch(body, -1)
	seen := map[string]bool{}
	for _, m := range ids {
		if seen[m[1]] {
			t.Errorf("two elements have the id %q", m[1])
		}
		seen[m[1]] = true
	}
	for _, id := range []string{"tab-menu", "tab-more", "tabs-more"} {
		if !seen[id] {
			t.Errorf("no element has the id %q", id)
		}
	}
}

// A dock's heading id is of a form no tab's panel id takes: "Home" with a dock and "Home dock".
func TestDockIdTakesNoTabsName(t *testing.T) {
	body := renderPage(t, `version: 1
tabs:
  - name: Home
    other_apps: true
    groups: [{ tiles: [{ name: A, url: "https://a.example.com", page: false }, { name: B, url: "https://b.example.com" }] }]
  - name: Home dock
    other_apps: true
    groups: [{ tiles: [{ name: C, url: "https://c.example.com", page: false }, { name: D, url: "https://d.example.com" }] }]
`)
	seen := map[string]bool{}
	for _, m := range regexp.MustCompile(`id="([^"]+)"`).FindAllStringSubmatch(body, -1) {
		if seen[m[1]] {
			t.Errorf("two elements have the id %q", m[1])
		}
		seen[m[1]] = true
	}
	for _, id := range []string{"tab-home", "tab-home-dock", "dock-home", "dock-home-dock"} {
		if !seen[id] {
			t.Errorf("no element has the id %q", id)
		}
	}
}

func TestPageWithOneTabHasNoTabLinks(t *testing.T) {
	body := renderPage(t, oneTab+"theme_switch: false\n")
	if strings.Contains(body, `class="tab-bar"`) {
		t.Error("a single tab should have no tab bar")
	}
	if !strings.Contains(body, `<button class="search-field"`) {
		t.Error("the top bar lacks the search field, which is always there")
	}
	if !strings.Contains(body, `<section class="tab" id="tab-home"`) {
		t.Error("the tab is missing")
	}
}

// The key is in the markup whatever the config; page.css shows it where the pointer is fine.
func TestPageSearchFieldNamesTheSlashKey(t *testing.T) {
	body := renderPage(t, oneTab)
	field := regexp.MustCompile(`(?s)<button class="search-field".*?</button>`).FindString(body)
	if !strings.Contains(field, `aria-keyshortcuts="/"`) {
		t.Errorf("the field does not name its key: %s", field)
	}
	if !strings.Contains(field, `<kbd class="search-key" aria-hidden="true">/</kbd>`) {
		t.Errorf("the field does not show its key: %s", field)
	}
}

func TestPageEscapesConfigText(t *testing.T) {
	body := renderPage(t, htmlInNames)
	for _, bad := range []string{"<b>Tab</b>", "<script>alert(1)</script>"} {
		if strings.Contains(body, bad) {
			t.Errorf("unescaped %s in the page", bad)
		}
	}
	for _, want := range []string{"&lt;b&gt;Tab&lt;/b&gt;", "&lt;script&gt;alert(1)&lt;/script&gt;", "A &amp; B", "&#34;quoted&#34;", `href="https://a.example.com/?q=1&amp;r=%222%22"`} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks escaped %s", want)
		}
	}
}

func TestInitial(t *testing.T) {
	for in, want := range map[string]string{"immich": "I", "  photos": "P", "łódź": "Ł", "": "", "9gag": "9"} {
		if got := initial(in); got != want {
			t.Errorf("initial(%q) = %q, want %q", in, got, want)
		}
	}
}

const audiencesConfig = `version: 1
auth:
  mode: forward
  headers: { user: Remote-User, groups: Remote-Groups }
  trusted_proxies: [127.0.0.1]
audiences:
  admin:
    groups: [admins]
tabs:
  - name: Home
    groups:
      - name: Media
        tiles:
          - { name: Photos, url: "https://photos.example.com" }
          - { name: Secret console, url: "https://console.example.com", audiences: [admin] }
        links:
          - { name: Uploads, url: "https://uploads.example.com" }
          - { name: Storage admin, url: "https://storage.example.com", audiences: [admin] }
  - name: Server
    audiences: [admin]
    groups:
      - name: Infrastructure
        tiles:
          - { name: Hypervisor, url: "https://pve.example.com" }
`

// adminOnly is every word of the config only admins may see; none may appear in another
// viewer's response.
var adminOnly = []string{"Secret console", "console.example.com", "Server", "Infrastructure", "Hypervisor", "pve.example.com",
	"Storage admin", "storage.example.com"}

func requestAs(t *testing.T, cfgSrc, path string, headers map[string]string) (int, string) {
	t.Helper()
	lines := http.Header{}
	for k, v := range headers {
		lines.Set(k, v)
	}
	return requestWithLines(t, cfgSrc, path, lines)
}

// requestWithLines sends each value of a header as a line of its own, as a proxy may.
func requestWithLines(t *testing.T, cfgSrc, path string, headers http.Header) (int, string) {
	t.Helper()
	srv := newTestServer(t, mustConfig(t, cfgSrc))
	req, err := http.NewRequest("GET", srv.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header = headers
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func assertNoAdminData(t *testing.T, who, body string) {
	t.Helper()
	for _, word := range adminOnly {
		if strings.Contains(body, word) {
			t.Errorf("%s: response contains admin-only %q", who, word)
		}
	}
}

func TestAdminDataNeverReachesOtherViewers(t *testing.T) {
	_, admin := requestAs(t, audiencesConfig, "/", map[string]string{"Remote-User": "alice", "Remote-Groups": "admins"})
	for _, word := range adminOnly {
		if !strings.Contains(admin, word) {
			t.Errorf("admin's page lacks %q", word)
		}
	}
	status, body := requestAs(t, audiencesConfig, "/", map[string]string{"Remote-User": "bob", "Remote-Groups": "users"})
	for _, shared := range []string{"Photos", "Uploads"} {
		if status != http.StatusOK || !strings.Contains(body, shared) {
			t.Errorf("user: %d, shared %q missing", status, shared)
		}
	}
	assertNoAdminData(t, "user", body)
}

// A tile for the viewers in two audiences at once reaches only a viewer in both.
func TestAnEntryOfSeveralNamesNeedsAViewerInAllOfThem(t *testing.T) {
	cfg := strings.Replace(audiencesConfig, "    groups: [admins]\n", "    groups: [admins]\n  family:\n    groups: [family]\n", 1)
	cfg = strings.Replace(cfg, "          - { name: Photos, url: \"https://photos.example.com\" }\n",
		"          - { name: Photos, url: \"https://photos.example.com\" }\n"+
			"          - { name: Family budget, url: \"https://budget.example.com\", audiences: [[admin, family]] }\n", 1)
	for _, tc := range []struct {
		groups string
		sees   bool
	}{
		{"admins", false},
		{"family", false},
		{"admins,family", true},
	} {
		_, body := requestAs(t, cfg, "/", map[string]string{"Remote-User": "carol", "Remote-Groups": tc.groups})
		for _, word := range []string{"Family budget", "budget.example.com"} {
			if strings.Contains(body, word) != tc.sees {
				t.Errorf("groups %s: the page has %q: %v, want %v", tc.groups, word, !tc.sees, tc.sees)
			}
		}
	}
}

// The health check is the one exception: the container calls it over loopback.
func TestForwardModeRefusesRequestsAroundTheProxy(t *testing.T) {
	// The test client connects from 127.0.0.1; trust only another address.
	untrusted := strings.Replace(audiencesConfig, "trusted_proxies: [127.0.0.1]", "trusted_proxies: [10.0.0.1]", 1)
	forged := map[string]string{"Remote-User": "mallory", "Remote-Groups": "admins"}
	cases := []struct {
		name, cfg, path string
		headers         map[string]string
		want            int
	}{
		{"forged headers from an untrusted address", untrusted, "/", forged, http.StatusForbidden},
		{"an asset from an untrusted address", untrusted, "/assets/main.js", forged, http.StatusForbidden},
		{"an unknown path from an untrusted address", untrusted, "/nope", forged, http.StatusForbidden},
		{"the proxy without a user", audiencesConfig, "/", map[string]string{"Remote-Groups": "admins"}, http.StatusForbidden},
		{"the health check from anywhere", untrusted, "/healthz", nil, http.StatusOK},
		{"an asset through the proxy", audiencesConfig, "/assets/main.js", forged, http.StatusOK},
	}
	for _, tc := range cases {
		status, body := requestAs(t, tc.cfg, tc.path, tc.headers)
		if status != tc.want {
			t.Errorf("%s: status %d, want %d", tc.name, status, tc.want)
		}
		assertNoAdminData(t, tc.name, body)
	}
}

// A proxy may send a header as several lines: every groups line counts, while a second user line
// is refused, rather than one of the two users picked.
func TestForwardModeHeaderLines(t *testing.T) {
	cases := []struct {
		name      string
		headers   http.Header
		want      int
		wantAdmin bool
	}{
		{"groups on two lines", http.Header{"Remote-User": {"alice"}, "Remote-Groups": {"users", "admins"}}, http.StatusOK, true},
		{"two user lines", http.Header{"Remote-User": {"alice", "mallory"}, "Remote-Groups": {"admins"}}, http.StatusForbidden, false},
		{"an empty second user line", http.Header{"Remote-User": {"alice", ""}, "Remote-Groups": {"admins"}}, http.StatusForbidden, false},
		{"a blank second user line", http.Header{"Remote-User": {"alice", " \t "}, "Remote-Groups": {"admins"}}, http.StatusForbidden, false},
	}
	for _, tc := range cases {
		status, body := requestWithLines(t, audiencesConfig, "/", tc.headers)
		if status != tc.want {
			t.Errorf("%s: status %d, want %d", tc.name, status, tc.want)
		}
		if !tc.wantAdmin {
			assertNoAdminData(t, tc.name, body)
		} else if !strings.Contains(body, "Secret console") {
			t.Errorf("%s: the admin tile is missing", tc.name)
		}
	}
}

func TestNoAuthModeServesAnonymousViewers(t *testing.T) {
	noAuth := strings.Replace(audiencesConfig, "mode: forward", "mode: none", 1)
	status, body := requestAs(t, noAuth, "/", map[string]string{"Remote-User": "mallory", "Remote-Groups": "admins"})
	if status != http.StatusOK || !strings.Contains(body, "Photos") {
		t.Errorf("anonymous: %d, shared tile missing", status)
	}
	assertNoAdminData(t, "anonymous", body)
}

func TestPageShowsIconsAndFallsBackToInitials(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "photos.svg"), []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), 0o644); err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	cfg := mustConfig(t, `version: 1
tabs:
  - name: Home
    groups:
      - tiles:
          - { name: Photos, url: "https://photos.example.com", icon: photos.svg }
          - { name: Films, url: "https://films.example.com", icon: films.svg }
        links:
          - { name: Repo, url: "https://git.example.com", icon: photos.svg }
          - { name: Docs, url: "https://docs.example.com", icon: photos.svg, icon_only: true }
          - { name: Wiki, url: "https://wiki.example.com", icon: missing.svg, icon_only: true }
`)
	srv := httptest.NewServer(New(Options{Config: config.NewStore(cfg), Icons: icons.Dir(dir), Logger: slog.New(slog.NewTextHandler(&log, nil))}))
	defer srv.Close()

	_, body := get(t, srv, "/")
	get(t, srv, "/") // a second render must not log the missing icon again
	img := regexp.MustCompile(`<img class="tile-icon tile-logo" src="(/icons/photos\.svg\?v=[0-9a-f]+)" alt="" width="48" height="48">`).FindStringSubmatch(body)
	if img == nil {
		t.Fatalf("Photos has no icon:\n%s", body)
	}
	if !strings.Contains(body, `<span class="tile-icon tile-initial" aria-hidden="true">F</span>`) {
		t.Error("Films (icon file missing) should show its initial")
	}
	for _, want := range []string{
		// By default a link shows its icon and its name.
		`<a href="https://git.example.com"><img src="` + img[1] + `" alt="" width="16" height="16"> Repo</a>`,
		// icon_only: just the icon, named by title and aria-label.
		`<a class="icon-link" href="https://docs.example.com" title="Docs" aria-label="Docs"><img src="` + img[1] + `" alt=""></a>`,
		// icon_only with a missing icon file: the name shows instead.
		`<a href="https://wiki.example.com">Wiki</a>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %s", want)
		}
	}
	if n := strings.Count(log.String(), "icon file not found"); n != 2 || !strings.Contains(log.String(), "icon=films.svg") {
		t.Errorf("missing icon logged %d times:\n%s", n, log.String())
	}
	if res, _ := get(t, srv, img[1]); res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/svg+xml" {
		t.Errorf("icon URL: %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
}

// An icon is drawn in the page's first frame; loading="lazy" would paint it after the first paint
// (docs/development/decisions/ui.md), so no icon <img> may carry a loading attribute. The dock's
// icons are the exception: most of them are trimmed, and lazy ones aren't fetched on load.
func TestPageIconsAreNeverLoadedLazily(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "photos.svg"), []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := mustConfig(t, `version: 1
tabs:
  - name: Home
    other_apps: true
    groups:
      - tiles:
          - { name: Photos, url: "https://photos.example.com", icon: photos.svg }
          - { name: Films, url: "https://films.example.com", icon: photos.svg, page: false }
        links:
          - { name: Repo, url: "https://git.example.com", icon: photos.svg }
          - { name: Docs, url: "https://docs.example.com", icon: photos.svg, icon_only: true }
`)
	srv := httptest.NewServer(New(Options{Config: config.NewStore(cfg), Icons: icons.Dir(dir), Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}))
	defer srv.Close()
	_, body := get(t, srv, "/")

	// Each pattern captures the icon's whole <img> tag, whatever order its attributes are in.
	tests := []struct {
		name string
		tag  *regexp.Regexp
		lazy bool
	}{
		{"tile", regexp.MustCompile(`(<img[^>]*tile-logo[^>]*>)`), false},
		{"link with a name", regexp.MustCompile(`<a href="https://git\.example\.com">\s*(<img[^>]*>)`), false},
		{"icon-only link", regexp.MustCompile(`<a class="icon-link" href="https://docs\.example\.com"[^>]*>\s*(<img[^>]*>)`), false},
		{"app in the dock", regexp.MustCompile(`(<img[^>]*dock-logo[^>]*>)`), true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := tc.tag.FindStringSubmatch(body)
			if m == nil {
				t.Fatalf("page has no %s icon:\n%s", tc.name, body)
			}
			if lazy := strings.Contains(m[1], `loading="lazy"`); lazy != tc.lazy || !lazy && strings.Contains(m[1], "loading=") {
				t.Errorf("icon loaded lazily = %v, want %v: %s", lazy, tc.lazy, m[1])
			}
		})
	}
}

// A pair whose file is missing falls back to the other file, then to the initial.
func TestPageShowsAnIconFilePerTheme(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"light.svg", "dark.svg"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var log bytes.Buffer
	cfg := mustConfig(t, `version: 1
tabs:
  - name: Home
    groups:
      - tiles:
          - { name: Photos, url: "https://photos.example.com", icon: { light: light.svg, dark: dark.svg }, color: "#4250af" }
          - { name: Films, url: "https://films.example.com", icon: { light: light.svg, dark: gone.svg }, color: "#4250af" }
          - { name: Music, url: "https://music.example.com", icon: { light: lost.svg, dark: gone.svg } }
        links:
          - { name: Repo, url: "https://git.example.com", icon: { light: light.svg, dark: dark.svg } }
          - { name: Docs, url: "https://docs.example.com", icon: { light: light.svg, dark: dark.svg }, icon_only: true }
`)
	srv := httptest.NewServer(New(Options{Config: config.NewStore(cfg), Icons: icons.Dir(dir), Logger: slog.New(slog.NewTextHandler(&log, nil))}))
	defer srv.Close()

	_, body := get(t, srv, "/")
	get(t, srv, "/") // a second render must not log the missing files again
	light := regexp.MustCompile(`/icons/light\.svg\?v=[0-9a-f]+`).FindString(body)
	dark := regexp.MustCompile(`/icons/dark\.svg\?v=[0-9a-f]+`).FindString(body)
	if light == "" || dark == "" {
		t.Fatalf("the page lacks the versioned light and dark files:\n%s", body)
	}
	for _, want := range []string{
		// Photos: both files, each marked with its theme.
		`href="https://photos.example.com" style="--tile-color: #4250af">` + "\n" +
			`            <img class="tile-icon tile-logo light-only" src="` + light + `" alt="" width="48" height="48">` + "\n" +
			`            <img class="tile-icon tile-logo dark-only" src="` + dark + `" alt="" width="48" height="48">`,
		// Films: the dark file is missing, so the light one shows in both themes.
		`href="https://films.example.com" style="--tile-color: #4250af">` + "\n" +
			`            <img class="tile-icon tile-logo" src="` + light + `" alt="" width="48" height="48">`,
		// Music: both missing, so the initial.
		`<span class="tile-icon tile-initial" aria-hidden="true">M</span>`,
		`<a href="https://git.example.com"><img class="light-only" src="` + light + `" alt="" width="16" height="16"><img class="dark-only" src="` + dark + `" alt="" width="16" height="16"> Repo</a>`,
		`<a class="icon-link" href="https://docs.example.com" title="Docs" aria-label="Docs"><img class="light-only" src="` + light + `" alt=""><img class="dark-only" src="` + dark + `" alt=""></a>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %s", want)
		}
	}
	// Both files load with the page, the hidden one too (TestPageIconsAreNeverLoadedLazily).
	if strings.Contains(body, "loading=") {
		t.Error("an icon of a pair is loaded lazily")
	}
	for _, missing := range []string{"gone.svg", "lost.svg"} {
		if n := strings.Count(log.String(), "icon="+missing); n != 1 {
			t.Errorf("%s logged %d times, want once:\n%s", missing, n, log.String())
		}
	}
	boot := bootData(t, body)
	if photos := boot.Search[0]; photos.IconURL != light || photos.IconDarkURL != dark {
		t.Errorf("search item Photos: %+v, want both files", photos)
	}
	if films := boot.Search[1]; films.IconURL != light || films.IconDarkURL != "" {
		t.Errorf("search item Films: %+v, want the light file alone", films)
	}
}

func TestPageBackground(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"day.jpg", "night.jpg"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("jpeg"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const layer = `(?s)<div class="page-background" aria-hidden="true"%s>\s*%s\s*</div>`
	const image = `<img src="%s" alt="">`
	const pair = `<img class="light-only" src="%s" alt=""><img class="dark-only" src="%s" alt="">`
	// The worker stores a deployer's image only at a versioned address. Porch's own files have one
	// once the client is built, which a Go build alone may lack.
	icon := func(name string) string { return `/icons/` + name + `\?v=[0-9a-f]+` }
	asset := func(name string) string { return `/assets/` + name + `(\?v=[0-9a-f]+)?` }
	cases := []struct {
		name, background string
		want             string // a pattern of the layer; "" for none
	}{
		{"Porch's wallpaper when absent", "",
			fmt.Sprintf(layer, "", fmt.Sprintf(pair, asset("wallpaper-light.jpg"), asset("wallpaper-dark.jpg")))},
		{"no layer when plain", "background: plain\n", ""},
		{"the deployer's image", "background: { image: day.jpg }\n",
			fmt.Sprintf(layer, "", fmt.Sprintf(image, icon("day.jpg")))},
		{"an image per theme, blurred and dimmed", "background: { image: { light: day.jpg, dark: night.jpg }, blur: 4, dim: 0 }\n",
			fmt.Sprintf(layer, ` style="--blur: 4px; --dim: 0%"`, fmt.Sprintf(pair, icon("day.jpg"), icon("night.jpg")))},
		{"one file of a pair missing: the other in both themes", "background: { image: { light: gone.jpg, dark: night.jpg }, dim: 70 }\n",
			fmt.Sprintf(layer, ` style="--dim: 70%"`, fmt.Sprintf(image, icon("night.jpg")))},
		{"no layer when the image is missing", "background: { image: gone.jpg }\n", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := mustConfig(t, "version: 1\n"+tc.background)
			srv := httptest.NewServer(New(Options{Config: config.NewStore(cfg), Icons: icons.Dir(dir), Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}))
			defer srv.Close()
			_, body := get(t, srv, "/")
			marked := strings.Contains(body, ` data-background="image">`)
			if tc.want == "" {
				if marked || strings.Contains(body, "page-background") {
					t.Errorf("want a plain page:\n%s", body)
				}
				return
			}
			if !marked {
				t.Error(`<html> lacks data-background="image", which the tokens over an image need`)
			}
			if !regexp.MustCompile(tc.want).MatchString(body) {
				t.Errorf("page lacks %s:\n%s", tc.want, body)
			}
		})
	}
}

func TestPageSendsAContentSecurityPolicy(t *testing.T) {
	res, _ := get(t, newTestServer(t, nil), "/")
	policy := res.Header.Get("Content-Security-Policy")
	directives := map[string]string{}
	for _, d := range strings.Split(policy, "; ") {
		name, value, _ := strings.Cut(d, " ")
		directives[name] = value
	}
	want := map[string]string{
		"default-src":     "'none'",
		"style-src":       "'self'",
		"style-src-attr":  "'unsafe-inline'",
		"img-src":         "'self'",
		"font-src":        "'self'",
		"connect-src":     "'self'",
		"worker-src":      "'self'",
		"base-uri":        "'none'",
		"form-action":     "'none'",
		"frame-ancestors": "'none'",
	}
	for name, value := range want {
		if directives[name] != value {
			t.Errorf("%s is %q, want %q", name, directives[name], value)
		}
	}
	if !regexp.MustCompile(`^'self' 'sha256-[A-Za-z0-9+/]{43}='$`).MatchString(directives["script-src"]) {
		t.Errorf("script-src is %q, want 'self' and the theme script's hash", directives["script-src"])
	}
	if len(directives) != len(want)+1 {
		t.Errorf("the policy has other directives than expected: %s", policy)
	}
}

func TestOnlyThePageCarriesThePolicy(t *testing.T) {
	srv := newTestServer(t, nil)
	for _, path := range []string{"/api/session", "/sw.js", "/healthz"} {
		if res, _ := get(t, srv, path); res.Header.Get("Content-Security-Policy") != "" {
			t.Errorf("%s carries the page's policy", path)
		}
	}
}

var scriptElement = regexp.MustCompile(`(?s)<script([^>]*)>(.*?)</script>`)

func TestEveryInlineScriptOnThePageIsAllowedByItsHash(t *testing.T) {
	for _, c := range []struct {
		name, src string
		inline    int
	}{
		{"with the theme switch", "version: 1\n", 1},
		{"without the theme switch", "version: 1\ntheme_switch: false\n", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			res, body := get(t, newTestServer(t, mustConfig(t, c.src)), "/")
			policy := res.Header.Get("Content-Security-Policy")
			inline := 0
			for _, m := range scriptElement.FindAllStringSubmatch(body, -1) {
				if strings.Contains(m[1], "src=") || strings.Contains(m[1], "application/json") {
					continue
				}
				inline++
				sum := sha256.Sum256([]byte(m[2]))
				if want := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"; !strings.Contains(policy, want) {
					t.Errorf("inline script %.40q is not allowed by the policy (%s)", m[2], want)
				}
			}
			if inline != c.inline {
				t.Errorf("%d inline scripts, want %d", inline, c.inline)
			}
		})
	}
}

func TestPageHasNoInlineStyleElementsOrEventHandlers(t *testing.T) {
	handler := regexp.MustCompile(`(?i)<[^>]+\son[a-z]+\s*=`)
	for name, src := range map[string]string{"tiles": twoTabs, "widgets": widgetConfig("http://127.0.0.1:1", false)} {
		body := renderPage(t, src)
		if strings.Contains(body, "<style") {
			t.Errorf("%s: the page has a <style> element", name)
		}
		if handler.MatchString(body) {
			t.Errorf("%s: the page has an event handler attribute", name)
		}
	}
}

// The palette's words for the qualifiers come with the page, in the viewer's locale.
func TestPaletteHasTheQualifiersWordsInTheViewersLocale(t *testing.T) {
	for _, tc := range []struct{ locale, heading, empty string }{
		{"en", `<h2 id="search-group-filter">Filters</h2>`, `data-words="No apps match"`},
		{"pl", `<h2 id="search-group-filter">Filtry</h2>`, `data-words="Brak pasujących aplikacji"`},
	} {
		t.Run(tc.locale, func(t *testing.T) {
			body := renderPage(t, twoTabs+"locale: "+tc.locale+"\n")
			for _, want := range []string{tc.heading, tc.empty} {
				if !strings.Contains(body, want) {
					t.Errorf("page lacks %s", want)
				}
			}
		})
	}
}
