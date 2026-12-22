package server

import (
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// offPageConfig with the Other apps entry after Photos.
var otherAppsConfig = strings.Replace(offPageConfig,
	`          - { name: Photos, url: "https://photos.example.com" }`,
	"          - { name: Photos, url: \"https://photos.example.com\" }\n          - other_apps: {}", 1)

func TestOtherAppsEntryListsTheViewersAppsOffThePageInPageOrder(t *testing.T) {
	for _, tc := range []struct {
		who     string
		headers map[string]string
		want    []string
	}{
		{"bob", asBob, []string{"Films", "Old", "Manual", "Boxes"}},
		{"alice", asAlice, []string{"Films", "Old", "Manual", "Boxes", "Console"}},
	} {
		_, page := requestAs(t, otherAppsConfig, "/", tc.headers)
		if got := otherApps(t, page); !slices.Equal(got, tc.want) {
			t.Errorf("%s's entry lists %v, want %v", tc.who, got, tc.want)
		}
	}
}

// The entry is built from the viewer's part of the config alone.
func TestOtherAppsEntryNeverHoldsAnotherAudiencesApp(t *testing.T) {
	_, page := requestAs(t, otherAppsConfig, "/", asBob)
	if strings.Contains(page, "Console") || strings.Contains(page, "console.example.com") {
		t.Error("bob's page holds an admin app that is off the page")
	}
}

func TestOtherAppsEntryShowsAPersonalAppToItsPersonAlone(t *testing.T) {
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
    groups:
      - tiles:
          - { name: Photos, url: "https://photos.example.com" }
          - other_apps: {}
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
		if got := otherApps(t, page); !slices.Equal(got, tc.want) {
			t.Errorf("%s's entry lists %v, want %v", tc.who, got, tc.want)
		}
		if tc.who == "bob" && strings.Contains(page, "diary.example.com") {
			t.Error("bob's page holds alice's personal app")
		}
	}
}

func TestOtherAppsEntryIsPlacedWhereTheListSaysWithLinksAndNoStatus(t *testing.T) {
	_, page := requestAs(t, otherAppsConfig, "/", asBob)
	html := withoutBootData(page)
	photos := strings.Index(html, "https://photos.example.com")
	entry := strings.Index(html, `<li class="other-apps-cell">
<section class="card other-apps" aria-labelledby="other-apps-title">`)
	if photos < 0 || entry < photos {
		t.Fatalf("the entry is not after Photos (Photos at %d, the entry at %d)", photos, entry)
	}
	section := html[entry : entry+strings.Index(html[entry:], "</section>")]
	for _, want := range []string{
		`<h3 id="other-apps-title">Other apps</h3>`,
		`<a class="other-app" href="https://films.example.com" style="--tile-color: #`,
		`<span class="other-app-icon other-app-initial" aria-hidden="true">F</span>`,
		`<li class="other-apps-more" hidden><button class="other-app" type="button" aria-haspopup="dialog" aria-controls="search">`,
	} {
		if !strings.Contains(section, want) {
			t.Errorf("the entry lacks %s", want)
		}
	}
	if strings.Contains(section, "data-status-key") || strings.Contains(section, "data-widget-key") {
		t.Error("the entry shows a status or figures")
	}
	if bootData(t, page).Labels["other_apps.show_more"] != "{n} more: show the other apps" {
		t.Error("the boot data lacks the name of +N")
	}
}

func TestOtherAppsEntryWithNoAppIsNotRenderedNorIsAGroupOfItAlone(t *testing.T) {
	const src = `version: 1
tabs:
  - name: Home
    groups:
      - name: Media
        tiles:
          - { name: Photos, url: "https://photos.example.com" }
      - name: Rest
        tiles:
          - other_apps: {}
`
	page := renderPage(t, src)
	if strings.Contains(page, "other-apps") || strings.Contains(page, "<h2>Rest</h2>") {
		t.Error("the page shows an entry with no app, or its group")
	}
	page = renderPage(t, strings.Replace(src, `"https://photos.example.com" }`, `"https://photos.example.com", page: false }`, 1))
	if !strings.Contains(page, "<h2>Rest</h2>") || !strings.Contains(page, `class="card other-apps"`) {
		t.Error("a group with the entry alone is not shown while the entry has an app")
	}
}

// The entry takes no colour, so the tiles around it keep theirs, and search finds its apps where
// they are, not the entry.
func TestOtherAppsEntryChangesNoTileAndIsNoSearchItem(t *testing.T) {
	with := mustConfig(t, otherAppsConfig)
	without := mustConfig(t, offPageConfig)
	a := newPageView(with, "v1", func(string) string { return "" }, nil, nil)
	b := newPageView(without, "v1", func(string) string { return "" }, nil, nil)
	if !reflect.DeepEqual(a.Boot.Search, b.Boot.Search) {
		t.Errorf("search items with the entry:\n %+v\nwithout:\n %+v", a.Boot.Search, b.Boot.Search)
	}
	if got, want := a.Tabs[0].Groups[0].Tiles[0].Color, b.Tabs[0].Groups[0].Tiles[0].Color; got != want {
		t.Errorf("Photos is %s with the entry, %s without", got, want)
	}
}

func TestTileBeforeTheEntryCarriesItsFillClasses(t *testing.T) {
	const src = `version: 1
tabs:
  - name: Home
    groups:
      - tiles:
          - { name: A, url: "https://a.example.com" }
          - { name: B, url: "https://b.example.com" }
          - { name: C, url: "https://c.example.com" }
          - other_apps: {}
          - { name: D, url: "https://d.example.com", page: false }
`
	page := renderPage(t, src)
	if !strings.Contains(page, `<li class="row-wide fill-2 fill-4">
          <a class="tile card tile-lone" href="https://c.example.com"`) {
		t.Error("C, before the entry, does not fill the holes at two and four columns")
	}
}

var otherAppName = regexp.MustCompile(`<a class="other-app" [^>]*>.*?<span class="other-app-name">([^<]*)</span>`)

// otherApps is the names in the page's Other apps entry, in order.
func otherApps(t *testing.T, page string) []string {
	t.Helper()
	var names []string
	for _, m := range otherAppName.FindAllStringSubmatch(page, -1) {
		names = append(names, m[1])
	}
	return names
}
