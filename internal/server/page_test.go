package server

import (
	"reflect"
	"strings"
	"testing"

	"github.com/tomczykhubert/porch/internal/config"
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
	v := newPageView(mustConfig(t, twoTabs), "v1")
	want := []tabView{
		{ID: "tab-home", Name: "Home", Groups: []groupView{
			{Name: "Media", Tiles: []tileView{
				{Name: "Photos", Description: "Family photo library", URL: "https://photos.example.com", Initial: "P", Color: "#4250af"},
				{Name: "films", URL: "https://films.example.com", Initial: "F"},
			}},
			{Tiles: []tileView{{Name: "Łódź maps", URL: "https://maps.example.com", Initial: "Ł"}}},
		}},
		{ID: "tab-server", Name: "Server", Groups: []groupView{
			{Name: "Infrastructure", Tiles: []tileView{{Name: "Hypervisor", URL: "https://pve.example.com:8006", Initial: "H"}}},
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
		`<link rel="stylesheet" href="/assets/page.css">`,
		`<a href="#tab-home">Home</a>`,
		`<a href="#tab-server">Server</a>`,
		`<section class="tab" id="tab-home" aria-label="Home">`,
		`<h2>Media</h2>`,
		`<a class="tile" href="https://photos.example.com" style="--tile-color: #4250af">`,
		`<span class="tile-icon" aria-hidden="true">P</span>`,
		`<span class="tile-name">Photos</span>`,
		`<span class="tile-description">Family photo library</span>`,
		`<a class="tile" href="https://films.example.com">`,
		`<span class="tile-icon" aria-hidden="true">Ł</span>`,
		`<section class="tab" id="tab-server" aria-label="Server">`,
		`<a class="tile" href="https://pve.example.com:8006">`,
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

func TestPageWithOneTabHasNoTabLinks(t *testing.T) {
	body := renderPage(t, oneTab)
	if strings.Contains(body, `class="tab-links"`) {
		t.Error("a single tab should not show tab links")
	}
	if !strings.Contains(body, `<section class="tab" id="tab-home"`) {
		t.Error("the tab is missing")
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
