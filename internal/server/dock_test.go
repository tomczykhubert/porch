package server

import (
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// offPageConfig with a dock on every tab.
var dockConfig = strings.NewReplacer(
	"  - name: Home\n", "  - name: Home\n    other_apps: true\n",
	"  - name: Shelf\n", "  - name: Shelf\n    other_apps: true\n",
	"  - name: Server\n", "  - name: Server\n    other_apps: true\n",
).Replace(offPageConfig)

func TestDockListsTheViewersAppsOfItsTabOffThePageInPageOrder(t *testing.T) {
	for _, tc := range []struct {
		who     string
		headers map[string]string
		want    map[string][]string // the dock's heading id -> its apps; a tab without a dock is not in it
	}{
		{"bob", asBob, map[string][]string{
			"dock-home":  {"Films", "Old", "Manual"},
			"dock-shelf": {"Boxes"},
		}},
		{"alice", asAlice, map[string][]string{
			"dock-home":   {"Films", "Old", "Manual"},
			"dock-shelf":  {"Boxes"},
			"dock-server": {"Console"},
		}},
	} {
		_, page := requestAs(t, dockConfig, "/", tc.headers)
		if got := docks(page); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s's docks: %v, want %v", tc.who, got, tc.want)
		}
	}
}

// The dock is built from the viewer's part of the config alone.
func TestDockNeverHoldsAnotherAudiencesApp(t *testing.T) {
	_, page := requestAs(t, dockConfig, "/", asBob)
	if strings.Contains(page, "Console") || strings.Contains(page, "console.example.com") {
		t.Error("bob's page holds an admin app that is off the page")
	}
}

func TestDockShowsAPersonalAppToItsPersonAlone(t *testing.T) {
	const src = `version: 1
auth:
  mode: forward
  headers: { user: Remote-User }
  trusted_proxies: [127.0.0.1]
audiences:
  alice: { users: [alice] }
  bob: { users: [bob] }
tabs:
  - name: Home
    other_apps: true
    groups:
      - tiles:
          - { name: Photos, url: "https://photos.example.com" }
          - { name: Shared, url: "https://shared.example.com", page: false }
          - { name: Diary, url: "https://diary.example.com", page: false, audiences: [alice] }
`
	for _, tc := range []struct {
		who  string
		want []string
	}{
		{"alice", []string{"Shared", "Diary"}},
		{"bob", []string{"Shared"}},
	} {
		_, page := requestAs(t, src, "/", map[string]string{"Remote-User": tc.who})
		if got := docks(page)["dock-home"]; !slices.Equal(got, tc.want) {
			t.Errorf("%s's dock lists %v, want %v", tc.who, got, tc.want)
		}
		if tc.who == "bob" && strings.Contains(page, "diary.example.com") {
			t.Error("bob's page holds alice's personal app")
		}
	}
}

func TestDockComesAfterTheGroupsWithLinksNoStatusAndAButtonForTheClient(t *testing.T) {
	_, page := requestAs(t, dockConfig, "/", asBob)
	html := withoutBootData(page)
	links := strings.Index(html, "https://wiki.example.com") // the last group of Home ends with it
	dock := strings.Index(html, `<section class="group dock" aria-labelledby="dock-home">`)
	if links < 0 || dock < links {
		t.Fatalf("the dock is not after the groups (the last link at %d, the dock at %d)", links, dock)
	}
	section := html[dock : dock+strings.Index(html[dock:], "</section>")]
	for _, want := range []string{
		`<h2 id="dock-home">Other apps</h2>`,
		`<a class="dock-app" href="https://films.example.com" style="--tile-color: #`,
		`<span class="dock-icon dock-initial" aria-hidden="true">F</span>`,
		`<button class="dock-all" type="button" hidden aria-haspopup="dialog" aria-controls="search" data-tab="Home">`,
		`<span class="dock-all-text">Show all</span> <span class="dock-count">3</span>`,
	} {
		if !strings.Contains(section, want) {
			t.Errorf("the dock lacks %s", want)
		}
	}
	if strings.Contains(section, "data-status-key") || strings.Contains(section, "data-widget-key") {
		t.Error("the dock shows a status or figures")
	}
}

func TestDockOfTheOnlyTabNamesNoTab(t *testing.T) {
	const src = `version: 1
tabs:
  - name: Home
    other_apps: true
    groups:
      - tiles:
          - { name: Photos, url: "https://photos.example.com" }
          - { name: Films, url: "https://films.example.com", page: false }
`
	page := renderPage(t, src)
	if !strings.Contains(page, `<button class="dock-all" type="button" hidden aria-haspopup="dialog" aria-controls="search">`) {
		t.Error("the button of a page with one tab has a tab, or no label")
	}
}

// With one tab on the bar the button opens is:hidden alone, which lists every app the viewer has
// off the page, so it counts those: here the tab Shelf, which has none on the page, is gone.
func TestShowAllOfTheOnlyTabCountsWhatItWillList(t *testing.T) {
	const src = `version: 1
tabs:
  - name: Home
    other_apps: true
    groups:
      - tiles:
          - { name: Photos, url: "https://photos.example.com" }
          - { name: Films, url: "https://films.example.com", page: false }
  - name: Shelf
    groups:
      - tiles:
          - { name: Boxes, url: "https://boxes.example.com", page: false }
`
	page := renderPage(t, src)
	if !strings.Contains(page, `<span class="dock-count">2</span>`) || strings.Contains(page, "data-tab=") {
		t.Error("the dock of the only tab does not count every app off the page, or names a tab")
	}
	if got := docks(page)["dock-home"]; !slices.Equal(got, []string{"Films"}) {
		t.Errorf("the dock lists %v, want its tab's Films", got)
	}
}

func TestTabWithNothingButItsDockStaysOnTheTabBar(t *testing.T) {
	_, page := requestAs(t, dockConfig, "/", asBob)
	html := withoutBootData(page)
	for _, want := range []string{`href="#tab-shelf"`, `<section class="tab" id="tab-shelf"`, "Boxes"} {
		if !strings.Contains(html, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	if strings.Contains(html, "<h2>Storage</h2>") {
		t.Error("the page shows the group of Shelf, which has nothing on the page")
	}
}

func TestTabWithNoAppOffThePageHasNoDock(t *testing.T) {
	_, page := requestAs(t, dockConfig, "/", asBob)
	if strings.Contains(page, `aria-labelledby="dock-server"`) {
		t.Error("bob's Server tab has a dock, with no app of his off the page")
	}
	page = renderPage(t, "version: 1\ntabs:\n  - name: Home\n    other_apps: true\n    groups:\n      - tiles:\n          - { name: Photos, url: \"https://photos.example.com\" }\n")
	if strings.Contains(page, "dock") {
		t.Error("a tab with every app on the page has a dock")
	}
}

// The dock takes no colour, so the tiles keep theirs, and search finds its apps where they are.
func TestDockChangesNoTileAndNoSearchItem(t *testing.T) {
	with := mustConfig(t, strings.Replace(offPageConfig, "  - name: Home\n", "  - name: Home\n    other_apps: true\n", 1))
	without := mustConfig(t, offPageConfig)
	a := newPageView(with, "v1", func(string) string { return "" }, nil, nil)
	b := newPageView(without, "v1", func(string) string { return "" }, nil, nil)
	if !reflect.DeepEqual(a.Boot.Search, b.Boot.Search) {
		t.Errorf("search items with the dock:\n %+v\nwithout:\n %+v", a.Boot.Search, b.Boot.Search)
	}
	if got, want := a.Tabs[0].Groups[0].Tiles[0].Color, b.Tabs[0].Groups[0].Tiles[0].Color; got != want {
		t.Errorf("Photos is %s with the dock, %s without", got, want)
	}
}

var (
	dockSection = regexp.MustCompile(`(?s)<section class="group dock" aria-labelledby="([^"]+)">(.*?)</section>`)
	dockAppName = regexp.MustCompile(`<a class="dock-app" [^>]*>.*?<span class="dock-name">([^<]*)</span>`)
)

// docks is the names in each of the page's docks, in order, by the id of the dock's heading.
func docks(page string) map[string][]string {
	out := map[string][]string{}
	for _, s := range dockSection.FindAllStringSubmatch(page, -1) {
		for _, m := range dockAppName.FindAllStringSubmatch(s[2], -1) {
			out[s[1]] = append(out[s[1]], m[1])
		}
	}
	return out
}
