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
	Theme           string             // system, dark or light
	ThemeSwitch     *themeSwitchView   // nil when the config hides the switch
	HasWeather      bool               // the config has a place
	Notifications   *notificationsView // nil when the viewer has no source
	HasStatusGlyphs bool               // some tile has a status label or a widget, or there are notifications (the warning glyph)
	Tabs            []tabView          // what the page shows: nothing that is off the page
	Index           []tabView          // every tab, group and tile of the viewer, those off the page too: what search finds
	TabWords        tabWords           // the More button's and its menu's words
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
	ID        string // the panel's element id, from the name so links survive reordering (#tab-home)
	Name      string
	Groups    []groupView
	OtherApps *otherAppsView // the button for the tab's apps that are off the page; nil when it has none or no button
}

// maxOtherAppsIcons is how many icons the Other apps button stacks.
const maxOtherAppsIcons = 4

// otherAppsView is a tab's Other apps button: the first icons of its apps with page: false, of the
// viewer's audiences, in page order, and how many the palette lists.
type otherAppsView struct {
	Title string
	Icons []tileView
	Count int    // the apps the button lists: the tab's, or the viewer's every one when the page has one tab
	Tab   string // the tab's name for the palette's tab: qualifier; "" when the page has one tab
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
	Off         bool        // config key page: false; in the Other apps button and the search index only
}

// CellClass is the class of the tile's cell in the grid: how many columns it spans, where.
func (t tileView) CellClass() string {
	var classes []string
	if t.Widget != nil || t.Lone {
		classes = append(classes, "row-wide")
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
			// What each suggested qualifier keeps, for its row and the preview pane.
			"search.qualifier_hidden": i18n.T(cfg.Locale, "search.qualifier_hidden"),
			"search.qualifier_down":   i18n.T(cfg.Locale, "search.qualifier_down"),
			"search.qualifier_group":  i18n.T(cfg.Locale, "search.qualifier_group"),
			"search.qualifier_tab":    i18n.T(cfg.Locale, "search.qualifier_tab"),
			// The widgets' words when they have no figures: the client decides which applies.
			"widget.unavailable": i18n.T(cfg.Locale, "widget.unavailable"),
			"widget.offline":     i18n.T(cfg.Locale, "widget.offline"),
		}},
		Theme:       cfg.Theme,
		ThemeSwitch: newThemeSwitchView(cfg),
		HasWeather:  cfg.Weather != nil,
		TabWords:    tabWords{More: i18n.T(cfg.Locale, "tabs.more"), Menu: i18n.T(cfg.Locale, "tabs.menu")},
	}
	if len(cfg.Notifications.Sources) > 0 {
		v.Notifications, v.HasStatusGlyphs = newNotificationsView(cfg.Locale), true
		addNotificationLabels(v.Boot.Labels, cfg.Locale)
	}
	for _, t := range cfg.Tabs {
		tab := tabView{ID: "tab-" + config.Slug(t.Name), Name: t.Name}
		for _, g := range t.Groups {
			tab.Groups = append(tab.Groups, newGroupView(cfg, t.Name, g, icon, states, widgets))
		}
		if t.OtherApps {
			tab.OtherApps = newOtherAppsView(cfg.Locale, tab)
		}
		v.Index = append(v.Index, tab)
	}
	v.Tabs = onPage(v.Index)
	if len(v.Tabs) < 2 {
		v.Tabs = withoutTabQualifier(v.Tabs, v.Index)
	}
	// The preview pane draws the status of a tile off the page with the same glyphs.
	for _, tab := range v.Index {
		for _, g := range tab.Groups {
			v.HasStatusGlyphs = v.HasStatusGlyphs || slices.ContainsFunc(g.Tiles, func(tv tileView) bool { return tv.StatusKey != "" || tv.Widget != nil })
		}
	}
	v.Boot.Search = newSearchItems(v, cfg.Sites, icon)
	v.Boot.WebSearch = newWebSearch(cfg.Search, cfg.Locale, icon)
	v.Search = newSearchView(cfg.Locale)
	return v
}

// onPage leaves out the tiles that are off the page, then the groups and tabs with nothing left:
// no tile and no link. A tab whose button lists apps stays, so its apps keep their address. A tab
// that goes has no place on the tab bar, and its address (#tab-name) shows the first tab, as any
// address that names no tab does. What stays is placed in the grid.
func onPage(index []tabView) []tabView {
	var tabs []tabView
	for _, t := range index {
		var groups []groupView
		for _, g := range t.Groups {
			g.Tiles = slices.DeleteFunc(slices.Clone(g.Tiles), func(tv tileView) bool { return tv.Off })
			placeInGrid(g.Tiles)
			if len(g.Tiles)+len(g.Links) > 0 {
				groups = append(groups, g)
			}
		}
		t.Groups = groups
		if len(groups) > 0 || t.OtherApps != nil {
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

// withoutTabQualifier is for a page with no tab bar: its Other apps button opens the palette's
// is:hidden alone, which lists every app the viewer has off the page, in any tab, so that is its count.
func withoutTabQualifier(tabs, index []tabView) []tabView {
	hidden := 0
	for _, t := range index {
		for _, g := range t.Groups {
			hidden += len(slices.DeleteFunc(slices.Clone(g.Tiles), func(tv tileView) bool { return !tv.Off }))
		}
	}
	for i := range tabs {
		if o := tabs[i].OtherApps; o != nil {
			button := *o
			button.Tab, button.Count = "", hidden
			tabs[i].OtherApps = &button
		}
	}
	return tabs
}

// newOtherAppsView gathers the tiles of the tab that are off the page: the tab of the index holds
// only what the viewer may see. nil when there is none, so a button for nothing is not drawn.
func newOtherAppsView(locale string, tab tabView) *otherAppsView {
	v := otherAppsView{Title: i18n.T(locale, "other_apps.title"), Tab: tab.Name}
	for _, g := range tab.Groups {
		for _, tv := range g.Tiles {
			if !tv.Off {
				continue
			}
			v.Count++
			if len(v.Icons) < maxOtherAppsIcons {
				v.Icons = append(v.Icons, tv)
			}
		}
	}
	if v.Count == 0 {
		return nil
	}
	return &v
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
	Filters      string // heads the suggested qualifiers
	TabKey       string // names the key that accepts a suggestion
	NoMatch      string // says that the qualifiers keep no app
	Close        string // names the button that closes the palette on a phone
	Preview      previewWords
}

// previewWords are the preview pane's name, its actions' words and the heading of a widget's
// further figures; Ctrl names the key on keyboards that are not Apple's.
type previewWords struct {
	Label, Open, Show, NewTab, Ctrl, More string
}

func newSearchView(locale string) searchView {
	return searchView{
		Label:        i18n.T(locale, "search.label"),
		KeyboardHint: i18n.T(locale, "search.hint_keyboard"),
		TouchHint:    i18n.T(locale, "search.hint_touch"),
		Tabs:         i18n.T(locale, "search.group_tabs"),
		Apps:         i18n.T(locale, "search.group_apps"),
		Sites:        i18n.T(locale, "search.group_sites"),
		Web:          i18n.T(locale, "search.group_web"),
		Visit:        i18n.T(locale, "search.visit"),
		Filters:      i18n.T(locale, "search.group_filters"),
		TabKey:       i18n.T(locale, "search.tab_key"),
		NoMatch:      i18n.T(locale, "search.no_match"),
		Close:        i18n.T(locale, "search.close"),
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
