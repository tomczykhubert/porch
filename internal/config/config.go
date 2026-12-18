// Package config reads, validates and describes Porch's YAML configuration.
//
// The Go types below are the single source of truth: the decoder, the validation, the
// defaults and the published JSON Schema (`porch schema`) are all derived from them.
//
// Struct tags understood by this package:
//
//	yaml:"name"      the key in the file (snake_case)
//	required:"true"  the key must be present (and, for strings and lists, not empty)
//	default:"value"  used when the key is absent
//	enum:"a,b,c"     allowed values (an empty value is allowed unless required)
//	doc:"..."        description, published in the JSON Schema and the configuration reference
//	example:"..."    an example value (YAML), published in the JSON Schema as "examples" and in the
//	                 reference; every key that holds free text, a number, an address or a secret
//	                 has one or a default
package config

import (
	"cmp"
	"fmt"
	"reflect"
	"strings"
	"unicode"
)

// Version is the config format version this build reads.
const Version = 1

// Everyone is the built-in audience every viewer belongs to.
const Everyone = "everyone"

// Config is the whole configuration file.
type Config struct {
	Version       int                 `yaml:"version" required:"true" enum:"1" doc:"Config format version. Must be 1."`
	Locale        string              `yaml:"locale" default:"en" enum:"en,pl" doc:"Language of the user interface."`
	Theme         string              `yaml:"theme" default:"system" enum:"system,dark,light" doc:"Default colour theme. 'system' follows the device; viewers can change it with the theme switch unless theme_switch is false."`
	ThemeSwitch   bool                `yaml:"theme_switch" default:"true" doc:"Show the theme switch in the top bar; a viewer's choice is remembered in their browser. false hides it and keeps everyone on 'theme'."`
	ServiceWorker bool                `yaml:"service_worker" default:"true" doc:"Serve the page and its files from the browser's own cache (a Service Worker), so a new tab opens at once. Browsers allow it only over HTTPS or on localhost. false removes the worker from browsers that have it."`
	Auth          Auth                `yaml:"auth" doc:"How viewers are identified."`
	Audiences     map[string]Audience `yaml:"audiences" doc:"Named groups of viewers: the viewers in some of the groups the proxy reports, or some users by name. Each audience has groups or users, not both. A name starts with a lowercase letter, then lowercase letters, digits, - and _. 'everyone' is reserved: every viewer is in that built-in audience."`
	Search        Search              `yaml:"search" doc:"The web search offered as the last search result."`
	Weather       *Weather            `yaml:"weather" doc:"Weather on the clock card. Omit to show the clock alone."`
	Header        Header              `yaml:"header" doc:"The top bar."`
	Tabs          []Tab               `yaml:"tabs" doc:"Tabs of the page, each with groups of tiles."`
	Sites         []Site              `yaml:"sites" doc:"Entries never shown on the page, only found by search."`
}

// Auth configures how the viewer and their groups are read.
type Auth struct {
	Mode               string   `yaml:"mode" default:"none" enum:"none,forward" doc:"'forward': read the user and groups from headers set by a forward-auth proxy. 'none': no login; every viewer is anonymous."`
	Preset             string   `yaml:"preset" enum:"authentik,authelia,oauth2-proxy" doc:"Fills the header names and the groups separator for a known proxy. Explicit 'headers' and 'groups_separator' take precedence."`
	Headers            Headers  `yaml:"headers" doc:"Names of the headers carrying the user and their groups. In 'forward' mode 'user' is required, and 'groups' too when an audience has groups; 'preset' fills both."`
	GroupsSeparator    string   `yaml:"groups_separator" doc:"Separator between groups in the groups header. Default: from the preset, else ','." example:"\"|\""`
	TrustedProxies     []CIDR   `yaml:"trusted_proxies" doc:"Addresses or CIDRs of the proxy allowed to send the headers. Requests from anywhere else are refused (403). Required in 'forward' mode." example:"[172.18.0.5]"`
	AnonymousAudiences []string `yaml:"anonymous_audiences" doc:"Audiences granted to anonymous viewers (mode 'none'), besides 'everyone'. Not an audience of users: an anonymous viewer has no user name." example:"[family]"`
}

// Headers names the forward-auth headers.
type Headers struct {
	User   string `yaml:"user" doc:"Header with the user name." example:"Remote-User"`
	Groups string `yaml:"groups" doc:"Header with the user's groups." example:"Remote-Groups"`
}

// Audience is a named group of viewers: those in some of the proxy's groups, or some users by
// name. It has exactly one of the two (validateAudience), so it reads one way.
type Audience struct {
	Groups []string `yaml:"groups" doc:"Viewers in any of these proxy groups belong to this audience." example:"[admins]"`
	Users  []string `yaml:"users" doc:"Viewers with one of these user names belong to this audience. A name matches the user header's value exactly, case included, after the spaces and tabs around the value are dropped. Needs auth.mode forward." example:"[alice]"`
}

// jsonSchema states the shape validateAudience checks: exactly one of groups and users, a list of
// at least one name. Each branch is built by hand, so its key's doc and example are added here, as
// schemaFor does.
func (Audience) jsonSchema() map[string]any {
	var branches []any
	for _, f := range fieldsOf(reflect.TypeOf(Audience{})) {
		names := map[string]any{
			"type":        "array",
			"items":       map[string]any{"type": "string", "minLength": 1},
			"minItems":    1,
			"description": f.doc,
			"examples":    []any{exampleValue(f)},
		}
		branches = append(branches, map[string]any{
			"type":                 "object",
			"properties":           map[string]any{f.name: names},
			"required":             []string{f.name},
			"additionalProperties": false,
		})
	}
	return map[string]any{"oneOf": branches}
}

// Search configures the web search engine.
type Search struct {
	Engine string `yaml:"engine" default:"duckduckgo" enum:"google,duckduckgo,bing,brave,startpage,kagi,ecosia,searxng,custom" doc:"The web search engine."`
	URL    string `yaml:"url" doc:"For 'custom': the search URL with {query} where the text goes. For 'searxng': the instance's base URL." example:"https://search.example.com/?q={query}"`
	Name   string `yaml:"name" doc:"Name of the engine in the search row. Default: the preset's name; for 'custom', the URL's host." example:"DuckDuckGo"`
	Icon   Icon   `yaml:"icon" doc:"Icon file of the search row, from the icons directory (svg, png, webp, jpg, jpeg or ico), or { light: FILE, dark: FILE } for one file per theme. Default: the name's initial." example:"search.svg"`
}

// Weather configures the weather on the clock card.
type Weather struct {
	Latitude  float64 `yaml:"latitude" required:"true" doc:"Latitude of the place, -90 to 90." example:"52.52"`
	Longitude float64 `yaml:"longitude" required:"true" doc:"Longitude of the place, -180 to 180." example:"13.40"`
	Units     string  `yaml:"units" default:"metric" enum:"metric,imperial" doc:"Units of temperature: metric (°C) or imperial (°F)."`
	Label     string  `yaml:"label" doc:"Name of the place shown with the weather." example:"Berlin"`
}

// Header is the top bar.
type Header struct {
	Links []Link `yaml:"links" doc:"Small icon links at the right of the top bar."`
}

// Tab is a tab of the page.
type Tab struct {
	Name      string       `yaml:"name" required:"true" doc:"Name of the tab. It is also the tab's address on the page (#tab-name), so two tabs need names that differ in more than case and punctuation." example:"Home"`
	Audiences AudienceList `yaml:"audiences" doc:"Only these audiences see the tab. Default: everyone." example:"[admin]"`
	Groups    []Group      `yaml:"groups" doc:"Groups of tiles in the tab."`
}

// Group is a group of tiles and links within a tab.
type Group struct {
	Name      string       `yaml:"name" doc:"Name of the group." example:"Media"`
	Audiences AudienceList `yaml:"audiences" doc:"Only these audiences see the group. Default: everyone." example:"[admin]"`
	Tiles     []Tile       `yaml:"tiles" doc:"Apps shown as tiles."`
	Links     []Link       `yaml:"links" doc:"Small shortcuts shown in the group."`
}

// Tile is an app on the page.
type Tile struct {
	Name        string       `yaml:"name" required:"true" doc:"Name of the app." example:"Photos"`
	Description string       `yaml:"description" doc:"Short description, also matched by search." example:"Photo library"`
	URL         URL          `yaml:"url" required:"true" doc:"Address the tile opens." example:"https://photos.example.com"`
	Icon        Icon         `yaml:"icon" doc:"Icon file name in the icons directory (svg, png, webp, jpg, jpeg or ico), or { light: FILE, dark: FILE } for one file per theme. Drawn whole on the tile, without a background; a square image fits best." example:"photos.svg"`
	Color       string       `yaml:"color" doc:"Tint of the tile, '#rgb' or '#rrggbb' (quote it: a bare # starts a YAML comment)." example:"\"#4250af\""`
	Audiences   AudienceList `yaml:"audiences" doc:"Only these audiences see the tile. Default: everyone." example:"[admin]"`
	Monitor     *Monitor     `yaml:"monitor" doc:"Status check. Default: probe 'url' (any answer below 500 is up). false turns it off; {url: ...} probes another address."`
	Widget      *Widget      `yaml:"widget" doc:"Live numbers from the app. 'type' selects the widget; ca and skip_tls_verify are the same on every type, audiences on every type but a personal one, whose tile is for one person (docs/widgets/README.md, Personal widgets); the other keys depend on the type."`
}

// Link is a small shortcut (top bar or group).
type Link struct {
	Name      string       `yaml:"name" required:"true" doc:"Name of the link, also matched by search." example:"Docs"`
	URL       URL          `yaml:"url" required:"true" doc:"Address the link opens." example:"https://docs.example.com"`
	Icon      Icon         `yaml:"icon" doc:"Icon file name in the icons directory (svg, png, webp, jpg, jpeg or ico), or { light: FILE, dark: FILE } for one file per theme." example:"docs.svg"`
	IconOnly  bool         `yaml:"icon_only" default:"false" doc:"Show only the icon; the name becomes the tooltip and the label for screen readers. Needs icon."`
	Audiences AudienceList `yaml:"audiences" doc:"Only these audiences see the link. Default: everyone." example:"[admin]"`
}

// Site is an entry found only by search.
type Site struct {
	Name        string       `yaml:"name" required:"true" doc:"Name of the site." example:"Shop"`
	URL         URL          `yaml:"url" required:"true" doc:"Address of the site." example:"https://shop.example.com"`
	Description string       `yaml:"description" doc:"Words the site is also found by." example:"shop marketplace"`
	Icon        Icon         `yaml:"icon" doc:"Icon file name in the icons directory (svg, png, webp, jpg, jpeg or ico), or { light: FILE, dark: FILE } for one file per theme." example:"shop.svg"`
	Audiences   AudienceList `yaml:"audiences" doc:"Only these audiences find the site. Default: everyone." example:"[admin]"`
}

// Preset holds the header names of a known forward-auth proxy.
type Preset struct {
	User, Groups, Separator string
}

// Presets are the known forward-auth proxies.
var Presets = map[string]Preset{
	"authentik":    {User: "X-authentik-username", Groups: "X-authentik-groups", Separator: "|"},
	"authelia":     {User: "Remote-User", Groups: "Remote-Groups", Separator: ","},
	"oauth2-proxy": {User: "X-Auth-Request-User", Groups: "X-Auth-Request-Groups", Separator: ","},
}

// TrimHeaderSpace drops the spaces and tabs around a value read from the proxy's headers, the only
// whitespace HTTP allows there (RFC 9110 §5.6.3), and nothing else. A user name or group then
// matches byte for byte: a no-break space or any other Unicode space is part of it, so "alice"
// followed by one is not alice.
func TrimHeaderSpace(s string) string { return strings.Trim(s, " \t") }

// Slug turns a name into a form usable in ids and URLs: lower-case letters and digits, with
// every other run of characters as one "-" ("Home Lab" -> "home-lab", "Zdjęcia" -> "zdjęcia").
func Slug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash = false
		} else {
			dash = true
		}
	}
	return b.String()
}

// applyPresets fills the forward-auth header names and separator from the chosen preset, where
// the file does not set them.
func applyPresets(a *Auth) {
	if p, ok := Presets[a.Preset]; ok {
		a.Headers.User = cmp.Or(a.Headers.User, p.User)
		a.Headers.Groups = cmp.Or(a.Headers.Groups, p.Groups)
		a.GroupsSeparator = cmp.Or(a.GroupsSeparator, p.Separator)
	}
	a.GroupsSeparator = cmp.Or(a.GroupsSeparator, ",")
}

// Default returns the configuration used when no file exists: an empty page, no login. It is
// what the smallest valid file gives, so defaults have one source.
func Default() *Config {
	c, err := Parse("default", fmt.Appendf(nil, "version: %d\n", Version))
	if err != nil {
		panic(err) // the smallest file is valid by definition
	}
	return c
}
