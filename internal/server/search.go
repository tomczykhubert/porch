package server

import (
	"slices"

	"github.com/tomczykhubert/porch/internal/api"
	"github.com/tomczykhubert/porch/internal/config"
)

// newSearchItems lists what search finds, in page order, tiles off the page included. v and sites
// come from a config already limited to the viewer's audiences, so the list never holds another
// audience's entries.
func newSearchItems(v pageView, sites []config.Site, icon iconURL) []api.SearchItem {
	items := []api.SearchItem{} // [] in JSON, not null, when there is nothing to find
	// One tab has no tab bar to switch with, nor to name where an app is.
	tabBar := len(v.Tabs) > 1
	if tabBar {
		for _, tab := range v.Tabs {
			items = append(items, api.SearchItem{Kind: "tab", Name: tab.Name, URL: "#" + tab.ID})
		}
	}
	for _, tab := range v.Index {
		// A tab that left the tab bar (nothing of it is on the page) is no place to point at.
		fragment := ""
		if tabBar && slices.ContainsFunc(v.Tabs, func(t tabView) bool { return t.ID == tab.ID }) {
			fragment = "#" + tab.ID
		}
		for _, g := range tab.Groups {
			items = appendTileItems(items, g, fragment)
			items = appendLinkItems(items, g, fragment)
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

// appendTileItems gives each tile's item the keys its elements carry on the page.
func appendTileItems(items []api.SearchItem, g groupView, tab string) []api.SearchItem {
	for _, t := range g.Tiles {
		if t.OtherApps != nil {
			continue // the entry is no app: its apps are found where they are
		}
		item := api.SearchItem{
			Kind: "app", Name: t.Name, Description: t.Description, URL: t.URL,
			IconURL: t.Icon.URL, IconDarkURL: t.Icon.DarkURL, Initial: t.Initial, Color: t.Color,
			Tab: tab, Group: g.Name, StatusKey: t.StatusKey, OffPage: t.Off,
		}
		if t.Off {
			item.Status = t.Status // "" when the tile is not monitored
		}
		if t.Widget != nil {
			item.WidgetKey, item.WidgetMore = t.Widget.Key, t.Widget.More
			if t.Off {
				item.WidgetPlaceholder = t.Widget.Fields
			}
		}
		items = append(items, item)
	}
	return items
}

func appendLinkItems(items []api.SearchItem, g groupView, tab string) []api.SearchItem {
	for _, l := range g.Links {
		items = append(items, api.SearchItem{
			Kind: "app", Name: l.Name, URL: l.URL, Tab: tab, Group: g.Name,
			IconURL: l.Icon.URL, IconDarkURL: l.Icon.DarkURL, Initial: initial(l.Name), Color: paletteColor(l.Name, nil),
		})
	}
	return items
}
