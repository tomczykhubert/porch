package config

import (
	"reflect"
	"testing"
)

const withAudiences = `version: 1
audiences:
  admin:
    groups: [admins]
header:
  links:
    - { name: Repo, url: "https://git.example.com", audiences: [admin] }
    - { name: Help, url: "https://help.example.com" }
tabs:
  - name: Home
    groups:
      - name: Media
        tiles:
          - { name: Photos, url: "https://photos.example.com" }
          - { name: Media admin, url: "https://media-admin.example.com", audiences: [admin] }
        links:
          - { name: Uploads, url: "https://uploads.example.com", audiences: [admin] }
      - name: Admin only group
        audiences: [admin]
        tiles:
          - { name: Logs, url: "https://logs.example.com" }
      - name: Only admin tiles
        tiles:
          - { name: Metrics, url: "https://metrics.example.com", audiences: [admin] }
  - name: Server
    audiences: [admin]
    groups:
      - tiles:
          - { name: Hypervisor, url: "https://pve.example.com" }
sites:
  - { name: Shop, url: "https://shop.example.com" }
  - { name: Router, url: "https://192.168.1.1", audiences: [admin] }
`

// names lists what a config shows, level by level, for compact comparisons; a tile's widget
// follows it.
func names(c *Config) []string {
	var out []string
	for _, l := range c.Header.Links {
		out = append(out, "link:"+l.Name)
	}
	for _, tab := range c.Tabs {
		out = append(out, "tab:"+tab.Name)
		for _, g := range tab.Groups {
			out = append(out, "group:"+g.Name)
			for _, t := range g.Tiles {
				out = append(out, "tile:"+t.Name)
				if t.Widget != nil {
					out = append(out, "widget:"+t.Name)
				}
			}
			for _, l := range g.Links {
				out = append(out, "link:"+l.Name)
			}
		}
	}
	for _, s := range c.Sites {
		out = append(out, "site:"+s.Name)
	}
	return out
}

func TestForAudiences(t *testing.T) {
	c := mustParse(t, withAudiences)
	everything := names(c)
	cases := []struct {
		audiences []string
		want      []string
	}{
		{[]string{Everyone}, []string{"link:Help", "tab:Home", "group:Media", "tile:Photos", "site:Shop"}},
		{[]string{Everyone, "admin"}, everything},
	}
	for _, tc := range cases {
		if got := names(c.ForAudiences(tc.audiences)); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%v see %v\nwant %v", tc.audiences, got, tc.want)
		}
	}
	if got := names(c); !reflect.DeepEqual(got, everything) {
		t.Errorf("filtering changed the shared config: %v", got)
	}
}

// withEntriesOfSeveralNames has an entry of several names at every level that takes audiences.
const withEntriesOfSeveralNames = `version: 1
audiences:
  admin: { groups: [admins] }
  family: { groups: [family] }
  coworkers: { groups: [coworkers] }
header:
  links:
    - { name: Ledger, url: "https://ledger.example.com", audiences: [[admin, family]] }
tabs:
  - name: Household
    audiences: [[admin, family]]
    groups:
      - name: Money
        tiles:
          - { name: Budget, url: "https://budget.example.com" }
  - name: Home
    groups:
      - name: Shared
        audiences: [[admin, family], coworkers]
        tiles:
          - { name: Calendar, url: "https://calendar.example.com" }
      - name: Media
        tiles:
          - { name: News, url: "https://news.example.com" }
          - { name: Photos, url: "https://photos.example.com", audiences: [[admin, family]] }
          - { name: Wiki, url: "https://wiki.example.com", audiences: [coworkers, [admin, family]] }
        links:
          - { name: Uploads, url: "https://uploads.example.com", audiences: [[admin, family]] }
sites:
  - { name: Bank, url: "https://bank.example.com", audiences: [[admin, family]] }
`

// A viewer passes an entry of several names only when they are in all of them, at every level.
func TestForAudiencesWithEntriesOfSeveralNames(t *testing.T) {
	c := mustParse(t, withEntriesOfSeveralNames)
	everything := names(c)
	onlyNews := []string{"tab:Home", "group:Media", "tile:News"}
	cases := []struct {
		audiences []string
		want      []string
	}{
		{[]string{Everyone}, onlyNews},
		{[]string{Everyone, "admin"}, onlyNews},
		{[]string{Everyone, "family"}, onlyNews},
		{[]string{Everyone, "admin", "family"}, everything},
		{[]string{Everyone, "coworkers"}, []string{"tab:Home", "group:Shared", "tile:Calendar", "group:Media", "tile:News", "tile:Wiki"}},
	}
	for _, tc := range cases {
		if got := names(c.ForAudiences(tc.audiences)); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%v see %v\nwant %v", tc.audiences, got, tc.want)
		}
	}
	if got := names(c); !reflect.DeepEqual(got, everything) {
		t.Errorf("filtering changed the shared config: %v", got)
	}
}

// withWidgetAudiences has tiles whose figures are for fewer viewers than the tile.
const withWidgetAudiences = `version: 1
audiences:
  admin: { groups: [admins] }
  family: { groups: [family] }
tabs:
  - name: Home
    groups:
      - name: Media
        tiles:
          - name: Photos
            url: "https://photos.example.com"
            audiences: [admin, family]
            widget: { type: immich, url: "http://immich", api_key: { env: K }, audiences: [admin] }
          - name: Budget
            url: "https://budget.example.com"
            audiences: [admin, family]
            widget: { type: paperless, url: "http://paperless", api_key: { env: K }, audiences: [[admin, family]] }
          - name: Requests
            url: "https://requests.example.com"
            widget: { type: seerr, url: "http://seerr", api_key: { env: K } }
`

// A viewer who sees a tile but is outside its widget's audiences gets the tile without the widget.
func TestForAudiencesLeavesAPlainTileWhereTheFiguresAreForOthers(t *testing.T) {
	c := mustParse(t, withWidgetAudiences)
	everything := names(c)
	cases := []struct {
		audiences []string
		want      []string
	}{
		{[]string{Everyone}, []string{"tab:Home", "group:Media", "tile:Requests", "widget:Requests"}},
		{[]string{Everyone, "family"}, []string{"tab:Home", "group:Media", "tile:Photos", "tile:Budget", "tile:Requests", "widget:Requests"}},
		{[]string{Everyone, "admin"}, []string{"tab:Home", "group:Media", "tile:Photos", "widget:Photos", "tile:Budget", "tile:Requests", "widget:Requests"}},
		{[]string{Everyone, "admin", "family"}, everything},
	}
	for _, tc := range cases {
		if got := names(c.ForAudiences(tc.audiences)); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%v see %v\nwant %v", tc.audiences, got, tc.want)
		}
	}
	if got := names(c); !reflect.DeepEqual(got, everything) {
		t.Errorf("filtering changed the shared config: %v", got)
	}
	if got := c.Tabs[0].Groups[0].Tiles[0].Widget.Audiences(); !reflect.DeepEqual(got, AudienceList{{"admin"}}) {
		t.Errorf("filtering changed the shared widget's audiences: %v", got)
	}
}

// An entry of an audiences list is the names a viewer must all be in; the list lets a viewer
// through when one of its entries does.
func TestAudienceListAdmits(t *testing.T) {
	cases := []struct {
		name   string
		list   AudienceList
		viewer []string
		want   bool
	}{
		{"no list admits anyone", nil, []string{Everyone}, true},
		{"a viewer in the one name", AudienceList{{"admin"}}, []string{Everyone, "admin"}, true},
		{"a viewer outside the one name", AudienceList{{"admin"}}, []string{Everyone}, false},
		{"a viewer in only one of an entry's names", AudienceList{{"admin", "family"}}, []string{Everyone, "admin"}, false},
		{"a viewer in all of an entry's names", AudienceList{{"admin", "family"}}, []string{Everyone, "admin", "family"}, true},
		{"a viewer in another entry", AudienceList{{"admin", "family"}, {"coworkers"}}, []string{Everyone, "coworkers"}, true},
		{"everyone, written out", AudienceList{{Everyone}}, []string{Everyone}, true},
		{"an empty entry admits no one", AudienceList{{}}, []string{Everyone, "admin"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.list.Admits(tc.viewer); got != tc.want {
				t.Errorf("%v admits %v: %v, want %v", tc.list, tc.viewer, got, tc.want)
			}
		})
	}
}

func TestOverlaps(t *testing.T) {
	if !Overlaps([]string{"a", "b"}, []string{"c", "b"}) || Overlaps([]string{"a"}, []string{"b"}) || Overlaps(nil, []string{"a"}) {
		t.Error("Overlaps is wrong")
	}
}
