package server

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/tomczykhubert/porch/internal/api"
)

const searchConfig = `version: 1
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
      - tiles:
          - { name: Photos, description: Family photos, url: "https://photos.example.com" }
          - { name: Console, url: "https://console.example.com", audiences: [admin] }
        links:
          - { name: Wiki, url: "https://wiki.example.com" }
          - { name: Code, url: "https://code.example.com", audiences: [admin] }
sites:
  - { name: Shop, description: marketplace, url: "https://shop.example.com" }
  - { name: Router, url: "http://192.168.1.1", audiences: [admin] }
`

// bootData reads the boot data embedded in a page.
func bootData(t *testing.T, page string) api.BootData {
	t.Helper()
	const open = `<script type="application/json" id="porch-boot">`
	start := strings.Index(page, open)
	end := strings.Index(page[start:], "</script>")
	if start < 0 || end < 0 {
		t.Fatal("the page has no boot data")
	}
	var boot api.BootData
	if err := json.Unmarshal([]byte(page[start+len(open):start+end]), &boot); err != nil {
		t.Fatal(err)
	}
	return boot
}

// found lists the kind and name of each search item, in order.
func found(items []api.SearchItem) []string {
	var out []string
	for _, it := range items {
		out = append(out, it.Kind+" "+it.Name)
	}
	return out
}

func TestSearchFindsWhatTheViewerMaySee(t *testing.T) {
	cases := []struct {
		user, groups string
		want         []string
	}{
		{"alice", "admins", []string{"app Photos", "app Console", "app Wiki", "app Code", "site Shop", "site Router"}},
		{"bob", "users", []string{"app Photos", "app Wiki", "site Shop"}},
	}
	for _, c := range cases {
		_, page := requestAs(t, searchConfig, "/", map[string]string{"Remote-User": c.user, "Remote-Groups": c.groups})
		if got := found(bootData(t, page).Search); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s finds %v, want %v", c.user, got, c.want)
		}
		if c.user == "bob" && (strings.Contains(page, "console.example.com") || strings.Contains(page, "192.168.1.1")) {
			t.Error("bob's page holds an admin entry")
		}
		if strings.Contains(page, `href="https://shop.example.com"`) {
			t.Error("a hidden site is shown on the page")
		}
	}
}

func TestSearchItemCarriesWhatARowShows(t *testing.T) {
	_, page := requestAs(t, searchConfig, "/", map[string]string{"Remote-User": "bob", "Remote-Groups": "users"})
	items := bootData(t, page).Search
	photos := items[0]
	if photos.Description != "Family photos" || photos.URL != "https://photos.example.com" || photos.Initial != "P" || photos.Color == "" {
		t.Errorf("Photos: %+v", photos)
	}
	if shop := items[2]; shop.Description != "marketplace" || shop.Initial != "S" || shop.Color == "" {
		t.Errorf("Shop: %+v", shop)
	}
}

func TestSearchWithNothingToFindIsAnEmptyList(t *testing.T) {
	page := renderPage(t, "version: 1\n")
	if !strings.Contains(page, `"search":[]`) {
		t.Error(`boot data should hold "search":[] when there is nothing to find`)
	}
}

const searchTabsConfig = `version: 1
auth:
  mode: forward
  headers: { user: Remote-User, groups: Remote-Groups }
  trusted_proxies: [127.0.0.1]
audiences:
  admin:
    groups: [admins]
tabs:
  - name: Home
    groups: [{ links: [{ name: Wiki, url: "https://wiki.example.com" }] }]
  - name: Server room
    audiences: [admin]
    groups: [{ links: [{ name: Code, url: "https://code.example.com" }] }]
  - name: Zdjęcia
    groups: [{ links: [{ name: Photos, url: "https://photos.example.com" }] }]
`

func TestSearchOffersTheViewersTabs(t *testing.T) {
	cases := []struct {
		name, groups string
		want         []string
	}{
		{"admins see every tab", "admins", []string{"tab Home", "tab Server room", "tab Zdjęcia"}},
		{"others see only theirs", "users", []string{"tab Home", "tab Zdjęcia"}},
	}
	for _, c := range cases {
		_, page := requestAs(t, searchTabsConfig, "/", map[string]string{"Remote-User": "u", "Remote-Groups": c.groups})
		var tabs []api.SearchItem
		for _, it := range bootData(t, page).Search {
			if it.Kind == "tab" {
				tabs = append(tabs, it)
			}
		}
		if got := found(tabs); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: offers %v, want %v", c.name, got, c.want)
		}
		if len(tabs) == 0 {
			t.Fatalf("%s: no tabs offered", c.name)
		}
		if got := tabs[len(tabs)-1].URL; got != "#tab-zdjęcia" {
			t.Errorf("%s: a tab's address is %q, want the fragment the tab bar links to", c.name, got)
		}
		if c.groups == "users" && strings.Contains(page, "Server room") {
			t.Errorf("%s: the page holds another audience's tab", c.name)
		}
	}
}

func TestSearchOffersNoTabsWithOneTab(t *testing.T) {
	_, page := requestAs(t, searchConfig, "/", map[string]string{"Remote-User": "bob", "Remote-Groups": "users"})
	for _, it := range bootData(t, page).Search {
		if it.Kind == "tab" {
			t.Errorf("a page without a tab bar offers the tab %q", it.Name)
		}
	}
}
