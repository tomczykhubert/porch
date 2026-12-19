package server

import (
	"github.com/tomczykhubert/porch/internal/api"
	"github.com/tomczykhubert/porch/internal/config"
)

// newSearchItems lists what search finds, in page order. v and sites come from a config already
// limited to the viewer's audiences, so the list never holds another audience's entries.
func newSearchItems(v pageView, sites []config.Site, icon iconURL) []api.SearchItem {
	items := []api.SearchItem{} // [] in JSON, not null, when there is nothing to find
	if len(v.Tabs) > 1 {        // one tab has no tab bar to switch with
		for _, tab := range v.Tabs {
			items = append(items, api.SearchItem{Kind: "tab", Name: tab.Name, URL: "#" + tab.ID})
		}
	}
	for _, tab := range v.Tabs {
		for _, g := range tab.Groups {
			for _, t := range g.Tiles {
				items = append(items, api.SearchItem{
					Kind: "app", Name: t.Name, Description: t.Description, URL: t.URL,
					IconURL: t.Icon.URL, IconDarkURL: t.Icon.DarkURL, Initial: t.Initial, Color: t.Color,
				})
			}
			items = appendLinkItems(items, g.Links)
		}
	}
	for _, s := range sites {
		ic := iconFor(s.Icon, icon)
		items = append(items, api.SearchItem{
			Kind: "site", Name: s.Name, Description: s.Description, URL: string(s.URL),
			IconURL: ic.URL, IconDarkURL: ic.DarkURL, Initial: initial(s.Name), Color: paletteColor(s.Name, nil),
		})
	}
	return items
}

func appendLinkItems(items []api.SearchItem, links []linkView) []api.SearchItem {
	for _, l := range links {
		items = append(items, api.SearchItem{
			Kind: "app", Name: l.Name, URL: l.URL,
			IconURL: l.Icon.URL, IconDarkURL: l.Icon.DarkURL, Initial: initial(l.Name), Color: paletteColor(l.Name, nil),
		})
	}
	return items
}
