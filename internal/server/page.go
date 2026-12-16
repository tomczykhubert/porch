package server

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/tomczykhubert/porch/internal/api"
	"github.com/tomczykhubert/porch/internal/config"
	"github.com/tomczykhubert/porch/internal/i18n"
	"github.com/tomczykhubert/porch/internal/status"
)

// pageView is what the page template renders: the config's tabs, groups, tiles and shortcuts,
// ready to print. Building it is separate from rendering so it can be tested without HTML.
type pageView struct {
	Boot            api.BootData
	Theme           string           // system, dark or light: the default theme from the config
	ThemeSwitch     *themeSwitchView // nil when the config hides the switch
	HasWeather      bool             // the config has a place: the clock card shows the weather
	HasStatusGlyphs bool             // some tile has a status label or a widget (its warning glyph)
	HeaderLinks     []linkView
	Tabs            []tabView
	Search          searchView
	CSSURL          string // the client files' versioned addresses (assetIndex.URL)
	JSURL           string
	FaviconURL      string // the tab icon as SVG, which follows the browser's colour scheme
	FaviconPNGURL   string // the tab icon for browsers that show no SVG icon
	AppIconURL      string // the icon on a phone's home screen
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
	Icon        iconView
	StatusKey   string      // names the tile's status for the client; "" when not monitored
	Status      string      // up, down or unknown
	StatusLabel string      // the status in words (tooltip, screen readers), or a lone warning glyph's tooltip
	Initial     string      // shown when there is no icon
	Color       string      // from the config, else one of Porch's palette picked by the name
	Widget      *widgetView // nil when the tile has no widget (or its secrets cannot be read)
	Lone        bool        // no partner in its row where widget tiles take the row: spans it there
}

// widgetView is a tile's widget as the template renders it: placeholders only, as the page never
// carries figures (the client asks for them).
type widgetView struct {
	Key    string
	Fields []api.WidgetField
}

// themeSwitchView holds the switch's labels in the page's locale, one per theme, and the label of
// the theme the page starts with.
type themeSwitchView struct {
	System, Light, Dark, Current string
}

func newThemeSwitchView(cfg *config.Config) *themeSwitchView {
	if !cfg.ThemeSwitch {
		return nil
	}
	v := &themeSwitchView{
		System: i18n.T(cfg.Locale, "theme.system"),
		Light:  i18n.T(cfg.Locale, "theme.light"),
		Dark:   i18n.T(cfg.Locale, "theme.dark"),
	}
	v.Current = map[string]string{"system": v.System, "light": v.Light, "dark": v.Dark}[cfg.Theme]
	return v
}

// linkView is a shortcut: a small link in a group or the top bar.
type linkView struct {
	Name     string
	URL      string
	Icon     iconView
	IconOnly bool // show just the icon; false when the icon file is missing, so the name shows
}

// iconView is an icon's address, or one per theme: page.css shows the file of the page's theme.
type iconView struct {
	URL     string // the file for both themes, or the light theme's; "" when there is no icon
	DarkURL string // the dark theme's file; "" when one file serves both themes
}

// iconURL returns the address of an icon file, or "" if there is none (icons.Dir.URL).
type iconURL func(name string) string

func newPageView(cfg *config.Config, version string, icon iconURL, states map[string]status.State, widgets map[string][]api.WidgetField) pageView {
	v := pageView{
		Boot: api.BootData{Version: version, Locale: cfg.Locale, ServiceWorker: cfg.ServiceWorker, Labels: map[string]string{
			"status.up":      i18n.T(cfg.Locale, "status.up"),
			"status.down":    i18n.T(cfg.Locale, "status.down"),
			"status.unknown": i18n.T(cfg.Locale, "status.unknown"),
			// The words for up while a figure of the tile is past its threshold.
			"status.up_attention": i18n.T(cfg.Locale, "status.up_attention"),
			"search.visit":        i18n.T(cfg.Locale, "search.visit"),
			// The widgets' words when they have no figures: the client decides which applies.
			"widget.unavailable": i18n.T(cfg.Locale, "widget.unavailable"),
			"widget.offline":     i18n.T(cfg.Locale, "widget.offline"),
		}},
		Theme:       cfg.Theme,
		ThemeSwitch: newThemeSwitchView(cfg),
		HasWeather:  cfg.Weather != nil,
		HeaderLinks: newLinkViews(cfg.Header.Links, icon),
	}
	for _, t := range cfg.Tabs {
		tab := tabView{ID: "tab-" + config.Slug(t.Name), Name: t.Name}
		for _, g := range t.Groups {
			group := newGroupView(cfg, t.Name, g, icon, states, widgets)
			v.HasStatusGlyphs = v.HasStatusGlyphs || slices.ContainsFunc(group.Tiles, func(tv tileView) bool { return tv.StatusKey != "" || tv.Widget != nil })
			tab.Groups = append(tab.Groups, group)
		}
		v.Tabs = append(v.Tabs, tab)
	}
	v.Boot.Search = newSearchItems(v, cfg.Sites, icon)
	v.Boot.WebSearch = newWebSearch(cfg.Search, cfg.Locale, icon)
	v.Search = newSearchView(cfg.Locale)
	return v
}

// newGroupView builds a group of cfg's tab with its tiles' statuses and widgets, and marks the
// tiles left without a partner in their row where widget tiles take the whole row.
func newGroupView(cfg *config.Config, tab string, g config.Group, icon iconURL, states map[string]status.State, widgets map[string][]api.WidgetField) groupView {
	group := groupView{Name: g.Name, Links: newLinkViews(g.Links, icon)}
	colors := groupColors(g.Tiles)
	shown := func(t config.Tile) (string, bool) {
		if t.Widget == nil {
			return "", false
		}
		key := widgetKey(cfg, tab, g.Name, t)
		_, ok := widgets[key]
		return key, ok
	}
	lone := loneTiles(g.Tiles, func(t config.Tile) bool { _, ok := shown(t); return ok })
	for i, tile := range g.Tiles {
		tv := newTileView(tile, colors[i], icon)
		if u := monitorURL(tile); u != "" && states != nil {
			st := cmp.Or(states[u], status.Unknown)
			tv.StatusKey, tv.Status, tv.StatusLabel = status.Key(u), string(st), i18n.T(cfg.Locale, "status."+string(st))
		}
		if key, ok := shown(tile); ok {
			tv.Widget = &widgetView{Key: key, Fields: widgets[key]}
			if tv.StatusKey == "" {
				// Its warning glyph stands alone, shown only while a figure is past its threshold.
				tv.StatusLabel = i18n.T(cfg.Locale, "status.attention")
			}
		}
		tv.Lone = lone[i]
		group.Tiles = append(group.Tiles, tv)
	}
	return group
}

// loneTiles marks the plain tiles that would stand alone in a two-column row where a tile with a
// widget takes the whole row (a phone, and two columns too narrow for three figures): plain tiles
// pair up only within a run between widget tiles there, and the last tile of an odd run has no
// partner. Such a tile spans the row instead of leaving a hole, and the order stays the config's.
func loneTiles(tiles []config.Tile, hasWidget func(config.Tile) bool) []bool {
	lone := make([]bool, len(tiles))
	run := 0
	for i, t := range tiles {
		if hasWidget(t) {
			run = 0
			continue
		}
		run++
		last := i == len(tiles)-1 || hasWidget(tiles[i+1])
		lone[i] = last && run%2 == 1
	}
	return lone
}

// searchView holds the search field's and the palette's words in the page's locale.
type searchView struct {
	Label        string // the field's and the palette's name for screen readers
	KeyboardHint string // placeholder where there is a keyboard: typing anywhere searches
	TouchHint    string // placeholder on touch screens
	Apps, Sites  string // headings of the result groups
	Web          string // heading of the web search row
	Visit        string // names the group of the row that visits a typed address
}

func newSearchView(locale string) searchView {
	return searchView{
		Label:        i18n.T(locale, "search.label"),
		KeyboardHint: i18n.T(locale, "search.hint_keyboard"),
		TouchHint:    i18n.T(locale, "search.hint_touch"),
		Apps:         i18n.T(locale, "search.group_apps"),
		Sites:        i18n.T(locale, "search.group_sites"),
		Web:          i18n.T(locale, "search.group_web"),
		Visit:        i18n.T(locale, "search.visit"),
	}
}

func newTileView(t config.Tile, color string, icon iconURL) tileView {
	return tileView{
		Name:        t.Name,
		Description: t.Description,
		URL:         string(t.URL),
		Icon:        iconFor(t.Icon, icon),
		Initial:     initial(t.Name),
		Color:       color,
	}
}

func newLinkViews(links []config.Link, icon iconURL) []linkView {
	var out []linkView
	for _, l := range links {
		v := linkView{Name: l.Name, URL: string(l.URL), Icon: iconFor(l.Icon, icon)}
		v.IconOnly = l.IconOnly && v.Icon.URL != ""
		out = append(out, v)
	}
	return out
}

// iconFor resolves an icon's files. When one file of a pair is missing, the other serves both
// themes: a logo in one theme's colours beats the initial in both.
func iconFor(ic config.Icon, icon iconURL) iconView {
	file := func(name string) string {
		if name == "" {
			return ""
		}
		return icon(name)
	}
	light, dark := file(ic.Light), file(ic.Dark)
	if light == "" || dark == "" {
		return iconView{URL: cmp.Or(light, dark)}
	}
	return iconView{URL: light, DarkURL: dark}
}

// initial is the first letter of a name, upper-cased ("immich" -> "I", "łódź" -> "Ł").
func initial(name string) string {
	r, _ := utf8.DecodeRuneInString(strings.TrimSpace(name))
	if r == utf8.RuneError {
		return ""
	}
	return string(unicode.ToUpper(r))
}
