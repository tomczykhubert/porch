package server

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/tomczykhubert/porch/internal/api"
	"github.com/tomczykhubert/porch/internal/config"
)

// pageView is what the page template renders: the config's tabs, groups and tiles, ready to
// print. Building it is separate from rendering so it can be tested without HTML.
type pageView struct {
	Boot api.BootData
	Tabs []tabView
}

type tabView struct {
	ID     string // the panel's element id, from the name so links survive reordering (#tab-home)
	Name   string
	Groups []groupView
}

type groupView struct {
	Name  string
	Tiles []tileView
}

type tileView struct {
	Name        string
	Description string
	URL         string
	Initial     string // shown in place of an icon until icons are served
	Color       string // tint from the config, "" for the default
}

func newPageView(cfg *config.Config, version string) pageView {
	v := pageView{Boot: api.BootData{Version: version, Locale: cfg.Locale}}
	for _, t := range cfg.Tabs {
		tab := tabView{ID: "tab-" + config.Slug(t.Name), Name: t.Name}
		for _, g := range t.Groups {
			group := groupView{Name: g.Name}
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

// initial is the first letter of a name, upper-cased ("immich" -> "I", "łódź" -> "Ł").
func initial(name string) string {
	r, _ := utf8.DecodeRuneInString(strings.TrimSpace(name))
	if r == utf8.RuneError {
		return ""
	}
	return string(unicode.ToUpper(r))
}
