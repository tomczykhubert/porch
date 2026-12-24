package server

import (
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// otherAppsConfig is offPageConfig with the Other apps button on every tab.
var otherAppsConfig = strings.NewReplacer(
	"  - name: Home\n", "  - name: Home\n    other_apps: true\n",
	"  - name: Shelf\n", "  - name: Shelf\n    other_apps: true\n",
	"  - name: Server\n", "  - name: Server\n    other_apps: true\n",
).Replace(offPageConfig)

// button is what a tab's Other apps button holds: the initials of its icons (the apps in these
// configs have no icon files), the number it shows and the tab it names.
type button struct {
	Icons string
	Count int
	Tab   string
}

func TestOtherAppsButtonHoldsTheViewersAppsOfItsTabOffThePage(t *testing.T) {
	for _, tc := range []struct {
		who     string
		headers map[string]string
		want    map[string]button // by the tab's panel id; a tab without a button is not in it
	}{
		{"bob", asBob, map[string]button{
			"tab-home":  {"FOM", 3, "Home"},
			"tab-shelf": {"B", 1, "Shelf"},
		}},
		{"alice", asAlice, map[string]button{
			"tab-home":   {"FOM", 3, "Home"},
			"tab-shelf":  {"B", 1, "Shelf"},
			"tab-server": {"C", 1, "Server"},
		}},
	} {
		_, page := requestAs(t, otherAppsConfig, "/", tc.headers)
		if got := otherAppsButtons(page); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s's buttons: %v, want %v", tc.who, got, tc.want)
		}
	}
}

// The button is built from the viewer's part of the config alone.
func TestOtherAppsButtonNeverHoldsAnotherAudiencesApp(t *testing.T) {
	_, page := requestAs(t, otherAppsConfig, "/", asBob)
	if strings.Contains(page, "Console") || strings.Contains(page, "console.example.com") {
		t.Error("bob's page holds an admin app that is off the page")
	}
}

func TestOtherAppsButtonShowsAPersonalAppToItsPersonAlone(t *testing.T) {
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
		want button
	}{
		{"alice", button{"SD", 2, ""}},
		{"bob", button{"S", 1, ""}},
	} {
		_, page := requestAs(t, src, "/", map[string]string{"Remote-User": tc.who})
		if got := otherAppsButtons(page)["tab-home"]; got != tc.want {
			t.Errorf("%s's button holds %v, want %v", tc.who, got, tc.want)
		}
		if tc.who == "bob" && strings.Contains(page, "diary.example.com") {
			t.Error("bob's page holds alice's personal app")
		}
	}
}

func TestOtherAppsButtonStacksFourIconsAndCountsAll(t *testing.T) {
	page := renderPage(t, `version: 1
tabs:
  - name: Home
    other_apps: true
    groups:
      - tiles:
          - { name: Photos, url: "https://photos.example.com" }
          - { name: Alpha, url: "https://a.example.com", page: false }
          - { name: Beta, url: "https://b.example.com", page: false }
          - { name: Gamma, url: "https://c.example.com", page: false }
          - { name: Delta, url: "https://d.example.com", page: false }
          - { name: Epsilon, url: "https://e.example.com", page: false }
          - { name: Zeta, url: "https://f.example.com", page: false }
`)
	if got, want := otherAppsButtons(page)["tab-home"], (button{"ABGD", 6, ""}); got != want {
		t.Errorf("the button holds %v, want %v", got, want)
	}
}

func TestOtherAppsButtonIsHiddenForTheScriptAndNamedByItsWords(t *testing.T) {
	_, page := requestAs(t, otherAppsConfig, "/", asBob)
	html := withoutBootData(page)
	for _, want := range []string{
		`<button class="other-apps" type="button" hidden aria-haspopup="dialog" aria-controls="search" data-tab="Home">`,
		`<span class="other-apps-text">Other apps</span> <span class="other-apps-count">3</span>`,
		`<span class="other-apps-chevron" aria-hidden="true">›</span>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
	if strings.Contains(html, "Show all") {
		t.Error("the page holds the old dock's words")
	}
	// Every id is unique: the button takes none, and the tabs' ids are not repeated.
	seen := map[string]bool{}
	for _, m := range regexp.MustCompile(` id="([^"]+)"`).FindAllStringSubmatch(html, -1) {
		if seen[m[1]] {
			t.Errorf("the id %q is used twice", m[1])
		}
		seen[m[1]] = true
	}
}

// The button is the last thing in its tab, so the keyboard reaches it after the tab's content.
func TestOtherAppsButtonComesAfterTheTabsGroups(t *testing.T) {
	_, page := requestAs(t, otherAppsConfig, "/", asBob)
	html := withoutBootData(page)
	home := html[strings.Index(html, `<section class="tab" id="tab-home"`):strings.Index(html, `<section class="tab" id="tab-shelf"`)]
	wiki := strings.Index(home, "https://wiki.example.com") // the last link of the last group of Home
	button := strings.Index(home, `<button class="other-apps"`)
	if wiki < 0 || button < wiki {
		t.Fatalf("the button is not after the groups (the last link at %d, the button at %d)", wiki, button)
	}
	if strings.Contains(home[button:], "<section") || strings.Contains(home[button:], "<a ") {
		t.Error("something follows the button in its tab")
	}
}

func TestOtherAppsButtonOfTheOnlyTabNamesNoTab(t *testing.T) {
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
	if !strings.Contains(page, `<button class="other-apps" type="button" hidden aria-haspopup="dialog" aria-controls="search">`) {
		t.Error("the button of a page with one tab has a tab, or no label")
	}
}

// With one tab on the bar the button opens is:hidden alone, which lists every app the viewer has
// off the page, so it counts those: here the tab Shelf, which has none on the page, is gone.
func TestOtherAppsButtonOfTheOnlyTabCountsWhatItWillList(t *testing.T) {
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
	if got, want := otherAppsButtons(page)["tab-home"], (button{"F", 2, ""}); got != want || strings.Contains(page, "data-tab=") {
		t.Errorf("the button of the only tab holds %v, want %v, and names no tab", got, want)
	}
}

func TestTabWithNothingButItsButtonStaysOnTheTabBar(t *testing.T) {
	_, page := requestAs(t, otherAppsConfig, "/", asBob)
	html := withoutBootData(page)
	for _, want := range []string{`href="#tab-shelf"`, `<section class="tab" id="tab-shelf"`} {
		if !strings.Contains(html, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	if strings.Contains(html, "<h2>Storage</h2>") {
		t.Error("the page shows the group of Shelf, which has nothing on the page")
	}
}

func TestTabWithNoAppOffThePageHasNoButton(t *testing.T) {
	_, page := requestAs(t, otherAppsConfig, "/", asBob)
	if _, ok := otherAppsButtons(page)["tab-server"]; ok {
		t.Error("bob's Server tab has a button, with no app of his off the page")
	}
	page = renderPage(t, "version: 1\ntabs:\n  - name: Home\n    other_apps: true\n    groups:\n      - tiles:\n          - { name: Photos, url: \"https://photos.example.com\" }\n")
	if strings.Contains(page, "other-apps") {
		t.Error("a tab with every app on the page has a button")
	}
}

// The button takes no colour, so the tiles keep theirs, and search finds its apps where they are.
func TestOtherAppsButtonChangesNoTileAndNoSearchItem(t *testing.T) {
	with := mustConfig(t, strings.Replace(offPageConfig, "  - name: Home\n", "  - name: Home\n    other_apps: true\n", 1))
	without := mustConfig(t, offPageConfig)
	a := newPageView(with, "v1", func(string) string { return "" }, nil, nil)
	b := newPageView(without, "v1", func(string) string { return "" }, nil, nil)
	if !reflect.DeepEqual(a.Boot.Search, b.Boot.Search) {
		t.Errorf("search items with the button:\n %+v\nwithout:\n %+v", a.Boot.Search, b.Boot.Search)
	}
	if got, want := a.Tabs[0].Groups[0].Tiles[0].Color, b.Tabs[0].Groups[0].Tiles[0].Color; got != want {
		t.Errorf("Photos is %s with the button, %s without", got, want)
	}
}

var (
	otherButton  = regexp.MustCompile(`(?s)<button class="other-apps"[^>]*?(?: data-tab="([^"]*)")?>(.*?)</button>`)
	otherInitial = regexp.MustCompile(`<span class="other-apps-icon other-apps-initial"[^>]*>([^<]*)</span>`)
	otherCount   = regexp.MustCompile(`<span class="other-apps-count">(\d+)</span>`)
)

// otherAppsButtons is the button of each tab of the page, by the id of the tab's panel.
func otherAppsButtons(page string) map[string]button {
	html := withoutBootData(page)
	out := map[string]button{}
	starts := regexp.MustCompile(`<section class="tab" id="([^"]+)"`).FindAllStringSubmatchIndex(html, -1)
	for i, s := range starts {
		end := len(html)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		m := otherButton.FindStringSubmatch(html[s[0]:end])
		if m == nil {
			continue
		}
		b := button{Tab: m[1]}
		for _, in := range otherInitial.FindAllStringSubmatch(m[2], -1) {
			b.Icons += in[1]
		}
		b.Count, _ = strconv.Atoi(otherCount.FindStringSubmatch(m[2])[1])
		out[html[s[2]:s[3]]] = b
	}
	return out
}
