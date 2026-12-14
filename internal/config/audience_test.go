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

// names lists what a config shows, level by level, for compact comparisons.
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
