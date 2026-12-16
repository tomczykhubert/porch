package config

import (
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

var (
	audienceName = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
	colorValue   = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)
	iconFile     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*\.(svg|png|webp|jpg|jpeg|ico)$`)
	// pbsDatastore is PBS's own rule for a datastore name (DATASTORE_SCHEMA in pbs-api-types): a
	// safe ID of 3 to 32 characters.
	pbsDatastore = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{2,31}$`)
)

// validate checks what the types alone cannot: values that depend on each other, ranges, and
// references between sections.
func (d *decoder) validate(c *Config) {
	if c.Version != 0 && c.Version != Version {
		d.at("version", "unsupported version %d (this Porch reads version %d)", c.Version, Version)
	}
	audiences := d.validateAudiences(c.Audiences)
	d.validateAuth(c, audiences)
	d.validateSearch(&c.Search)
	d.validateWeather(c.Weather)
	d.validateItems(c, audiences)
}

func (d *decoder) validateAuth(c *Config, audiences []string) {
	a := &c.Auth
	d.checkAudienceNames("auth.anonymous_audiences", a.AnonymousAudiences, audiences)
	d.checkAudiencesOfUsers(c)
	if a.Mode != "forward" {
		return
	}
	if a.Headers.User == "" {
		d.at("auth", "mode forward needs the header names: set preset, or headers.user and headers.groups")
	}
	if a.Headers.Groups == "" && anyOfGroups(c.Audiences) {
		d.at("auth", "audiences of groups need the groups header: set preset or headers.groups")
	}
	if len(a.TrustedProxies) == 0 {
		d.at("auth", "mode forward needs trusted_proxies: the addresses of the proxy allowed to send the headers")
	}
}

// checkAudiencesOfUsers keeps audiences of users to logged-in viewers, the only ones with a user
// name: they need forward mode, and anonymous viewers cannot be granted one.
func (d *decoder) checkAudiencesOfUsers(c *Config) {
	for name, aud := range c.Audiences {
		if len(aud.Users) > 0 && c.Auth.Mode != "forward" {
			d.at("audiences."+name+".users", "an audience of users needs auth.mode forward; with mode none every viewer is anonymous")
		}
	}
	for i, name := range c.Auth.AnonymousAudiences {
		if len(c.Audiences[name].Users) > 0 {
			d.at(fmt.Sprintf("auth.anonymous_audiences[%d]", i), "%q is an audience of users; an anonymous viewer has no user name", name)
		}
	}
}

// anyOfGroups reports whether some audience has groups, which the groups header is read for.
func anyOfGroups(audiences map[string]Audience) bool {
	for _, a := range audiences {
		if len(a.Groups) > 0 {
			return true
		}
	}
	return false
}

// validateAudiences checks the audiences and returns every name items may refer to.
func (d *decoder) validateAudiences(audiences map[string]Audience) []string {
	known := []string{Everyone}
	for _, name := range slices.Sorted(maps.Keys(audiences)) {
		path := "audiences." + name
		if name == Everyone {
			d.atKey(path, "%q is built in; every viewer is in it", Everyone)
			continue
		}
		if !audienceName.MatchString(name) {
			d.atKey(path, "audience name %q: use lowercase letters, digits, - and _", name)
		}
		d.validateAudience(path, audiences[name])
		known = append(known, name) // still known, so references to it don't add a second error
	}
	return known
}

// validateAudience checks that an audience has exactly one of groups and users, so it reads one
// way, and that each of them lists someone.
func (d *decoder) validateAudience(path string, a Audience) {
	if n := d.nodes[path]; n != nil && n.Kind != yaml.MappingNode {
		return // not a mapping: the decoder said so
	}
	_, groups := d.nodes[path+".groups"]
	_, users := d.nodes[path+".users"]
	switch {
	case groups && users:
		d.atKey(path, "has groups and users; an audience takes one of them: split it into two audiences and list both where it is used")
	case !groups && !users:
		d.atKey(path, "needs groups (the proxy's groups of its viewers) or users (their user names)")
	case groups:
		d.checkListed(path+".groups", a.Groups)
	default:
		d.checkUsers(path+".users", a.Users)
	}
}

// checkListed reports a list given in the file with nothing in it. A value that is not a list at
// all was reported by the decoder.
func (d *decoder) checkListed(path string, list []string) {
	if n := d.nodes[path]; len(list) == 0 && n != nil && n.Kind == yaml.SequenceNode {
		d.at(path, "must not be empty")
	}
}

// checkUsers checks the user names of an audience of users. A name must be able to match: the
// proxy's user header is read without the spaces around it.
func (d *decoder) checkUsers(path string, users []string) {
	d.checkListed(path, users)
	seen := map[string]bool{}
	for i, name := range users {
		p := fmt.Sprintf("%s[%d]", path, i)
		switch {
		case name == "":
			d.at(p, "a user name must not be empty")
		case TrimHeaderSpace(name) != name:
			d.at(p, "%q has a space or tab at its start or end; the proxy's user header is read without them, so it would never match", name)
		case seen[name]:
			d.at(p, "%q is listed twice", name)
		}
		seen[name] = true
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
		d.at("search.url", "%q is not a URL (add https://)", withoutUserinfo(s.URL))
	}
	d.checkIcon("search", s.Icon)
}

func (d *decoder) validateWeather(w *Weather) {
	if w == nil {
		return
	}
	if w.Latitude < -90 || w.Latitude > 90 {
		d.at("weather.latitude", "%v is out of range -90 to 90", w.Latitude)
	}
	if w.Longitude < -180 || w.Longitude > 180 {
		d.at("weather.longitude", "%v is out of range -180 to 180", w.Longitude)
	}
}

// audienceLevel is the audiences of a tab, group or tile, where they were written, and whether
// they are sound (checkAudiences).
type audienceLevel struct {
	path      string
	audiences AudienceList
	sound     bool
}

// validateItems checks every tab, group, tile, link and site: icons, colours, and that the
// audiences they name exist.
func (d *decoder) validateItems(c *Config, audiences []string) {
	d.validateLinks("header.links", c.Header.Links, audiences)
	tabs := map[string]string{} // slug -> path of the tab that has it
	personal := &personalTiles{audiences: c.Audiences, secrets: map[string]secretUse{}}
	for ti, tab := range c.Tabs {
		tp := fmt.Sprintf("tabs[%d]", ti)
		d.checkTabName(tp, tab.Name, tabs)
		tabLevel := audienceLevel{tp + ".audiences", tab.Audiences, d.checkAudiences(tp+".audiences", tab.Audiences, audiences)}
		for gi, g := range tab.Groups {
			gp := fmt.Sprintf("%s.groups[%d]", tp, gi)
			groupLevel := audienceLevel{gp + ".audiences", g.Audiences, d.checkAudiences(gp+".audiences", g.Audiences, audiences)}
			above := []audienceLevel{tabLevel, groupLevel}
			for i, t := range g.Tiles {
				d.validateTile(fmt.Sprintf("%s.tiles[%d]", gp, i), t, audiences, above, personal)
			}
			d.validateLinks(gp+".links", g.Links, audiences)
		}
	}
	for i, s := range c.Sites {
		p := fmt.Sprintf("sites[%d]", i)
		d.checkIcon(p, s.Icon)
		d.checkAudiences(p+".audiences", s.Audiences, audiences)
	}
}

// checkTabName makes sure each tab has its own id: the page and links address tabs by name.
func (d *decoder) checkTabName(path, name string, seen map[string]string) {
	if name == "" {
		return // reported as a missing required key
	}
	slug := Slug(name)
	switch other, dup := seen[slug]; {
	case slug == "":
		d.at(path+".name", "%q needs at least one letter or digit", name)
	case dup:
		d.at(path+".name", "%q is the same tab name as %s (names are compared ignoring case and punctuation)", name, other)
	default:
		seen[slug] = path
	}
}

// validateTile checks a tile and its widget; above is the audiences of its tab and group, and
// personal what the personal tiles before it read.
func (d *decoder) validateTile(path string, t Tile, audiences []string, above []audienceLevel, personal *personalTiles) {
	d.checkIcon(path, t.Icon)
	if t.Color != "" && !colorValue.MatchString(t.Color) {
		d.at(path+".color", "%q is not a colour; use '#rgb' or '#rrggbb' in quotes", t.Color)
	}
	tileLevel := audienceLevel{path + ".audiences", t.Audiences, d.checkAudiences(path+".audiences", t.Audiences, audiences)}
	if t.Widget != nil {
		d.validateWidgetURL(path+".widget.url", t.Widget.Address())
		d.validateWidgetTLS(path+".widget", t.Widget.TLS())
		d.validateWidgetKeys(path+".widget", *t.Widget)
		// A mistake in a level's own audiences is reported there; judging the widget against that
		// level would only add a misleading second error.
		levels := slices.Concat(above, []audienceLevel{tileLevel})
		sound := !slices.ContainsFunc(levels, func(l audienceLevel) bool { return !l.sound })
		if figures := t.Widget.Audiences(); d.checkAudiences(path+".widget.audiences", figures, audiences) && sound {
			d.checkWidgetAudiences(path+".widget.audiences", figures, levels)
		}
		if t.Widget.Personal() && tileLevel.sound {
			d.validatePersonalTile(path, t, personal)
		}
	}
}

// validateWidgetURL keeps a widget's url to the app's address alone. Credentials go in the widget's
// secret keys, sent as headers, since an address shows up in errors and logs; and the widget joins
// its own path to the address, so a query or fragment would end up before it. The value is never
// echoed: it may hold a password. An address the URL type already rejected is empty here.
func (d *decoder) validateWidgetURL(path, address string) {
	u, err := url.Parse(address)
	switch {
	case err != nil:
		return
	case u.User != nil:
		d.at(path, "must not hold a user name or password (user:pass@); give credentials as the widget's secret keys")
	case strings.ContainsAny(address, "?#"):
		d.at(path, "must not hold a query (?…) or fragment (#…); give the app's address only")
	}
}

// validateWidgetTLS rejects both TLS options at once: trusting a CA means checking the
// certificate, which skip_tls_verify turns off.
func (d *decoder) validateWidgetTLS(path string, tls WidgetTLS) {
	if tls.CA != nil && tls.SkipVerify {
		d.at(path+".skip_tls_verify", "ca and skip_tls_verify exclude each other")
	}
}

// checkWidgetAudiences makes each entry of a widget's audiences one that can see the tile: a viewer
// in exactly that entry's audiences passes every level. An entry that cannot would read as giving
// the figures to viewers who never see them, and the widget's list would no longer say on its own
// who gets them. The list and every level are sound (checkAudiences).
func (d *decoder) checkWidgetAudiences(path string, list AudienceList, levels []audienceLevel) {
	for i, entry := range list {
		viewer := append(slices.Clone(entry), Everyone)
		if l := slices.IndexFunc(levels, func(l audienceLevel) bool { return !l.audiences.Admits(viewer) }); l >= 0 {
			d.at(fmt.Sprintf("%s[%d]", path, i), "%s cannot see this tile: %s leaves it out", describeEntry(entry), levels[l].path)
		}
	}
}

// describeEntry names an audiences entry as it is written: "admin", or [admin, family].
func describeEntry(entry []string) string {
	if len(entry) == 1 {
		return strconv.Quote(entry[0])
	}
	return "[" + strings.Join(entry, ", ") + "]"
}

// validateWidgetKeys checks what a widget type's own keys need of each other, for the types that
// have such a rule.
func (d *decoder) validateWidgetKeys(path string, w Widget) {
	switch {
	case w.AdGuard != nil:
		d.checkLogin(path, w.AdGuard.Username, w.AdGuard.Password)
	case w.Alertmanager != nil:
		d.validateAlertmanager(path, *w.Alertmanager)
	case w.PBS != nil:
		d.validatePBS(path, *w.PBS)
	case w.Backrest != nil:
		d.checkLogin(path, w.Backrest.Username, w.Backrest.Password)
	}
}

// checkLogin checks that a widget's optional basic auth comes whole: a name without its password
// would only ever be refused.
func (d *decoder) checkLogin(path string, username, password *Secret) {
	if (username == nil) != (password == nil) {
		d.at(path, "username and password go together")
	}
}

// validateAlertmanager allows one way of logging in: Grafana takes a token, Alertmanager's own
// basic auth a username and password, and sending both would leave which one counts to the app.
func (d *decoder) validateAlertmanager(path string, a AlertmanagerWidget) {
	d.checkLogin(path, a.Username, a.Password)
	if a.Token != nil && (a.Username != nil || a.Password != nil) {
		d.at(path, "token and username/password exclude each other; Grafana takes the token, Alertmanager's own login the username and password")
	}
}

// validatePBS checks the datastore's name as PBS does, so a mistake is found with its position
// rather than as a tile with no data; the name goes into the path of the widget's requests, which
// it also keeps to one segment. A limit below an hour would make every machine overdue, and one far
// above a year would overflow as a duration and do the same; no backup schedule needs more.
func (d *decoder) validatePBS(path string, p PBSWidget) {
	if p.Datastore != "" && !pbsDatastore.MatchString(p.Datastore) { // empty: reported as missing
		d.at(path+".datastore", "%q is not a datastore name: PBS names are 3 to 32 letters, digits, \"_\", \".\" and \"-\", starting with a letter, digit or \"_\"", p.Datastore)
	}
	if p.MaxAgeHours < 1 || p.MaxAgeHours > 8760 {
		d.at(path+".max_age_hours", "must be from 1 to 8760 (hours, a year)")
	}
}

func (d *decoder) validateLinks(path string, links []Link, audiences []string) {
	for i, l := range links {
		p := fmt.Sprintf("%s[%d]", path, i)
		d.checkIcon(p, l.Icon)
		if l.IconOnly && l.Icon.Light == "" {
			d.at(p+".icon_only", "needs an icon to show")
		}
		d.checkAudiences(p+".audiences", l.Audiences, audiences)
	}
}

// checkAudiences checks that every name in an item's audiences is an audience, each at its own
// position, and reports whether the list is sound: every entry and name read, and every name known.
func (d *decoder) checkAudiences(path string, list AudienceList, known []string) bool {
	sound := true
	for i, entry := range list {
		sound = sound && len(entry) > 0 // an entry that could not be read was reported then
		for j, name := range entry {
			if name == "" { // likewise a name
				sound = false
				continue
			}
			sound = d.checkAudienceName(d.namePath(path, i, j), name, known) && sound
		}
	}
	return sound
}

// namePath is where the j-th name of the i-th entry of an audiences list was written: the entry
// itself when it is a plain name, so `[admn]` is reported at path[0] as it always was.
func (d *decoder) namePath(path string, i, j int) string {
	p := fmt.Sprintf("%s[%d]", path, i)
	if n := d.nodes[p]; n != nil && n.Kind == yaml.SequenceNode {
		return fmt.Sprintf("%s[%d]", p, j)
	}
	return p
}

// checkAudienceNames checks a plain list of audience names, such as the ones granted to anonymous
// viewers.
func (d *decoder) checkAudienceNames(path string, names, known []string) {
	for i, name := range names {
		d.checkAudienceName(fmt.Sprintf("%s[%d]", path, i), name, known)
	}
}

func (d *decoder) checkAudienceName(path, name string, known []string) bool {
	if !slices.Contains(known, name) {
		d.at(path, "unknown audience %q%s", name, didYouMean(name, known))
		return false
	}
	return true
}

// checkIcon checks the file names of the icon of the item at path: the one name, or each of a
// pair at its own key.
func (d *decoder) checkIcon(path string, ic Icon) {
	if ic.Dark == "" {
		d.checkIconFile(path+".icon", ic.Light)
		return
	}
	d.checkIconFile(path+".icon.light", ic.Light)
	d.checkIconFile(path+".icon.dark", ic.Dark)
}

func (d *decoder) checkIconFile(path, name string) {
	if name != "" && !iconFile.MatchString(name) {
		d.at(path, "%q is not an icon file name (a name like app.svg in the icons directory; svg, png, webp, jpg, jpeg or ico)", name)
	}
}

// at reports an error at the value recorded for path, or at its closest recorded parent.
func (d *decoder) at(path, format string, args ...any) {
	d.errorf(d.nodeFor(path), path, format, args...)
}

// atKey reports an error at a map key (e.g. an audience's name) rather than its value.
func (d *decoder) atKey(path, format string, args ...any) {
	n := d.keys[path]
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
