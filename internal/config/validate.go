package config

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

var (
	audienceName = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
	colorValue   = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)
	iconFile     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*\.(svg|png|webp|jpg|jpeg|ico)$`)
)

// validate checks what the types alone cannot: values that depend on each other, ranges,
// references between sections. It also fills values derived from presets.
func (d *decoder) validate(c *Config) {
	if c.Version != 0 && c.Version != Version {
		d.at("version", "unsupported version %d (this Porch reads version %d)", c.Version, Version)
	}
	d.validateAuth(c)

	known := []string{Everyone}
	for _, name := range sortedKeys(c.Audiences) {
		if name == Everyone {
			d.atKey("audiences."+name, "%q is built in; every viewer is in it", Everyone)
			continue
		}
		if !audienceName.MatchString(name) {
			d.atKey("audiences."+name, "audience name %q: use lowercase letters, digits, - and _", name)
		}
		known = append(known, name)
	}
	refs := func(path string, list []string) {
		for i, a := range list {
			if !contains(known, a) {
				d.at(fmt.Sprintf("%s[%d]", path, i), "unknown audience %q%s", a, didYouMean(a, known))
			}
		}
	}
	refs("auth.anonymous_audiences", c.Auth.AnonymousAudiences)

	d.validateSearch(&c.Search)
	if w := c.Weather; w != nil {
		if w.Latitude < -90 || w.Latitude > 90 {
			d.at("weather.latitude", "%v is out of range -90 to 90", w.Latitude)
		}
		if w.Longitude < -180 || w.Longitude > 180 {
			d.at("weather.longitude", "%v is out of range -180 to 180", w.Longitude)
		}
	}

	links := func(path string, list []Link) {
		for i, l := range list {
			p := fmt.Sprintf("%s[%d]", path, i)
			d.icon(p, l.Icon)
			refs(p+".audiences", l.Audiences)
		}
	}
	links("header.links", c.Header.Links)
	for ti, tab := range c.Tabs {
		tp := fmt.Sprintf("tabs[%d]", ti)
		refs(tp+".audiences", tab.Audiences)
		for gi, g := range tab.Groups {
			gp := fmt.Sprintf("%s.groups[%d]", tp, gi)
			refs(gp+".audiences", g.Audiences)
			for i, t := range g.Tiles {
				p := fmt.Sprintf("%s.tiles[%d]", gp, i)
				d.icon(p, t.Icon)
				if t.Color != "" && !colorValue.MatchString(t.Color) {
					d.at(p+".color", "%q is not a colour; use '#rgb' or '#rrggbb' in quotes", t.Color)
				}
				refs(p+".audiences", t.Audiences)
			}
			links(gp+".links", g.Links)
		}
	}
	for i, s := range c.Sites {
		p := fmt.Sprintf("sites[%d]", i)
		d.icon(p, s.Icon)
		refs(p+".audiences", s.Audiences)
	}
}

func (d *decoder) validateAuth(c *Config) {
	a := &c.Auth
	if p, ok := Presets[a.Preset]; ok {
		if a.Headers.User == "" {
			a.Headers.User = p.User
		}
		if a.Headers.Groups == "" {
			a.Headers.Groups = p.Groups
		}
		if a.GroupsSeparator == "" {
			a.GroupsSeparator = p.Separator
		}
	}
	if a.GroupsSeparator == "" {
		a.GroupsSeparator = ","
	}
	if a.Mode != "forward" {
		return
	}
	if a.Headers.User == "" {
		d.at("auth", "mode forward needs the header names: set preset, or headers.user and headers.groups")
	}
	if a.Headers.Groups == "" && len(c.Audiences) > 0 {
		d.at("auth", "audiences need the groups header: set preset or headers.groups")
	}
	if len(a.TrustedProxies) == 0 {
		d.at("auth", "mode forward needs trusted_proxies: the addresses of the proxy allowed to send the headers")
	}
}

func (d *decoder) validateSearch(s *Search) {
	switch s.Engine {
	case "custom":
		switch {
		case s.URL == "":
			d.at("search", "engine custom needs url, e.g. https://search.example.com/?q={query}")
		case !strings.Contains(s.URL, "{query}"):
			d.at("search.url", "must contain {query} where the search text goes")
		}
	case "searxng":
		if s.URL == "" {
			d.at("search", "engine searxng needs url: the instance's base address")
		}
	}
	if s.URL != "" && !strings.HasPrefix(s.URL, "http://") && !strings.HasPrefix(s.URL, "https://") {
		d.at("search.url", "%q is not a URL (add https://)", s.URL)
	}
	d.icon("search", s.Icon)
}

func (d *decoder) icon(path, name string) {
	if name != "" && !iconFile.MatchString(name) {
		d.at(path+".icon", "%q is not an icon file name (a name like app.svg in the icons directory; svg, png, webp, jpg or ico)", name)
	}
}

// at reports an error at the node recorded for path, or the closest recorded parent.
func (d *decoder) at(path, format string, args ...any) {
	d.errorf(d.nodeFor(path), path, format, args...)
}

// atKey reports an error at a map key (e.g. an audience's name).
func (d *decoder) atKey(path, format string, args ...any) {
	n := d.nodes[path+"#key"]
	if n == nil {
		n = d.nodeFor(path)
	}
	d.errorf(n, path, format, args...)
}

func (d *decoder) nodeFor(path string) *yaml.Node {
	for p := path; ; {
		if n, ok := d.nodes[p]; ok {
			return n
		}
		i := strings.LastIndexAny(p, ".[")
		if i < 0 {
			return d.nodes[""]
		}
		p = p[:i]
	}
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
