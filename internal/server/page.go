package server

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/tomczykhubert/porch/internal/api"
	"github.com/tomczykhubert/porch/internal/config"
)

// pageView is what the page template renders: the config's tabs, groups, tiles and shortcuts,
// ready to print. Building it is separate from rendering so it can be tested without HTML.
type pageView struct {
	Boot        api.BootData
	HeaderLinks []linkView
	Tabs        []tabView
}

type tabView struct {
	ID     string // the panel's element id, from the name so links survive reordering (#tab-home)
	Name   string
	Groups []groupView
}

type groupView struct {
	Name  string
	Tiles []tileView
	Links []linkView
}

type tileView struct {
	Name        string
	Description string
	URL         string
	Initial     string // shown in place of an icon until icons are served
	Color       string // tint from the config, "" for the default
}

// linkView is a shortcut: a small link in a group or the top bar.
type linkView struct {
	Name string
	URL  string
}

func newPageView(cfg *config.Config, version string) pageView {
	v := pageView{
		Boot:        api.BootData{Version: version, Locale: cfg.Locale},
		HeaderLinks: newLinkViews(cfg.Header.Links),
	}
	for _, t := range cfg.Tabs {
		tab := tabView{ID: "tab-" + config.Slug(t.Name), Name: t.Name}
		for _, g := range t.Groups {
			group := groupView{Name: g.Name, Links: newLinkViews(g.Links)}
			for _, tile := range g.Tiles {
				group.Tiles = append(group.Tiles, newTileView(tile))
			}
			tab.Groups = append(tab.Groups, group)
		}
		v.Tabs = append(v.Tabs, tab)
	}
	return v
}

func newTileView(t config.Tile) tileView {
	return tileView{
		Name:        t.Name,
		Description: t.Description,
		URL:         string(t.URL),
		Initial:     initial(t.Name),
		Color:       t.Color,
	}
}

func newLinkViews(links []config.Link) []linkView {
	var out []linkView
	for _, l := range links {
		out = append(out, linkView{Name: l.Name, URL: string(l.URL)})
	}
	return out
}

// initial is the first letter of a name, upper-cased ("immich" -> "I", "łódź" -> "Ł").
func initial(name string) string {
	r, _ := utf8.DecodeRuneInString(strings.TrimSpace(name))
	if r == utf8.RuneError {
		return ""
	}
	return string(unicode.ToUpper(r))
}
