package server

import (
	"cmp"
	"fmt"
	"html/template"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/tomczykhubert/porch/internal/api"
	"github.com/tomczykhubert/porch/internal/config"
	"github.com/tomczykhubert/porch/internal/i18n"
	"github.com/tomczykhubert/porch/internal/status"
)

// pageView is what the page template renders. It is built apart from rendering so it can be tested
// without HTML.
type pageView struct {
	Boot            api.BootData
	Theme           string           // system, dark or light
	ThemeSwitch     *themeSwitchView // nil when the config hides the switch
	HasWeather      bool             // the config has a place
	HasStatusGlyphs bool             // some tile has a status label or a widget (its warning glyph)
	Tabs            []tabView        // what the page shows: nothing that is off the page
	Index           []tabView        // every tab, group and tile of the viewer, those off the page too: what search finds
	TabWords        tabWords         // the More button's and its menu's words
	Search          searchView
	CSSURL          string // versioned (assetIndex.URL)
	JSURL           string
	FaviconURL      string // SVG: follows the browser's colour scheme
	FaviconPNGURL   string // for browsers that show no SVG icon
	AppIconURL      string // the icon on a phone's home screen
	Background      backgroundView
}

// backgroundView is the image behind the page's content; with no Image.URL the page is plain.
type backgroundView struct {
	Image iconView
	Style template.CSS // the blur and dim the config sets, as custom properties; "" for the defaults
}

// newBackgroundView picks Porch's wallpaper unless the config says plain or names an image. An
// image whose files are both missing leaves the page plain, as a missing icon leaves the initial.
func newBackgroundView(b config.Background, icon iconURL, wallpaper iconView) backgroundView {
	switch {
	case b.Plain:
		return backgroundView{}
	case b.Image.Light == "":
		return backgroundView{Image: wallpaper}
	}
	v := backgroundView{Image: iconFor(b.Image, icon)}
	var style []string
	if b.Blur > 0 {
		style = append(style, fmt.Sprintf("--blur: %dpx", b.Blur))
	}
	if b.Dim != nil {
		style = append(style, fmt.Sprintf("--dim: %d%%", *b.Dim))
	}
	// Built from whole numbers only, so it is safe as CSS.
	v.Style = template.CSS(strings.Join(style, "; "))
	return v
}

type tabView struct {
	ID     string // the panel's element id, from the name so links survive reordering (#tab-home)
	Name   string
	Groups []groupView
}

type tabWords struct {
	More, Menu string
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
	Fills       []int       // the column counts at which it spans the hole the Other apps entry leaves (placeInGrid)
	Off         bool        // config key page: false; in the search index only
	// OtherApps is set on the Other apps entry, a cell of the grid that is no tile: no other field is.
	OtherApps *otherAppsView
}

// otherAppsView is the Other apps entry: the viewer's tiles that are off the page, in page order.
type otherAppsView struct {
	Title string
	More  string // the word under "+N", the place that stands for the apps that do not fit
	Apps  []tileView
}

// CellClass is the class of the tile's cell in the grid: how many columns it spans, and where.
func (t tileView) CellClass() string {
	var classes []string
	if t.Widget != nil || t.Lone {
		classes = append(classes, "row-wide")
	}
	for _, columns := range t.Fills {
		classes = append(classes, fmt.Sprintf("fill-%d", columns))
	}
	return strings.Join(classes, " ")
}

// widgetView holds placeholders only: the page never carries figures, the client asks for them.
type widgetView struct {
	Key    string
	Fields []api.WidgetField
	More   bool // the widget's menu has figures the tile doesn't show, which the preview pane lists
}

// themeSwitchView holds the switch's labels; Current is that of the theme the page starts with.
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

// linkView is a shortcut: a small link in a group.
type linkView struct {
	Name     string
	URL      string
	Icon     iconView
	IconOnly bool // false when the icon file is missing, so the name shows
}

// iconView is an icon's address, or one per theme: page.css shows the file of the page's theme.
type iconView struct {
	URL     string // the file for both themes, or the light theme's; "" when there is no icon
	DarkURL string // the dark theme's file; "" when one file serves both themes
}

// iconURL returns "" if there is no such icon file (icons.Dir.URL).
type iconURL func(name string) string

func newPageView(cfg *config.Config, version string, icon iconURL, states map[string]status.State, widgets map[string][]api.WidgetField) pageView {
	v := pageView{
		Boot: api.BootData{Version: version, Locale: cfg.Locale, ServiceWorker: cfg.ServiceWorker, Labels: map[string]string{
			"status.up":      i18n.T(cfg.Locale, "status.up"),
			"status.down":    i18n.T(cfg.Locale, "status.down"),
			"status.unknown": i18n.T(cfg.Locale, "status.unknown"),
			// The words for up while a figure of the tile is past its threshold.
			"status.up_attention": i18n.T(cfg.Locale, "status.up_attention"),
			// A widget tile's lone warning glyph, for the preview pane's tiles off the page.
			"status.attention": i18n.T(cfg.Locale, "status.attention"),
			"search.visit":     i18n.T(cfg.Locale, "search.visit"),
			// The widgets' words when they have no figures: the client decides which applies.
			"widget.unavailable": i18n.T(cfg.Locale, "widget.unavailable"),
			"widget.offline":     i18n.T(cfg.Locale, "widget.offline"),
			// The name of the Other apps entry's "+N", with {n} for N.
			"other_apps.show_more": i18n.T(cfg.Locale, "other_apps.show_more"),
		}},
		Theme:       cfg.Theme,
		ThemeSwitch: newThemeSwitchView(cfg),
		HasWeather:  cfg.Weather != nil,
		TabWords:    tabWords{More: i18n.T(cfg.Locale, "tabs.more"), Menu: i18n.T(cfg.Locale, "tabs.menu")},
	}
	for _, t := range cfg.Tabs {
		tab := tabView{ID: "tab-" + config.Slug(t.Name), Name: t.Name}
		for _, g := range t.Groups {
			tab.Groups = append(tab.Groups, newGroupView(cfg, t.Name, g, icon, states, widgets))
		}
		v.Index = append(v.Index, tab)
	}
	v.Tabs = onPage(v.Index, newOtherAppsView(cfg.Locale, v.Index))
	// The preview pane draws the status of a tile off the page with the same glyphs.
	for _, tab := range v.Index {
		for _, g := range tab.Groups {
			v.HasStatusGlyphs = v.HasStatusGlyphs || slices.ContainsFunc(g.Tiles, func(tv tileView) bool { return tv.StatusKey != "" || tv.Widget != nil })
		}
	}
	v.Boot.Search = newSearchItems(v, cfg.Sites, icon)
	v.Boot.WebSearch = newWebSearch(cfg.Search, cfg.Locale, icon)
	v.Search = newSearchView(cfg.Locale, v.Boot.Search)
	return v
}

// onPage leaves out the tiles that are off the page, the Other apps entry when it has no app, then
// the groups and tabs with nothing left: no tile, no entry and no link. A tab that goes has no place
// on the tab bar, and its address (#tab-name) shows the first tab, as any address that names no tab
// does. What stays is placed in the grid.
func onPage(index []tabView, otherApps otherAppsView) []tabView {
	var tabs []tabView
	for _, t := range index {
		var groups []groupView
		for _, g := range t.Groups {
			g.Tiles = slices.DeleteFunc(slices.Clone(g.Tiles), func(tv tileView) bool {
				return tv.Off || tv.OtherApps != nil && len(otherApps.Apps) == 0
			})
			for i := range g.Tiles {
				if g.Tiles[i].OtherApps != nil {
					g.Tiles[i].OtherApps = &otherApps
				}
			}
			placeInGrid(g.Tiles)
			if len(g.Tiles)+len(g.Links) > 0 {
				groups = append(groups, g)
			}
		}
		if len(groups) > 0 {
			t.Groups = groups
			tabs = append(tabs, t)
		}
	}
	return tabs
}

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
	for i, tile := range g.Tiles {
		if tile.OtherApps {
			group.Tiles = append(group.Tiles, tileView{OtherApps: &otherAppsView{}}) // filled by onPage
			continue
		}
		tv := newTileView(tile, colors[i], icon)
		tv.Off = !tile.Page
		if u := monitorURL(tile); u != "" && states != nil {
			st := cmp.Or(states[u], status.Unknown)
			tv.StatusKey, tv.Status, tv.StatusLabel = status.Key(u), string(st), i18n.T(cfg.Locale, "status."+string(st))
		}
		if key, ok := shown(tile); ok {
			tv.Widget = &widgetView{Key: key, Fields: widgets[key], More: len(tile.Widget.MoreFields()) > 0}
			if tv.StatusKey == "" {
				// Its warning glyph stands alone, shown only while a figure is past its threshold.
				tv.StatusLabel = i18n.T(cfg.Locale, "status.attention")
			}
		}
		group.Tiles = append(group.Tiles, tv)
	}
	return group
}

// newOtherAppsView gathers the tiles off the page from every tab of the index, which holds only
// what the viewer may see.
func newOtherAppsView(locale string, index []tabView) otherAppsView {
	v := otherAppsView{Title: i18n.T(locale, "other_apps.title"), More: i18n.T(locale, "other_apps.more")}
	for _, tab := range index {
		for _, g := range tab.Groups {
			for _, tv := range g.Tiles {
				if tv.Off {
					v.Apps = append(v.Apps, tv)
				}
			}
		}
	}
	return v
}

type searchView struct {
	Label        string // for screen readers
	KeyboardHint string // placeholder where there is a keyboard
	TouchHint    string // placeholder on touch screens
	Tabs         string // headings of the result groups
	Apps         string
	Sites        string
	Web          string
	Visit        string // names the group of the row that visits a typed address
	AllApps      string // the top bar's button that opens the palette listing every app
	HasApps      bool   // whether there is anything to list: the button is there only then
	Filter       filterWords
	Preview      previewWords
}

// filterWords are the group filter's: the chips' name, the chip that keeps every item, the one
// that keeps the apps off the page (named as the Other apps entry), the hint, and what is
// announced when a group's chip is pressed, with {group} for its label, or All.
type filterWords struct {
	Label, All, Other, Hint, Chosen, AllChosen string
}

// previewWords are the preview pane's name, its actions' words and the heading of a widget's
// further figures; Ctrl names the key on keyboards that are not Apple's.
type previewWords struct {
	Label, Open, Show, NewTab, Ctrl, More string
}

func newSearchView(locale string, items []api.SearchItem) searchView {
	return searchView{
		Label:        i18n.T(locale, "search.label"),
		KeyboardHint: i18n.T(locale, "search.hint_keyboard"),
		TouchHint:    i18n.T(locale, "search.hint_touch"),
		Tabs:         i18n.T(locale, "search.group_tabs"),
		Apps:         i18n.T(locale, "search.group_apps"),
		Sites:        i18n.T(locale, "search.group_sites"),
		Web:          i18n.T(locale, "search.group_web"),
		Visit:        i18n.T(locale, "search.visit"),
		AllApps:      i18n.T(locale, "search.all_apps"),
		HasApps:      slices.ContainsFunc(items, func(i api.SearchItem) bool { return i.Kind != "tab" }),
		Filter: filterWords{
			Label:     i18n.T(locale, "search.filter"),
			All:       i18n.T(locale, "search.filter_all"),
			Other:     i18n.T(locale, "other_apps.title"),
			Hint:      i18n.T(locale, "search.filter_hint"),
			Chosen:    i18n.T(locale, "search.filter_chosen"),
			AllChosen: i18n.T(locale, "search.filter_all_chosen"),
		},
		Preview: previewWords{
			Label:  i18n.T(locale, "preview.label"),
			Open:   i18n.T(locale, "preview.open"),
			Show:   i18n.T(locale, "preview.show"),
			NewTab: i18n.T(locale, "preview.new_tab"),
			Ctrl:   i18n.T(locale, "preview.ctrl"),
			More:   i18n.T(locale, "preview.more"),
		},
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

// iconFor: when one file of a pair is missing, the other serves both themes. A logo in one theme's
// colours beats the initial in both.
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
