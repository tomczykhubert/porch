package server

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/tomczykhubert/porch/internal/api"
)

const offPageConfig = `version: 1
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
          - { name: Films, url: "https://films.example.com", page: false }
      - name: Archive
        tiles:
          - { name: Old, url: "https://old.example.com", page: false }
      - name: Docs
        tiles:
          - { name: Manual, url: "https://manual.example.com", page: false }
        links:
          - { name: Wiki, url: "https://wiki.example.com" }
  - name: Shelf
    groups:
      - name: Storage
        tiles:
          - { name: Boxes, url: "https://boxes.example.com", page: false }
  - name: Server
    groups:
      - tiles:
          - { name: Hypervisor, url: "https://pve.example.com" }
          - { name: Console, url: "https://console.example.com", page: false, audiences: [admin] }
`

var (
	asBob   = map[string]string{"Remote-User": "bob", "Remote-Groups": "users"}
	asAlice = map[string]string{"Remote-User": "alice", "Remote-Groups": "admins"}
)

func TestPageLeavesOutTilesOffThePageAndGroupsAndTabsWithNothingLeft(t *testing.T) {
	_, page := requestAs(t, offPageConfig, "/", asBob)
	html := withoutBootData(page)
	for _, gone := range []string{"Films", "<h2>Archive</h2>", "Old", "Manual", "Shelf", "<h2>Storage</h2>", "Boxes", "Console"} {
		if strings.Contains(html, gone) {
			t.Errorf("the page still has %q", gone)
		}
	}
	for _, kept := range []string{"Photos", "<h2>Media</h2>", "<h2>Docs</h2>", "Wiki", `href="#tab-home"`, `href="#tab-server"`} {
		if !strings.Contains(html, kept) {
			t.Errorf("the page lacks %q", kept)
		}
	}
}

// withoutBootData is the page's HTML as the viewer sees it: the search index holds what is off it.
func withoutBootData(page string) string {
	start := strings.Index(page, `id="porch-boot">`)
	end := start + strings.Index(page[start:], "</script>")
	return page[:start] + page[end:]
}

func searchItem(t *testing.T, page, name string) api.SearchItem {
	t.Helper()
	for _, it := range bootData(t, page).Search {
		if it.Name == name {
			return it
		}
	}
	t.Fatalf("search has no %q", name)
	return api.SearchItem{}
}

func TestSearchMarksTilesOffThePage(t *testing.T) {
	_, page := requestAs(t, offPageConfig, "/", asBob)
	for name, want := range map[string]bool{"Photos": false, "Wiki": false, "Films": true, "Old": true, "Hypervisor": false} {
		if got := searchItem(t, page, name).OffPage; got != want {
			t.Errorf("%s: OffPage is %v, want %v", name, got, want)
		}
	}
}

func TestSearchStillFindsTilesOffThePage(t *testing.T) {
	_, page := requestAs(t, offPageConfig, "/", asBob)
	var got []api.SearchItem
	for _, it := range bootData(t, page).Search {
		got = append(got, api.SearchItem{Kind: it.Kind, Name: it.Name, Tab: it.Tab, Group: it.Group})
	}
	want := []api.SearchItem{
		{Kind: "tab", Name: "Home"},
		{Kind: "tab", Name: "Server"},
		{Kind: "app", Name: "Photos", Tab: "#tab-home", Group: "Media"},
		{Kind: "app", Name: "Films", Tab: "#tab-home", Group: "Media"},
		{Kind: "app", Name: "Old", Tab: "#tab-home", Group: "Archive"},
		{Kind: "app", Name: "Manual", Tab: "#tab-home", Group: "Docs"},
		{Kind: "app", Name: "Wiki", Tab: "#tab-home", Group: "Docs"},
		{Kind: "app", Name: "Boxes", Group: "Storage"}, // its tab is off the bar: nothing to point at
		{Kind: "app", Name: "Hypervisor", Tab: "#tab-server"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("search items:\n got  %+v\n want %+v", got, want)
	}
}

func TestTilesOffThePageFollowAudiences(t *testing.T) {
	_, page := requestAs(t, offPageConfig, "/", asAlice)
	if !strings.Contains(page, `"name":"Console"`) {
		t.Error("the admin's search lacks a tile that is off the page")
	}
	_, page = requestAs(t, offPageConfig, "/", asBob)
	if strings.Contains(page, "Console") || strings.Contains(page, "console.example.com") {
		t.Error("bob's page holds an admin tile that is off the page")
	}
}

func TestPageWithOneTabLeftHasNoTabBarAndNoTabResults(t *testing.T) {
	src := strings.Replace(offPageConfig, `{ name: Hypervisor, url: "https://pve.example.com" }`, `{ name: Hypervisor, url: "https://pve.example.com", page: false }`, 1)
	_, page := requestAs(t, src, "/", asBob)
	if strings.Contains(page, `class="tab-bar"`) {
		t.Error("one tab is left and the page has a tab bar")
	}
	for _, it := range bootData(t, page).Search {
		if it.Kind == "tab" || it.Tab != "" {
			t.Errorf("search item %+v points at a tab", it)
		}
	}
}

// A tile off the page is no partner in a row where a widget tile takes the row, so it must not
// decide which plain tile is alone.
func TestTileOffThePageIsNoPartnerInTheGrid(t *testing.T) {
	const src = `version: 1
tabs:
  - name: Home
    groups:
      - tiles:
          - { name: W, url: "https://w.example.com", widget: { type: immich, url: "https://i.example.com", api_key: { env: K } } }
          - { name: A, url: "https://a.example.com" }
          - { name: B, url: "https://b.example.com", page: false }
          - { name: C, url: "https://c.example.com" }
`
	cfg := mustConfig(t, src)
	key := widgetKey(cfg, "Home", "", cfg.Tabs[0].Groups[0].Tiles[0])
	v := newPageView(cfg, "v1", func(string) string { return "" }, nil, map[string][]api.WidgetField{key: nil})
	for _, tile := range v.Tabs[0].Groups[0].Tiles {
		if tile.Lone {
			t.Errorf("%s is alone, but A and C are a pair", tile.Name)
		}
	}
}

func TestWidgetsOfTilesOffThePageAreNotFetched(t *testing.T) {
	immich, hits := fakeImmich(t, false)
	src := strings.Replace(widgetConfig(immich.URL, false), "monitor: false", "monitor: false\n            page: false", 1)
	srv, _ := widgetServer(t, src, map[string]string{"IMMICH_KEY": immichKey}, nil, &bytes.Buffer{})
	if got := askWidgets(t, srv); len(got) != 0 {
		t.Errorf("/api/widgets answers %v, want nothing for a tile nobody sees", got)
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("%d requests to the app, want none", n)
	}
	page := askAs(t, srv, "/", "alice", "admins")
	if strings.Contains(page, "data-widget-key") {
		t.Error("the page shows a widget that is off the page")
	}
	if key := searchItem(t, page, "Photos").WidgetKey; key == "" {
		t.Error("the tile's search item lost its widget key")
	}
}
