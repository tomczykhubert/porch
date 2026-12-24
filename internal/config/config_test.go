package config

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestParseFullExample(t *testing.T) {
	c, err := Load("testdata/full.yaml")
	if err != nil {
		t.Fatal(err)
	}
	a := c.Auth
	if a.Mode != "forward" || a.Headers.User != "X-authentik-username" || a.Headers.Groups != "X-authentik-groups" || a.GroupsSeparator != "|" {
		t.Errorf("auth from preset: %+v", a)
	}
	if len(a.TrustedProxies) != 2 || a.TrustedProxies[0].String() != "172.18.0.0/16" || a.TrustedProxies[1].String() != "10.0.0.5/32" {
		t.Errorf("trusted proxies: %v", a.TrustedProxies)
	}
	if got := c.Audiences["admin"].Groups; !reflect.DeepEqual(got, []string{"admins"}) {
		t.Errorf("audience admin: %v", got)
	}
	if got := c.Audiences["alice"]; !reflect.DeepEqual(got, Audience{Users: []string{"alice"}}) {
		t.Errorf("audience alice: %+v", got)
	}
	if c.Search.Engine != "google" || c.Weather == nil || c.Weather.Latitude != 50.06 || c.Weather.Units != "metric" {
		t.Errorf("search/weather: %+v %+v", c.Search, c.Weather)
	}
	if n := c.Notifications.Sources; len(n) != 2 || !slices.Equal(n[0].Topics, Topics{"backups", "alerts"}) || n[0].Token.Env != "NTFY_TOKEN" ||
		!reflect.DeepEqual(n[0].Audiences, AudienceList{{"admin"}}) || n[1].Token != nil {
		t.Errorf("notifications: %+v", n)
	}
	if len(c.Tabs) != 2 || !reflect.DeepEqual(c.Tabs[1].Audiences, AudienceList{{"admin"}}) {
		t.Fatalf("tabs: %+v", c.Tabs)
	}
	photos := c.Tabs[0].Groups[0].Tiles[0]
	if photos.URL != "https://photos.example.com" || photos.Color != "#4250af" || photos.Monitor == nil ||
		photos.Monitor.URL != "http://immich:2283/api/server/ping" || photos.Widget == nil || photos.Widget.Type != "immich" ||
		photos.Widget.Immich == nil || photos.Widget.Immich.URL != "http://immich:2283" || photos.Widget.Immich.APIKey.Env != "IMMICH_API_KEY" {
		t.Errorf("photos tile: %+v monitor=%+v widget=%+v", photos, photos.Monitor, photos.Widget)
	}
	if pve := c.Tabs[1].Groups[0].Tiles[0].Widget; pve == nil || pve.Proxmox == nil || pve.Proxmox.TokenID.Env != "PROXMOX_TOKEN_ID" ||
		pve.Proxmox.TokenSecret.File != "/run/secrets/proxmox_token" || pve.TLS().CA == nil || pve.TLS().CA.File != "/run/secrets/pve-root-ca.pem" {
		t.Errorf("proxmox widget: %+v", pve)
	}
	if alerts := c.Tabs[1].Groups[0].Tiles[1].Widget; alerts == nil || alerts.Alertmanager == nil ||
		alerts.Address() != "http://grafana:3000/api/alertmanager/prometheus-am" || alerts.Secrets()["token"].File != "/run/secrets/grafana_token" ||
		!slices.Equal(alerts.Alertmanager.Filter, []string{`severity!="none"`, `alertname!~"Watchdog|InfoInhibitor"`}) ||
		!slices.Equal(alerts.Fields(), []string{"active", "inhibited"}) {
		t.Errorf("alertmanager widget: %+v", alerts)
	}
	if films := c.Tabs[0].Groups[0].Tiles[1]; films.Monitor == nil || !films.Monitor.Disabled {
		t.Errorf("films monitor: %+v", films.Monitor)
	}
	if radarr := c.Tabs[0].Groups[0].Tiles[3].Widget; radarr == nil || radarr.Radarr == nil || radarr.Radarr.APIKey.Env != "RADARR_API_KEY" ||
		!slices.Equal(radarr.Fields(), []string{"health", "queue"}) {
		t.Errorf("radarr widget: %+v", radarr)
	}
	if paperless := c.Tabs[0].Groups[0].Tiles[4].Widget; paperless == nil || paperless.Paperless == nil || paperless.Paperless.APIKey.Env != "PAPERLESS_API_KEY" ||
		!slices.Equal(paperless.Fields(), []string{"inbox", "correspondents"}) {
		t.Errorf("paperless widget: %+v", paperless)
	}
	fitness := c.Tabs[0].Groups[0].Tiles[5]
	if w := fitness.Widget; w == nil || w.SparkyFitness == nil || w.SparkyFitness.APIKey.Env != "SPARKYFITNESS_KEY_ALICE" ||
		!slices.Equal(w.Fields(), []string{"eaten", "net"}) || !w.Personal() || c.Person(fitness) != "alice" {
		t.Errorf("sparkyfitness widget: %+v", w)
	}
	if seerr := c.Tabs[0].Groups[0].Tiles[2].Widget; seerr == nil || seerr.Seerr == nil || seerr.Seerr.APIKey.File != "/run/secrets/seerr_api_key" ||
		!slices.Equal(seerr.Fields(), []string{"pending", "approved", "issues"}) || !reflect.DeepEqual(seerr.Audiences(), AudienceList{{"admin"}}) {
		t.Errorf("seerr widget: %+v", seerr)
	}
	if got := c.Tabs[1].Groups[0].Links[0].Name; got != "Backblaze" {
		t.Errorf("group link: %q", got)
	}
	if got := c.Tabs[1].Groups[0].Links[1].Icon; got != (Icon{Light: "git-black.svg", Dark: "git-white.svg"}) {
		t.Errorf("group link icon: %+v", got)
	}
	if got := c.Tabs[1].Groups[0].Links[2].Audiences; !reflect.DeepEqual(got, AudienceList{{"admin", "family"}}) {
		t.Errorf("group link of several audiences at once: %v", got)
	}
	if got := c.Tabs[1].Groups[0].Links[3].Audiences; !reflect.DeepEqual(got, AudienceList{{"alice"}}) {
		t.Errorf("group link of one person: %v", got)
	}
	if len(c.Sites) != 2 || !reflect.DeepEqual(c.Sites[1].Audiences, AudienceList{{"admin"}}) {
		t.Errorf("sites: %+v", c.Sites)
	}
}

func TestDefaults(t *testing.T) {
	for name, c := range map[string]*Config{"Default()": Default(), "version only": mustParse(t, "version: 1\n")} {
		if c.Version != 1 || c.Locale != "en" || c.Theme != "system" || c.Auth.Mode != "none" ||
			c.Search.Engine != "duckduckgo" || c.Auth.GroupsSeparator != "," || c.Weather != nil || !c.ThemeSwitch || !c.ServiceWorker {
			t.Errorf("%s: %+v", name, c)
		}
	}
	c := mustParse(t, "version: 1\nweather: { latitude: 0, longitude: 0 }\n")
	if c.Weather == nil || c.Weather.Units != "metric" {
		t.Errorf("weather defaults: %+v", c.Weather)
	}
}

func TestTileIsOnThePageUnlessItSaysOtherwise(t *testing.T) {
	c := mustParse(t, "version: 1\ntabs:\n  - name: Home\n    groups:\n      - tiles:\n          - { name: A, url: \"https://a.example\" }\n          - { name: B, url: \"https://b.example\", page: false }\n")
	tiles := c.Tabs[0].Groups[0].Tiles
	if !tiles[0].Page || tiles[1].Page {
		t.Errorf("page of A and B: %v and %v, want true and false", tiles[0].Page, tiles[1].Page)
	}
}

func TestTabHasTheOtherAppsButtonWhenItSaysSo(t *testing.T) {
	c := mustParse(t, "version: 1\ntabs:\n  - name: Home\n    other_apps: true\n    groups:\n      - tiles:\n          - { name: A, url: \"https://a.example\", page: false }\n  - name: Work\n    groups:\n      - tiles:\n          - { name: B, url: \"https://b.example\" }\n")
	if !c.Tabs[0].OtherApps || c.Tabs[1].OtherApps {
		t.Errorf("other_apps of Home and Work: %v and %v, want true and false", c.Tabs[0].OtherApps, c.Tabs[1].OtherApps)
	}
}

// YAML gives the boolean tag to true, True, TRUE and the false forms; yes, no, on and off stay
// text, so they are errors.
func TestBooleanKeysAcceptEveryYAMLSpelling(t *testing.T) {
	const tile = "version: 1\ntabs:\n  - name: Home\n    groups:\n      - tiles:\n          - { name: A, url: \"https://a.example\", %s }\n"
	keys := []struct {
		name string
		src  string // with one %s for the value
		read func(*Config) bool
	}{
		{"theme_switch", "version: 1\ntheme_switch: %s\n", func(c *Config) bool { return c.ThemeSwitch }},
		{"service_worker", "version: 1\nservice_worker: %s\n", func(c *Config) bool { return c.ServiceWorker }},
		{"monitor", fmt.Sprintf(tile, "monitor: %s"), func(c *Config) bool { return !c.Tabs[0].Groups[0].Tiles[0].Monitor.Disabled }},
		{"page", fmt.Sprintf(tile, "page: %s"), func(c *Config) bool { return c.Tabs[0].Groups[0].Tiles[0].Page }},
		{"icon_only", "version: 1\ntabs:\n  - name: Home\n    groups:\n      - links:\n          - { name: Docs, url: \"https://docs.example.com\", icon: docs.svg, icon_only: %s }\n",
			func(c *Config) bool { return c.Tabs[0].Groups[0].Links[0].IconOnly }},
		{"skip_tls_verify", strings.Replace(widgetTileSrc(t, "immich", "https://app.example", "skip_tls_verify: VALUE"), "VALUE", "%s", 1),
			func(c *Config) bool { return c.Tabs[0].Groups[0].Tiles[0].Widget.TLS().SkipVerify }},
	}
	spellings := map[string]bool{"true": true, "True": true, "TRUE": true, "false": false, "False": false, "FALSE": false}
	for _, key := range keys {
		for spelling, want := range spellings {
			c, err := Parse("test.yaml", []byte(fmt.Sprintf(key.src, spelling)))
			if err != nil {
				t.Errorf("%s: %s: %v", key.name, spelling, err)
				continue
			}
			if got := key.read(c); got != want {
				t.Errorf("%s: %s reads as %v, want %v", key.name, spelling, got, want)
			}
		}
		for _, spelling := range []string{"yes", "no", "on", "off"} {
			if _, err := Parse("test.yaml", []byte(fmt.Sprintf(key.src, spelling))); err == nil {
				t.Errorf("%s: %s is accepted, want an error", key.name, spelling)
			}
		}
	}
}

func mustParse(t *testing.T, src string) *Config {
	t.Helper()
	c, err := Parse("test.yaml", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func parseErrors(t *testing.T, src string) []Error {
	t.Helper()
	_, err := Parse("test.yaml", []byte(src))
	var errs *Errors
	if !errors.As(err, &errs) {
		t.Fatalf("want *Errors, got %v", err)
	}
	return errs.List
}

func TestErrors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want []Error
	}{
		{"unknown key with suggestion", "version: 1\nauth:\n  trusted_proxy: [10.0.0.1]\n",
			[]Error{{3, 3, "auth", `unknown key "trusted_proxy" (did you mean "trusted_proxies"?)`}}},
		{"unknown key without suggestion", "version: 1\ncolour_scheme: dark\n",
			[]Error{{2, 1, "", `unknown key "colour_scheme"`}}},
		{"setting given twice", "version: 1\ntheme: dark\nlocale: en\ntheme: light\n",
			[]Error{{4, 1, "", `duplicate key "theme" (first at line 2)`}}},
		{"name given twice", "version: 1\naudiences:\n  admin: { groups: [a] }\n  admin: { groups: [b] }\n",
			[]Error{{4, 3, "audiences", `duplicate key "admin" (first at line 3)`}}},
		{"URL without scheme", "version: 1\ntabs:\n  - name: Home\n    groups:\n      - tiles:\n          - name: Photos\n            url: photos.example.com\n",
			[]Error{{7, 18, "tabs[0].groups[0].tiles[0].url", `"photos.example.com" is not a URL (add https://)`}}},
		{"URL with another scheme", "version: 1\nsites:\n  - name: FTP\n    url: ftp://files.example.com\n",
			[]Error{{4, 10, "sites[0].url", `"ftp://files.example.com" is not an http(s) URL`}}},
		{"URL with credentials and a wrong scheme: they are not shown", "version: 1\ntabs:\n  - name: Home\n    groups:\n      - tiles:\n          - name: Photos\n            url: \"htps://porch:pa55@photos.example.com\"\n",
			[]Error{{7, 18, "tabs[0].groups[0].tiles[0].url", `"htps://***@photos.example.com" is not an http(s) URL`}}},
		{"URL with credentials and no scheme: they are not shown", "version: 1\nsites:\n  - name: A\n    url: porch:pa55@a.example\n",
			[]Error{{4, 10, "sites[0].url", `"***@a.example" is not a URL (add https://)`}}},
		{"enum with suggestion", "version: 1\ntheme: drak\n",
			[]Error{{2, 8, "theme", `unknown value "drak" (did you mean "dark"?); one of: system, dark, light`}}},
		{"missing required key", "version: 1\nsites:\n  - url: https://a.example\n",
			[]Error{{3, 5, "sites[0]", `missing required key "name"`}}},
		{"empty required value", "version: 1\nsites:\n  - name: \"\"\n    url: https://a.example\n",
			[]Error{{3, 11, "sites[0].name", "must not be empty"}}},
		{"null required value", "version: 1\nsites:\n  - name:\n    url: https://a.example\n",
			[]Error{{3, 5, "sites[0]", `missing required key "name"`}}},
		{"list expected", "version: 1\ntabs: Home\n",
			[]Error{{2, 7, "tabs", `expected a list, got "Home"`}}},
		{"number expected", "version: 1\nweather:\n  latitude: north\n  longitude: 19\n",
			[]Error{{3, 13, "weather.latitude", `expected a number, got "north"`}}},
		{"missing version", "locale: en\n",
			[]Error{{1, 1, "", `missing required key "version"`}}},
		{"unsupported version", "version: 2\n",
			[]Error{{1, 10, "version", "unsupported version 2 (this Porch reads version 1)"}}},
		{"forward without trusted proxies", "version: 1\nauth:\n  mode: forward\n  preset: authelia\n",
			[]Error{{3, 3, "auth", "mode forward needs trusted_proxies: the addresses of the proxy allowed to send the headers"}}},
		{"forward without headers", "version: 1\nauth:\n  mode: forward\n  trusted_proxies: [10.0.0.1]\n",
			[]Error{{3, 3, "auth", "mode forward needs the header names: set preset, or headers.user and headers.groups"}}},
		{"bad CIDR", "version: 1\nauth:\n  trusted_proxies: [10.0.0.0/33]\n",
			[]Error{{3, 21, "auth.trusted_proxies[0]", `"10.0.0.0/33" is not an IP address or CIDR (e.g. 172.18.0.0/16)`}}},
		{"unknown audience", "version: 1\naudiences:\n  admin:\n    groups: [admins]\nsites:\n  - name: Router\n    url: https://192.168.1.1\n    audiences: [admn]\n",
			[]Error{{8, 17, "sites[0].audiences[0]", `unknown audience "admn" (did you mean "admin"?)`}}},
		{"audiences given as one name", siteAudiencesSrc("admin"),
			[]Error{{8, 16, "sites[0].audiences", `expected a list, got "admin"`}}},
		{"an empty audience", siteAudiencesSrc("[~]"),
			[]Error{{8, 17, "sites[0].audiences[0]", `expected an audience's name, got "~"`}}},
		{"an entry without names", siteAudiencesSrc("[[]]"),
			[]Error{{8, 17, "sites[0].audiences[0]", "lists no audience; write a name, or the names a viewer must all be in"}}},
		{"an entry that is a mapping", siteAudiencesSrc("[{a: b}]"),
			[]Error{{8, 17, "sites[0].audiences[0]", "expected an audience's name or a list of names, got a mapping (key: value)"}}},
		{"a list inside an entry", siteAudiencesSrc("[[admin, [family]]]"),
			[]Error{{8, 25, "sites[0].audiences[0][1]", "expected an audience's name, got a list"}}},
		{"an empty name in an entry", siteAudiencesSrc("[[admin, ~]]"),
			[]Error{{8, 25, "sites[0].audiences[0][1]", `expected an audience's name, got "~"`}}},
		{"everyone among names a viewer must all be in", siteAudiencesSrc("[[everyone, admin]]"),
			[]Error{{8, 18, "sites[0].audiences[0][0]", `"everyone" changes nothing among names a viewer must all be in; leave it out`}}},
		{"an unknown audience in an entry", siteAudiencesSrc("[[family, admn]]"),
			[]Error{{8, 26, "sites[0].audiences[0][1]", `unknown audience "admn" (did you mean "admin"?)`}}},
		{"an unknown audience after a wrong entry", siteAudiencesSrc("[[], admn]"),
			[]Error{
				{8, 17, "sites[0].audiences[0]", "lists no audience; write a name, or the names a viewer must all be in"},
				{8, 21, "sites[0].audiences[1]", `unknown audience "admn" (did you mean "admin"?)`},
			}},
		{"reserved audience", "version: 1\naudiences:\n  everyone:\n    groups: [all]\n",
			[]Error{{3, 3, "audiences.everyone", `"everyone" is built in; every viewer is in it`}}},
		{"bad audience name", "version: 1\naudiences:\n  Admins:\n    groups: [admins]\n",
			[]Error{{3, 3, "audiences.Admins", `audience name "Admins": use lowercase letters, digits, - and _`}}},
		{"audience without groups or users", "version: 1\naudiences:\n  admin: {}\n",
			[]Error{{3, 3, "audiences.admin", "needs groups (the proxy's groups of its viewers) or users (their user names)"}}},
		{"audience with no value", "version: 1\naudiences:\n  admin:\n",
			[]Error{{3, 3, "audiences.admin", "needs groups (the proxy's groups of its viewers) or users (their user names)"}}},
		{"audience with groups and users", userAudienceSrc("{ groups: [family], users: [alice] }"),
			[]Error{{7, 3, "audiences.alice", "has groups and users; an audience takes one of them: split it into two audiences and list both where it is used"}}},
		{"audience of no groups", userAudienceSrc("{ groups: [] }"),
			[]Error{{7, 20, "audiences.alice.groups", "must not be empty"}}},
		{"audience of no users", userAudienceSrc("{ users: [] }"),
			[]Error{{7, 19, "audiences.alice.users", "must not be empty"}}},
		{"an empty user name", userAudienceSrc(`{ users: [alice, ""] }`),
			[]Error{{7, 27, "audiences.alice.users[1]", "a user name must not be empty"}}},
		{"a user name with a space around it", userAudienceSrc(`{ users: [" alice"] }`),
			[]Error{{7, 20, "audiences.alice.users[0]", `" alice" has a space or tab at its start or end; the proxy's user header is read without them, so it would never match`}}},
		{"a user name with a tab around it", userAudienceSrc(`{ users: ["alice\t"] }`),
			[]Error{{7, 20, "audiences.alice.users[0]", `"alice\t" has a space or tab at its start or end; the proxy's user header is read without them, so it would never match`}}},
		{"a user listed twice", userAudienceSrc("{ users: [alice, alice] }"),
			[]Error{{7, 27, "audiences.alice.users[1]", `"alice" is listed twice`}}},
		{"an audience of users without a login", "version: 1\naudiences:\n  alice: { users: [alice] }\n",
			[]Error{{3, 19, "audiences.alice.users", "an audience of users needs auth.mode forward; with mode none every viewer is anonymous"}}},
		{"an audience of users granted to anonymous viewers", "version: 1\nauth:\n  mode: forward\n  preset: authelia\n  trusted_proxies: [10.0.0.1]\n  anonymous_audiences: [alice]\naudiences:\n  alice: { users: [alice] }\n",
			[]Error{{6, 25, "auth.anonymous_audiences[0]", `"alice" is an audience of users; an anonymous viewer has no user name`}}},
		{"an audience of groups without the groups header", "version: 1\nauth:\n  mode: forward\n  headers: { user: Remote-User }\n  trusted_proxies: [10.0.0.1]\naudiences:\n  admin: { groups: [admins] }\n",
			[]Error{{3, 3, "auth", "audiences of groups need the groups header: set preset or headers.groups"}}},
		{"custom search without {query}", "version: 1\nsearch:\n  engine: custom\n  url: https://search.example.com/\n",
			[]Error{{4, 8, "search.url", "must contain {query} where the search text goes"}}},
		{"searxng without url", "version: 1\nsearch:\n  engine: searxng\n",
			[]Error{{3, 3, "search", "engine searxng needs url: the instance's base address"}}},
		{"no topics", "version: 1\nnotifications:\n  sources:\n    - name: Home\n      url: http://ntfy\n      topics: []\n",
			[]Error{{6, 15, "notifications.sources[0].topics", "must not be empty"}}},
		{"topics that are not a list: the value is not shown", "version: 1\nnotifications:\n  sources:\n    - name: Home\n      url: http://ntfy\n      topics: s3cret-topic\n",
			[]Error{{6, 15, "notifications.sources[0].topics", "expected a list of topics"}}},
		{"a wrong topic's name: the value is not shown", "version: 1\nnotifications:\n  sources:\n    - name: Home\n      url: http://ntfy\n      topics: [home, s3cret/topic]\n",
			[]Error{{6, 22, "notifications.sources[0].topics[1]", "not a topic's name: 1 to 64 letters, digits, - and _"}}},
		{"two notification sources of one name", "version: 1\nnotifications:\n  sources:\n    - name: Home\n      url: http://ntfy\n      topics: [a]\n    - { name: Home, url: http://ntfy, topics: [b] }\n",
			[]Error{{7, 15, "notifications.sources[1].name", `"Home" is the name of another source`}}},
		{"an ntfy token and a login", "version: 1\nnotifications:\n  sources:\n    - name: Home\n      url: http://ntfy\n      topics: [a]\n      token: { env: T }\n      username: { env: U }\n      password: { env: P }\n",
			[]Error{{4, 7, "notifications.sources[0]", "token and username/password exclude each other"}}},
		{"notifications for an unknown audience", "version: 1\nnotifications:\n  sources:\n    - name: Home\n      url: http://ntfy\n      topics: [a]\n      audiences: [admin]\n",
			[]Error{{7, 19, "notifications.sources[0].audiences[0]", `unknown audience "admin"`}}},
		{"latitude out of range", "version: 1\nweather: { latitude: 91, longitude: 0 }\n",
			[]Error{{2, 22, "weather.latitude", "91 is out of range -90 to 90"}}},
		{"icon with a path", "version: 1\nsites:\n  - name: A\n    url: https://a.example\n    icon: ../secret.svg\n",
			[]Error{{5, 11, "sites[0].icon", `"../secret.svg" is not an icon file name (a name like app.svg in the icons directory; svg, png, webp, jpg, jpeg or ico)`}}},
		{"bad colour", "version: 1\ntabs:\n  - name: Home\n    groups:\n      - tiles:\n          - name: A\n            url: https://a.example\n            color: blue\n",
			[]Error{{8, 20, "tabs[0].groups[0].tiles[0].color", `"blue" is not a colour; use '#rgb' or '#rrggbb' in quotes`}}},
		{"page of the wrong type", "version: 1\ntabs:\n  - name: Home\n    groups:\n      - tiles:\n          - name: A\n            url: https://a.example\n            page: maybe\n",
			[]Error{{8, 19, "tabs[0].groups[0].tiles[0].page", "expected true or false, got \"maybe\""}}},
		{"other_apps item among the tiles", "version: 1\ntabs:\n  - name: Home\n    groups:\n      - tiles:\n          - other_apps: {}\n",
			[]Error{{6, 13, "tabs[0].groups[0].tiles[0]", `other_apps is a key of the tab now: remove this item and write "other_apps: true" in the tab "Home"`}}},
		{"other_apps item in a tab that names itself later", "version: 1\ntabs:\n  - groups:\n      - tiles:\n          - other_apps: {}\n    name: Work\n",
			[]Error{{5, 13, "tabs[0].groups[0].tiles[0]", `other_apps is a key of the tab now: remove this item and write "other_apps: true" in the tab "Work"`}}},
		{"other_apps beside a tile's keys", "version: 1\ntabs:\n  - name: Home\n    groups:\n      - tiles:\n          - name: A\n            url: https://a.example\n            other_apps: {}\n",
			[]Error{{8, 13, "tabs[0].groups[0].tiles[0]", `unknown key "other_apps": other_apps is a key of the tab now; write "other_apps: true" beside the tab's name`}}},
		{"other_apps on a group", "version: 1\ntabs:\n  - name: Home\n    groups:\n      - other_apps: true\n        tiles: []\n",
			[]Error{{5, 9, "tabs[0].groups[0]", `unknown key "other_apps": other_apps is a key of the tab now; write "other_apps: true" beside the tab's name`}}},
		{"other_apps of the wrong type", "version: 1\ntabs:\n  - name: Home\n    other_apps: {}\n",
			[]Error{{4, 17, "tabs[0].other_apps", "expected true or false, got a mapping (key: value)"}}},
		{"monitor of the wrong shape", "version: 1\ntabs:\n  - name: Home\n    groups:\n      - tiles:\n          - name: A\n            url: https://a.example\n            monitor: [x]\n",
			[]Error{{8, 22, "tabs[0].groups[0].tiles[0].monitor", "expected false or { url: ... }, got a list"}}},
		{"widget without type", "version: 1\ntabs:\n  - name: Home\n    groups:\n      - tiles:\n          - name: A\n            url: https://a.example\n            widget: { url: https://a.example }\n",
			[]Error{{8, 21, "tabs[0].groups[0].tiles[0].widget", `missing required key "type"`}}},
		{"immich widget without its key", "version: 1\ntabs:\n  - name: Home\n    groups:\n      - tiles:\n          - name: A\n            url: https://a.example\n            widget: { type: immich, url: \"http://immich:2283\" }\n",
			[]Error{{8, 21, "tabs[0].groups[0].tiles[0].widget", `missing required key "api_key"`}}},
		{"immich widget with a misspelt key", "version: 1\ntabs:\n  - name: Home\n    groups:\n      - tiles:\n          - name: A\n            url: https://a.example\n            widget: { type: immich, url: \"http://immich:2283\", apikey: { env: K } }\n",
			[]Error{
				{8, 21, "tabs[0].groups[0].tiles[0].widget", `missing required key "api_key"`},
				{8, 64, "tabs[0].groups[0].tiles[0].widget", `unknown key "apikey" (did you mean "api_key"?)`},
			}},
		{"proxmox widget without its token secret", "version: 1\ntabs:\n  - name: Home\n    groups:\n      - tiles:\n          - name: A\n            url: https://a.example\n            widget: { type: proxmox, url: \"https://pve.example:8006\", token_id: { env: T } }\n",
			[]Error{{8, 21, "tabs[0].groups[0].tiles[0].widget", `missing required key "token_secret"`}}},
		{"ca and skip_tls_verify together", "version: 1\ntabs:\n  - name: Home\n    groups:\n      - tiles:\n          - name: A\n            url: https://a.example\n            widget: { type: immich, url: \"http://immich\", api_key: { env: K }, ca: { file: ca.pem }, skip_tls_verify: true }\n",
			[]Error{{8, 119, "tabs[0].groups[0].tiles[0].widget.skip_tls_verify", "ca and skip_tls_verify exclude each other"}}},
		{"adguard with a username but no password", "version: 1\ntabs:\n  - name: Home\n    groups:\n      - tiles:\n          - name: A\n            url: https://a.example\n            widget: { type: adguard, url: \"http://adguard\", username: { env: U } }\n",
			[]Error{{8, 21, "tabs[0].groups[0].tiles[0].widget", "username and password go together"}}},
		{"adguard with a password but no username", "version: 1\ntabs:\n  - name: Home\n    groups:\n      - tiles:\n          - name: A\n            url: https://a.example\n            widget: { type: adguard, url: \"http://adguard\", password: { env: P } }\n",
			[]Error{{8, 21, "tabs[0].groups[0].tiles[0].widget", "username and password go together"}}},
		{"backrest with a username but no password", widgetTileSrc(t, "backrest", "http://backrest:9898", "username: { env: U }"),
			[]Error{{8, 21, "tabs[0].groups[0].tiles[0].widget", "username and password go together"}}},
		{"backrest with a password but no username", widgetTileSrc(t, "backrest", "http://backrest:9898", "password: { env: P }"),
			[]Error{{8, 21, "tabs[0].groups[0].tiles[0].widget", "username and password go together"}}},
		{"backrest with a misspelt field", widgetTileSrc(t, "backrest", "http://backrest:9898", "fields: [failng]"),
			[]Error{{8, 77, "tabs[0].groups[0].tiles[0].widget.fields[0]", `unknown value "failng" (did you mean "failing"?); one of: overdue, last_backup, failing, failed, added`}}},
		{"jellyfin with a misspelt field", widgetTileSrc(t, "jellyfin", "http://jellyfin:8096", "fields: [playng]"),
			[]Error{{8, 98, "tabs[0].groups[0].tiles[0].widget.fields[0]", `unknown value "playng" (did you mean "playing"?); one of: playing, paused, movies, series, episodes, albums, songs, books, music_videos, collections`}}},
		{"qbittorrent with qBittorrent's filter name for a field", widgetTileSrc(t, "qbittorrent", "http://qbittorrent:8080", "fields: [downloading]"),
			[]Error{{8, 104, "tabs[0].groups[0].tiles[0].widget.fields[0]", `unknown value "downloading" (did you mean "download"?); one of: download, upload, unfinished, errored`}}},
		{"sure with a misspelt field", widgetTileSrc(t, "sure", "http://sure:3000", "fields: [networth]"),
			[]Error{{15, 90, "tabs[0].groups[0].tiles[0].widget.fields[0]", `unknown value "networth" (did you mean "net_worth"?); one of: spent, income, net_worth, left, budget, assets, liabilities`}}},
		{"alertmanager with a username but no password", widgetTileSrc(t, "alertmanager", "http://alertmanager", "username: { env: U }"),
			[]Error{{8, 21, "tabs[0].groups[0].tiles[0].widget", "username and password go together"}}},
		{"alertmanager with a token and a login", widgetTileSrc(t, "alertmanager", "http://alertmanager", "token: { env: T }, username: { env: U }, password: { env: P }"),
			[]Error{{8, 21, "tabs[0].groups[0].tiles[0].widget", "token and username/password exclude each other; Grafana takes the token, Alertmanager's own login the username and password"}}},
		{"alertmanager with a token and a password alone", widgetTileSrc(t, "alertmanager", "http://alertmanager", "token: { env: T }, password: { env: P }"),
			[]Error{
				{8, 21, "tabs[0].groups[0].tiles[0].widget", "username and password go together"},
				{8, 21, "tabs[0].groups[0].tiles[0].widget", "token and username/password exclude each other; Grafana takes the token, Alertmanager's own login the username and password"},
			}},
		{"pbs without a datastore", pbsSrc(""),
			[]Error{{8, 21, "tabs[0].groups[0].tiles[0].widget", `missing required key "datastore"`}}},
		{"pbs with an empty datastore", pbsSrc(`datastore: ""`),
			[]Error{{8, 118, "tabs[0].groups[0].tiles[0].widget.datastore", "must not be empty"}}},
		{"pbs with a space in the datastore's name", pbsSrc(`datastore: "my store"`),
			[]Error{{8, 118, "tabs[0].groups[0].tiles[0].widget.datastore", pbsNameError(`"my store"`)}}},
		{"pbs with a datastore that leaves the path", pbsSrc(`datastore: ../x`),
			[]Error{{8, 118, "tabs[0].groups[0].tiles[0].widget.datastore", pbsNameError(`"../x"`)}}},
		{"pbs with a datastore starting with a dash", pbsSrc(`datastore: -ab`),
			[]Error{{8, 118, "tabs[0].groups[0].tiles[0].widget.datastore", pbsNameError(`"-ab"`)}}},
		{"pbs with a datastore of two characters", pbsSrc(`datastore: ab`),
			[]Error{{8, 118, "tabs[0].groups[0].tiles[0].widget.datastore", pbsNameError(`"ab"`)}}},
		{"pbs with a datastore of 33 characters", pbsSrc(`datastore: ` + strings.Repeat("a", 33)),
			[]Error{{8, 118, "tabs[0].groups[0].tiles[0].widget.datastore", pbsNameError(`"` + strings.Repeat("a", 33) + `"`)}}},
		{"pbs with a limit of 0", pbsSrc(`datastore: local, max_age_hours: 0`),
			[]Error{{8, 140, "tabs[0].groups[0].tiles[0].widget.max_age_hours", "must be from 1 to 8760 (hours, a year)"}}},
		{"pbs with a negative limit", pbsSrc(`datastore: local, max_age_hours: -1`),
			[]Error{{8, 140, "tabs[0].groups[0].tiles[0].widget.max_age_hours", "must be from 1 to 8760 (hours, a year)"}}},
		{"pbs with a limit past a year", pbsSrc(`datastore: local, max_age_hours: 8761`),
			[]Error{{8, 140, "tabs[0].groups[0].tiles[0].widget.max_age_hours", "must be from 1 to 8760 (hours, a year)"}}},
		{"pbs with a limit written as a duration", pbsSrc(`datastore: local, max_age_hours: 26h`),
			[]Error{{8, 140, "tabs[0].groups[0].tiles[0].widget.max_age_hours", `expected a whole number, got "26h"`}}},
		{"pbs with a misspelt field", pbsSrc(`datastore: local, fields: [overdu]`),
			[]Error{{8, 134, "tabs[0].groups[0].tiles[0].widget.fields[0]", `unknown value "overdu" (did you mean "overdue"?); one of: overdue, last_backup, usage, failed`}}},
		{"widget url with credentials", "version: 1\ntabs:\n  - name: Home\n    groups:\n      - tiles:\n          - name: A\n            url: https://a.example\n            widget: { type: immich, url: \"http://porch:pa55@immich:2283\", api_key: { env: K } }\n",
			[]Error{{8, 42, "tabs[0].groups[0].tiles[0].widget.url", "must not hold a user name or password (user:pass@); give credentials in the secret keys"}}},
		{"widget url with a query", "version: 1\ntabs:\n  - name: Home\n    groups:\n      - tiles:\n          - name: A\n            url: https://a.example\n            widget: { type: immich, url: \"http://immich:2283/?key=x\", api_key: { env: K } }\n",
			[]Error{{8, 42, "tabs[0].groups[0].tiles[0].widget.url", "must not hold a query (?…) or fragment (#…); give the app's address only"}}},
		{"widget url with a fragment", "version: 1\ntabs:\n  - name: Home\n    groups:\n      - tiles:\n          - name: A\n            url: https://a.example\n            widget: { type: immich, url: \"http://immich:2283/#top\", api_key: { env: K } }\n",
			[]Error{{8, 42, "tabs[0].groups[0].tiles[0].widget.url", "must not hold a query (?…) or fragment (#…); give the app's address only"}}},
		{"unknown widget type", "version: 1\ntabs:\n  - name: Home\n    groups:\n      - tiles:\n          - name: A\n            url: https://a.example\n            widget: { type: imich, url: \"http://immich:2283\" }\n",
			[]Error{{8, 29, "tabs[0].groups[0].tiles[0].widget.type", `unknown widget type "imich" (did you mean "immich"?); one of: immich, proxmox, adguard, alertmanager, pbs, backrest, jellyfin, seerr, sonarr, radarr, bazarr, paperless, cleanuparr, qbittorrent, aurral, sparkyfitness, sure`}}},
		{"a misspelt field", seerrFieldsSrc("[pendng]"),
			[]Error{{8, 87, "tabs[0].groups[0].tiles[0].widget.fields[0]", `unknown value "pendng" (did you mean "pending"?); one of: pending, processing, issues, approved, completed, total`}}},
		{"four fields", seerrFieldsSrc("[pending, total, issues, approved]"),
			[]Error{{8, 111, "tabs[0].groups[0].tiles[0].widget.fields[3]", "at most 3 fields fit a tile"}}},
		{"a field listed twice", seerrFieldsSrc("[pending, pending]"),
			[]Error{{8, 96, "tabs[0].groups[0].tiles[0].widget.fields[1]", `"pending" is listed twice`}}},
		{"an empty list of fields", seerrFieldsSrc("[]"),
			[]Error{{8, 86, "tabs[0].groups[0].tiles[0].widget.fields", "lists no field; leave the key out for the defaults"}}},
		{"fields given as one name", seerrFieldsSrc("pending"),
			[]Error{{8, 86, "tabs[0].groups[0].tiles[0].widget.fields", `expected a list, got "pending"`}}},
		{"a field that is not a name", seerrFieldsSrc("[pending, [issues]]"),
			[]Error{{8, 96, "tabs[0].groups[0].tiles[0].widget.fields[1]", "expected text, got a list"}}},
		{"an empty field", seerrFieldsSrc("[pending, ~]"),
			[]Error{{8, 96, "tabs[0].groups[0].tiles[0].widget.fields[1]", `expected a field's name, got "~"`}}},
		{"a widget's audience the tile leaves out", "version: 1\naudiences:\n  admin: { groups: [a] }\n  family: { groups: [f] }\ntabs:\n  - name: Home\n    groups:\n      - tiles:\n          - name: A\n            url: https://a.example\n            audiences: [admin]\n" +
			`            widget: { type: seerr, url: "http://seerr", api_key: { env: K }, audiences: [family] }` + "\n",
			[]Error{{12, 90, "tabs[0].groups[0].tiles[0].widget.audiences[0]", `"family" cannot see this tile: tabs[0].groups[0].tiles[0].audiences leaves it out`}}},
		{"duplicate tab names", "version: 1\ntabs:\n  - name: Home\n  - name: Server\n  - name: \"home!\"\n",
			[]Error{{5, 11, "tabs[2].name", `"home!" is the same tab name as tabs[0] (names are compared ignoring case and punctuation)`}}},
		{"tab name without letters", "version: 1\ntabs:\n  - name: \"!!\"\n",
			[]Error{{3, 11, "tabs[0].name", `"!!" needs at least one letter or digit`}}},
		{"icon pair without its dark file", "version: 1\nsites:\n  - name: A\n    url: https://a.example\n    icon: { light: a.svg }\n",
			[]Error{{5, 11, "sites[0].icon", `missing required key "dark"`}}},
		{"icon pair with a misspelt key", "version: 1\nsites:\n  - name: A\n    url: https://a.example\n    icon: { light: a.svg, drak: b.svg }\n",
			[]Error{
				{5, 11, "sites[0].icon", `missing required key "dark"`},
				{5, 27, "sites[0].icon", `unknown key "drak" (did you mean "dark"?)`},
			}},
		{"icon pair with a file that is no icon", "version: 1\nsites:\n  - name: A\n    url: https://a.example\n    icon: { light: a.svg, dark: b.txt }\n",
			[]Error{{5, 33, "sites[0].icon.dark", `"b.txt" is not an icon file name (a name like app.svg in the icons directory; svg, png, webp, jpg, jpeg or ico)`}}},
		{"background of an unknown word", "version: 1\nbackground: wallpaper\n",
			[]Error{{2, 13, "background", `expected plain or { image: FILE }, got "wallpaper"`}}},
		{"background without its image", "version: 1\nbackground: { blur: 4 }\n",
			[]Error{{2, 13, "background", `missing required key "image"`}}},
		{"background with an empty image", "version: 1\nbackground: { image: \"\", dim: 80 }\n",
			[]Error{{2, 22, "background.image", "must not be empty"}}},
		{"background with a misspelt key", "version: 1\nbackground: { image: a.jpg, dimm: 50 }\n",
			[]Error{{2, 29, "background", `unknown key "dimm" (did you mean "dim"?)`}}},
		{"background image with a path", "version: 1\nbackground: { image: ../a.jpg }\n",
			[]Error{{2, 22, "background.image", `"../a.jpg" is not an image file name (a name like mountains.jpg in the icons directory; svg, png, webp, jpg, jpeg or ico)`}}},
		{"background pair with a file that is no image", "version: 1\nbackground:\n  image: { light: a.jpg, dark: b.txt }\n",
			[]Error{{3, 32, "background.image.dark", `"b.txt" is not an image file name (a name like mountains.jpg in the icons directory; svg, png, webp, jpg, jpeg or ico)`}}},
		{"background blur out of range", "version: 1\nbackground: { image: a.jpg, blur: 21 }\n",
			[]Error{{2, 35, "background.blur", "21 is out of range 0 to 20"}}},
		{"background blur that is no number", "version: 1\nbackground: { image: a.jpg, blur: soft }\n",
			[]Error{{2, 35, "background.blur", `expected a whole number, got "soft"`}}},
		{"background dim out of range", "version: 1\nbackground:\n  image: a.jpg\n  dim: 101\n",
			[]Error{{4, 8, "background.dim", "101 is out of range 0 to 100"}}},
		{"background dim below 0", "version: 1\nbackground: { image: a.jpg, dim: -1 }\n",
			[]Error{{2, 34, "background.dim", "-1 is out of range 0 to 100"}}},
		{"icon given as a list", "version: 1\nsites:\n  - name: A\n    url: https://a.example\n    icon: [a.svg]\n",
			[]Error{{5, 11, "sites[0].icon", "expected a file name or { light: FILE, dark: FILE }, got a list"}}},
		{"icon_only with an empty icon pair", "version: 1\ntabs:\n  - name: Home\n    groups:\n      - links:\n          - { name: Docs, url: \"https://docs.example.com\", icon: {}, icon_only: true }\n",
			[]Error{
				{6, 66, "tabs[0].groups[0].links[0].icon", `missing required key "light"`},
				{6, 66, "tabs[0].groups[0].links[0].icon", `missing required key "dark"`},
				{6, 81, "tabs[0].groups[0].links[0].icon_only", "needs an icon to show"},
			}},
		{"icon_only without an icon", "version: 1\ntabs:\n  - name: Home\n    groups:\n      - links:\n          - { name: Docs, url: \"https://docs.example.com\", icon_only: true }\n",
			[]Error{{6, 71, "tabs[0].groups[0].links[0].icon_only", "needs an icon to show"}}},
		{"header, whose links were removed", "version: 1\nheader:\n  links: []\n",
			[]Error{{2, 1, "", `unknown key "header": header links were removed; move them to a group's links or to sites (found by search)`}}},
		{"empty file", "", []Error{{0, 0, "", `the file is empty; it needs at least "version: 1"`}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parseErrors(t, tc.src)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got  %#v\nwant %#v", got, tc.want)
			}
		})
	}
}

func TestIcon(t *testing.T) {
	places := []struct {
		name string
		src  string // a config with ICON where the icon goes
		icon func(c *Config) Icon
	}{
		{"search", "search: { icon: ICON }\n", func(c *Config) Icon { return c.Search.Icon }},
		{"group link", "tabs:\n  - name: H\n    groups:\n      - links:\n          - { name: A, url: https://a.example, icon: ICON }\n",
			func(c *Config) Icon { return c.Tabs[0].Groups[0].Links[0].Icon }},
		{"tile", "tabs:\n  - name: H\n    groups:\n      - tiles:\n          - { name: A, url: https://a.example, icon: ICON }\n",
			func(c *Config) Icon { return c.Tabs[0].Groups[0].Tiles[0].Icon }},
		{"site", "sites:\n  - { name: A, url: https://a.example, icon: ICON }\n",
			func(c *Config) Icon { return c.Sites[0].Icon }},
	}
	forms := []struct {
		name, icon string
		want       Icon
	}{
		{"one file", "a.svg", Icon{Light: "a.svg"}},
		{"a file per theme", "{ light: a.svg, dark: b.png }", Icon{Light: "a.svg", Dark: "b.png"}},
		{"the same file under both keys", "{ light: a.svg, dark: a.svg }", Icon{Light: "a.svg", Dark: "a.svg"}},
	}
	for _, place := range places {
		for _, form := range forms {
			t.Run(place.name+", "+form.name, func(t *testing.T) {
				c := mustParse(t, "version: 1\n"+strings.ReplaceAll(place.src, "ICON", form.icon))
				if got := place.icon(c); got != form.want {
					t.Errorf("got %+v, want %+v", got, form.want)
				}
			})
		}
	}
	block := mustParse(t, "version: 1\nsites:\n  - name: A\n    url: https://a.example\n    icon:\n      light: a.svg\n      dark: b.svg\n")
	if got := block.Sites[0].Icon; got != (Icon{Light: "a.svg", Dark: "b.svg"}) {
		t.Errorf("block style: got %+v", got)
	}
}

func TestBackground(t *testing.T) {
	seventy, zero := 70, 0
	cases := []struct {
		name, src string
		want      Background
	}{
		{"absent: Porch's wallpaper", "", Background{}},
		{"plain", "background: plain\n", Background{Plain: true}},
		{"an image", "background: { image: a.jpg }\n", Background{Image: Icon{Light: "a.jpg"}}},
		{"an image per theme, blurred and dimmed", "background:\n  image: { light: a.jpg, dark: b.webp }\n  blur: 4\n  dim: 70\n",
			Background{Image: Icon{Light: "a.jpg", Dark: "b.webp"}, Blur: 4, Dim: &seventy}},
		{"dim 0 is kept, not the default", "background: { image: a.jpg, dim: 0 }\n", Background{Image: Icon{Light: "a.jpg"}, Dim: &zero}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := mustParse(t, "version: 1\n"+tc.src).Background; !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

// Every item's audiences key reads entries the same way.
func TestAudienceEntries(t *testing.T) {
	const known = "version: 1\naudiences:\n  admin: { groups: [a] }\n  family: { groups: [f] }\n  coworkers: { groups: [c] }\n"
	places := []struct {
		name      string
		src       string // a config with AUDIENCES where the audiences go
		audiences func(c *Config) AudienceList
	}{
		{"tab", "tabs:\n  - name: H\n    audiences: AUDIENCES\n",
			func(c *Config) AudienceList { return c.Tabs[0].Audiences }},
		{"group", "tabs:\n  - name: H\n    groups:\n      - audiences: AUDIENCES\n",
			func(c *Config) AudienceList { return c.Tabs[0].Groups[0].Audiences }},
		{"tile", "tabs:\n  - name: H\n    groups:\n      - tiles:\n          - { name: A, url: https://a.example, audiences: AUDIENCES }\n",
			func(c *Config) AudienceList { return c.Tabs[0].Groups[0].Tiles[0].Audiences }},
		{"group link", "tabs:\n  - name: H\n    groups:\n      - links:\n          - { name: A, url: https://a.example, audiences: AUDIENCES }\n",
			func(c *Config) AudienceList { return c.Tabs[0].Groups[0].Links[0].Audiences }},
		{"site", "sites:\n  - { name: A, url: https://a.example, audiences: AUDIENCES }\n",
			func(c *Config) AudienceList { return c.Sites[0].Audiences }},
	}
	forms := []struct {
		name, audiences string
		want            AudienceList
	}{
		{"names", "[admin, family]", AudienceList{{"admin"}, {"family"}}},
		{"an entry of one name", "[[admin]]", AudienceList{{"admin"}}},
		{"an entry of several names beside a name", "[[admin, family], coworkers]", AudienceList{{"admin", "family"}, {"coworkers"}}},
		{"no entry", "[]", AudienceList{}},
	}
	for _, place := range places {
		for _, form := range forms {
			t.Run(place.name+", "+form.name, func(t *testing.T) {
				c := mustParse(t, known+strings.ReplaceAll(place.src, "AUDIENCES", form.audiences))
				if got := place.audiences(c); !reflect.DeepEqual(got, form.want) {
					t.Errorf("got %v, want %v", got, form.want)
				}
			})
		}
	}
	block := mustParse(t, known+"sites:\n  - name: A\n    url: https://a.example\n    audiences:\n      - - admin\n        - family\n      - coworkers\n")
	if got, want := block.Sites[0].Audiences, (AudienceList{{"admin", "family"}, {"coworkers"}}); !reflect.DeepEqual(got, want) {
		t.Errorf("block style: got %v, want %v", got, want)
	}
	alias := mustParse(t, known+"sites:\n  - { name: A, url: https://a.example, audiences: [&f [admin, family]] }\n  - { name: B, url: https://b.example, audiences: [*f, coworkers] }\n")
	if got, want := alias.Sites[1].Audiences, (AudienceList{{"admin", "family"}, {"coworkers"}}); !reflect.DeepEqual(got, want) {
		t.Errorf("an entry reused by an alias: got %v, want %v", got, want)
	}
}

// userAudienceSrc puts the audience alice's value on line 7 from column 10, in forward mode.
func userAudienceSrc(audience string) string {
	return "version: 1\nauth:\n  mode: forward\n  preset: authelia\n  trusted_proxies: [10.0.0.1]\naudiences:\n  alice: " + audience + "\n"
}

// siteAudiencesSrc has audiences admin and family, and a site's audiences on line 8 from column
// 16.
func siteAudiencesSrc(audiences string) string {
	return "version: 1\naudiences:\n  admin: { groups: [a] }\n  family: { groups: [f] }\nsites:\n  - name: A\n    url: https://a.example\n    audiences: " + audiences + "\n"
}

// An audience of users is a name like any other. With no audience of groups, the groups header is
// not needed.
func TestAudienceOfUsers(t *testing.T) {
	alone := mustParse(t, "version: 1\nauth:\n  mode: forward\n  headers: { user: Remote-User }\n  trusted_proxies: [10.0.0.1]\n"+
		"audiences:\n  alice: { users: [alice] }\n  bob: { users: [bob, carol, \"dave\u00a0\"] }\n")
	// A no-break space is not trimmed from the header, so a name may hold one and still match.
	if got := alone.Audiences["bob"].Users; !slices.Equal(got, []string{"bob", "carol", "dave\u00a0"}) {
		t.Errorf("users of bob: %v", got)
	}
	mixed := mustParse(t, userAudienceSrc("{ users: [alice] }")+"  admin: { groups: [admins] }\n"+`tabs:
  - name: Home
    groups:
      - tiles:
          - name: A
            url: https://a.example
            audiences: [[alice, admin], admin]
            widget: { type: seerr, url: "http://seerr", api_key: { env: K }, audiences: [[alice, admin]] }
`)
	tile := mixed.Tabs[0].Groups[0].Tiles[0]
	if want := (AudienceList{{"alice", "admin"}, {"admin"}}); !reflect.DeepEqual(tile.Audiences, want) {
		t.Errorf("tile audiences: %v, want %v", tile.Audiences, want)
	}
	if want := (AudienceList{{"alice", "admin"}}); !reflect.DeepEqual(tile.Widget.Audiences(), want) {
		t.Errorf("widget audiences: %v, want %v", tile.Widget.Audiences(), want)
	}
}

func TestErrorsAreAllReportedInOrder(t *testing.T) {
	src := `version: 1
theme: drak
auth:
  trusted_proxy: []
sites:
  - name: A
    url: a.example
  - url: https://b.example
`
	_, err := Parse("porch.yaml", []byte(src))
	want := `porch.yaml: 4 errors
  2:8    theme: unknown value "drak" (did you mean "dark"?); one of: system, dark, light
  4:3    auth: unknown key "trusted_proxy" (did you mean "trusted_proxies"?)
  7:10   sites[0].url: "a.example" is not a URL (add https://)
  8:5    sites[1]: missing required key "name"`
	if err == nil || err.Error() != want {
		t.Errorf("got:\n%v\nwant:\n%s", err, want)
	}
}

func TestNotificationTopicsAreAtMostWhatNtfyReadsAtOnce(t *testing.T) {
	source := func(topics int) string {
		return "version: 1\nnotifications:\n  sources:\n    - name: Home\n      url: http://ntfy\n      topics:\n" +
			strings.Repeat("        - a\n", topics)
	}
	mustParse(t, source(150))
	want := []Error{{157, 11, "notifications.sources[0].topics[150]", "ntfy reads at most 150 topics at once; split them between sources"}}
	if got := parseErrors(t, source(151)); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestSyntaxError(t *testing.T) {
	// The YAML library reports the start of the block it could not close (line 2 here).
	got := parseErrors(t, "version: 1\ntabs:\n  - name: Home\n   bad indent: x\n")
	if len(got) != 1 || got[0].Line == 0 || !strings.HasPrefix(got[0].Msg, "invalid YAML: ") {
		t.Errorf("got %#v", got)
	}
}

func TestSecret(t *testing.T) {
	var s struct {
		Literal Secret `yaml:"literal"`
		Env     Secret `yaml:"env"`
		File    Secret `yaml:"file"`
		Both    Secret `yaml:"both"`
		Typo    Secret `yaml:"typo"`
	}
	src := "literal: hunter2\nenv: { env: API_KEY }\nfile: { file: /run/secrets/key }\nboth: { env: A, file: /b }\ntypo: { evn: A }\n"
	var root yaml.Node
	if err := yaml.Unmarshal([]byte(src), &root); err != nil {
		t.Fatal(err)
	}
	d := newDecoder()
	d.decode(reflect.ValueOf(&s).Elem(), root.Content[0], "")
	want := []Error{
		{1, 10, "literal", "a secret must be { env: NAME } or { file: PATH }, not a value"},
		{4, 7, "both", "a secret needs exactly one of env or file"},
		{5, 9, "typo", `unknown key "evn" (did you mean "env"?)`},
		{5, 7, "typo", "a secret needs exactly one of env or file"},
	}
	if !reflect.DeepEqual(d.errs, want) {
		t.Errorf("got  %#v\nwant %#v", d.errs, want)
	}
	if s.Env.Env != "API_KEY" || s.File.File != "/run/secrets/key" {
		t.Errorf("decoded %+v", s)
	}
}

func TestLoadMissingFile(t *testing.T) {
	_, err := Load("testdata/does-not-exist.yaml")
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("want os.ErrNotExist, got %v", err)
	}
}

func TestSlug(t *testing.T) {
	for in, want := range map[string]string{"Home": "home", "Home Lab": "home-lab", "  Media & TV ": "media-tv", "Zdjęcia": "zdjęcia", "2nd floor": "2nd-floor", "!!": ""} {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSuggest(t *testing.T) {
	cases := map[string]string{"trusted_proxy": "trusted_proxies", "drak": "dark", "admn": "admin", "zzz": "", "Theme": "theme"}
	for word, want := range cases {
		if got := suggest(word, []string{"trusted_proxies", "dark", "admin", "theme", "locale"}); got != want {
			t.Errorf("suggest(%q) = %q, want %q", word, got, want)
		}
	}
}

func TestExamplesAreValid(t *testing.T) {
	for _, pattern := range []string{
		"../../examples/*.yaml",
		"../../examples/quickstart/config/*.yaml",
		"../../examples/proxies/*/config/*.yaml",
	} {
		files, err := filepath.Glob(pattern)
		if err != nil || len(files) == 0 {
			t.Fatalf("no examples match %s: %v", pattern, err)
		}
		for _, f := range files {
			if _, err := Load(f); err != nil {
				t.Errorf("%v", err)
			}
		}
	}
}

// The sample config's icons are third-party logos (docs/development/decisions/examples.md).
func TestExampleIconsExistAreUsedAndAreCredited(t *testing.T) {
	c, err := Load("../../examples/porch.yaml")
	if err != nil {
		t.Fatal(err)
	}
	named := map[string]bool{}
	for _, name := range iconNames(c) {
		named[name] = true
	}
	files, err := filepath.Glob("../../examples/icons/*")
	if err != nil {
		t.Fatal(err)
	}
	notice, err := os.ReadFile("../../examples/icons/NOTICE.md")
	if err != nil {
		t.Fatal(err)
	}
	present := map[string]bool{}
	for _, f := range files {
		name := filepath.Base(f)
		if !iconFile.MatchString(name) {
			continue // NOTICE.md and the licence copy, never served
		}
		present[name] = true
		if !named[name] {
			t.Errorf("examples/icons/%s is not used by examples/porch.yaml", name)
		}
		if !strings.Contains(string(notice), "`"+name+"`") {
			t.Errorf("examples/icons/NOTICE.md does not credit %s", name)
		}
	}
	for name := range named {
		if !present[name] {
			t.Errorf("examples/porch.yaml names %s, which is not in examples/icons/", name)
		}
	}
}

// iconNames lists every icon file a config names, both files of an icon with one per theme.
func iconNames(c *Config) []string {
	icons := []Icon{c.Search.Icon}
	var links []Link
	for _, tab := range c.Tabs {
		for _, g := range tab.Groups {
			for _, tile := range g.Tiles {
				icons = append(icons, tile.Icon)
			}
			links = append(links, g.Links...)
		}
	}
	for _, l := range links {
		icons = append(icons, l.Icon)
	}
	for _, s := range c.Sites {
		icons = append(icons, s.Icon)
	}
	var names []string
	for _, ic := range icons {
		names = append(names, ic.Light, ic.Dark)
	}
	return slices.DeleteFunc(names, func(n string) bool { return n == "" })
}

// widgetRequiredKeys is each widget type's required keys besides type and url. A new type must be
// added here.
var widgetRequiredKeys = map[string]string{
	"immich":        "api_key: { env: K }",
	"proxmox":       "token_id: { env: I }, token_secret: { env: S }",
	"adguard":       "",
	"alertmanager":  "",
	"pbs":           "token_id: { env: I }, token_secret: { env: S }, datastore: local",
	"backrest":      "",
	"jellyfin":      "api_key: { env: K }",
	"seerr":         "api_key: { env: K }",
	"sonarr":        "api_key: { env: K }",
	"radarr":        "api_key: { env: K }",
	"bazarr":        "api_key: { env: K }",
	"paperless":     "api_key: { env: K }",
	"cleanuparr":    "api_key: { env: K }",
	"qbittorrent":   "api_key: { env: K }",
	"aurral":        "api_key: { env: K }",
	"sparkyfitness": "api_key: { env: K }",
	"sure":          "api_key: { env: K }",
}

// pbsSrc puts a Proxmox Backup Server widget's keys on line 8.
func pbsSrc(keys string) string {
	widget := `type: pbs, url: "https://pbs:8007", token_id: { env: I }, token_secret: { env: S }`
	if keys != "" {
		widget += ", " + keys
	}
	return "version: 1\ntabs:\n  - name: Home\n    groups:\n      - tiles:\n          - name: A\n            url: https://a.example\n" +
		"            widget: { " + widget + " }\n"
}

func pbsNameError(quoted string) string {
	return quoted + ` is not a datastore name: PBS names are 3 to 32 letters, digits, "_", "." and "-", starting with a letter, digit or "_"`
}

// seerrFieldsSrc puts a Seerr widget's fields key on line 8.
func seerrFieldsSrc(fields string) string {
	return "version: 1\ntabs:\n  - name: Home\n    groups:\n      - tiles:\n          - name: A\n            url: https://a.example\n" +
		`            widget: { type: seerr, url: "http://seerr", api_key: { env: K }, fields: ` + fields + " }\n"
}

// Without fields, or with fields: ~, a widget shows its defaults; a written list is taken in its
// order.
func TestWidgetFields(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		{"without the key, the defaults", widgetTileSrc(t, "seerr", "http://seerr", ""), []string{"pending", "processing", "issues"}},
		{"sonarr without the key, the defaults", widgetTileSrc(t, "sonarr", "http://sonarr", ""), []string{"queue", "missing", "health"}},
		{"radarr without the key, the defaults", widgetTileSrc(t, "radarr", "http://radarr", ""), []string{"queue", "missing", "health"}},
		{"bazarr without the key, the defaults", widgetTileSrc(t, "bazarr", "http://bazarr", ""), []string{"episode_subtitles", "movie_subtitles", "health"}},
		{"paperless without the key, the defaults", widgetTileSrc(t, "paperless", "http://paperless", ""), []string{"documents", "correspondents", "tags"}},
		{"cleanuparr without the key, the defaults", widgetTileSrc(t, "cleanuparr", "http://cleanuparr", ""), []string{"removed", "strikes", "cleaned"}},
		{"qbittorrent without the key, the defaults", widgetTileSrc(t, "qbittorrent", "http://qbittorrent:8080", ""), []string{"download", "upload", "unfinished"}},
		{"aurral without the key, the defaults", widgetTileSrc(t, "aurral", "http://aurral:3001", ""), []string{"artists", "queue", "review"}},
		{"sparkyfitness without the key, the defaults", widgetTileSrc(t, "sparkyfitness", "http://sparkyfitness", ""), []string{"eaten", "remaining", "progress"}},
		{"sure without the key, the defaults", widgetTileSrc(t, "sure", "http://sure:3000", ""), []string{"spent", "income", "net_worth"}},
		{"alertmanager without the key, the defaults", widgetTileSrc(t, "alertmanager", "http://alertmanager", ""), []string{"active", "silenced"}},
		{"pbs without the key, the defaults", widgetTileSrc(t, "pbs", "https://pbs:8007", ""), []string{"overdue", "last_backup", "failed"}},
		{"backrest without the key, the defaults", widgetTileSrc(t, "backrest", "http://backrest:9898", ""), []string{"overdue", "last_backup", "failing"}},
		{"jellyfin without the key, the defaults", widgetTileSrc(t, "jellyfin", "http://jellyfin:8096", ""), []string{"playing", "movies", "episodes"}},
		{"an empty value, the defaults", seerrFieldsSrc("~"), []string{"pending", "processing", "issues"}},
		{"a choice, in its order", seerrFieldsSrc("[total, pending]"), []string{"total", "pending"}},
		{"a widget without a menu", widgetTileSrc(t, "immich", "http://immich", ""), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := Parse("test.yaml", []byte(tc.src))
			if err != nil {
				t.Fatal(err)
			}
			if got := c.Tabs[0].Groups[0].Tiles[0].Widget.Fields(); !slices.Equal(got, tc.want) {
				t.Errorf("fields %v, want %v", got, tc.want)
			}
		})
	}
}

// publishedFields is every figure name a widget type has offered. A name is never removed or
// renamed without an alias and a logged warning for at least one release
// (docs/development/adding-a-widget.md), so this list only grows.
var publishedFields = map[string][]string{
	"alertmanager":  {"active", "silenced", "inhibited"},
	"pbs":           {"overdue", "last_backup", "usage", "failed"},
	"backrest":      {"overdue", "last_backup", "failing", "failed", "added"},
	"jellyfin":      {"playing", "paused", "movies", "series", "episodes", "albums", "songs", "books", "music_videos", "collections"},
	"seerr":         {"pending", "processing", "issues", "approved", "completed", "total"},
	"sonarr":        {"queue", "missing", "health", "unknown", "cutoff"},
	"radarr":        {"queue", "missing", "health", "unknown", "cutoff"},
	"bazarr":        {"episode_subtitles", "movie_subtitles", "health", "providers", "announcements", "episodes", "movies"},
	"paperless":     {"documents", "inbox", "characters", "tags", "correspondents", "document_types", "storage_paths"},
	"cleanuparr":    {"removed", "strikes", "recovered", "cleaned", "searches", "events"},
	"qbittorrent":   {"download", "upload", "unfinished", "errored"},
	"aurral":        {"artists", "albums", "tracks", "missing", "queue", "review"},
	"sparkyfitness": {"eaten", "remaining", "progress", "steps", "burned", "net"},
	"sure":          {"spent", "income", "net_worth", "left", "budget", "assets", "liabilities"},
}

func TestPublishedFieldNamesStayInTheirMenus(t *testing.T) {
	menus := map[string][]string{}
	for _, w := range widgetConfigs {
		for _, f := range fieldsOf(reflect.TypeOf(w.config)) {
			if f.name == "fields" {
				menus[w.name] = f.enum
			}
		}
	}
	for typ, names := range publishedFields {
		for _, name := range names {
			if !slices.Contains(menus[typ], name) {
				t.Errorf("%s: %q was offered and is gone from the menu: configs that name it would fail to load; "+
					"a removed or renamed name needs an alias and a logged warning for at least one release", typ, name)
			}
		}
	}
	for typ, menu := range menus {
		for _, name := range menu {
			if !slices.Contains(publishedFields[typ], name) {
				t.Errorf("%s: %q is new in the menu: add it to publishedFields", typ, name)
			}
		}
	}
}

// widgetTileSrc has one tile whose widget is of type typ at url, with the type's required keys and
// extra. A personal type's tile is alice's, so it is valid.
func widgetTileSrc(t *testing.T, typ, url, extra string) string {
	t.Helper()
	required, ok := widgetRequiredKeys[typ]
	if !ok {
		t.Fatalf("%s: add its required keys to widgetRequiredKeys", typ)
	}
	parts := []string{"type: " + typ, `url: "` + url + `"`}
	for _, part := range []string{required, extra} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	head, audiences := "version: 1\n", ""
	if (Widget{Type: typ}).Personal() {
		head = userAudienceSrc("{ users: [alice] }")
		audiences = "            audiences: [alice]\n"
	}
	return head + "tabs:\n  - name: Home\n    groups:\n      - tiles:\n          - name: A\n            url: https://a.example\n" +
		audiences + "            widget: { " + strings.Join(parts, ", ") + " }\n"
}

// A type whose TLS options were decoded but not reported by Widget.TLS would ignore them silently.
func TestEveryWidgetTypeTakesTLSOptions(t *testing.T) {
	for _, typ := range WidgetTypes {
		for _, option := range []string{"skip_tls_verify: true", "ca: { file: ca.pem }"} {
			c, err := Parse("test.yaml", []byte(widgetTileSrc(t, typ, "https://app.example", option)))
			if err != nil {
				t.Fatalf("%s %s: %v", typ, option, err)
			}
			tls := c.Tabs[0].Groups[0].Tiles[0].Widget.TLS()
			if got := tls.SkipVerify || tls.CA != nil; !got {
				t.Errorf("%s: %s decoded but not reported by Widget.TLS", typ, option)
			}
		}
	}
}

// A type whose audiences were decoded but not reported by Widget.Audiences would give its figures
// to everyone. A personal type has no such key: its tile is for one person.
func TestEveryWidgetTypeTakesAudiences(t *testing.T) {
	type tags struct{ doc, example string }
	described := map[tags][]string{} // the audiences key's doc and example -> the types with them
	for _, w := range widgetConfigs {
		for _, f := range fieldsOf(reflect.TypeOf(w.config)) {
			if f.name == "audiences" {
				described[tags{f.doc, f.example}] = append(described[tags{f.doc, f.example}], w.name)
			}
		}
	}
	if len(described) != 1 {
		t.Errorf("the audiences key is described in %d ways, want one: %v", len(described), described)
	}
	for _, w := range widgetConfigs {
		typ := w.name
		src := widgetTileSrc(t, typ, "https://app.example", "audiences: [everyone]")
		if w.personal {
			if got := parseErrors(t, src); len(got) != 1 || got[0].Msg != `unknown key "audiences"` {
				t.Errorf("%s is personal: got %v, want the audiences key refused", typ, got)
			}
			continue
		}
		c, err := Parse("test.yaml", []byte(src))
		if err != nil {
			t.Fatalf("%s: %v", typ, err)
		}
		if got := c.Tabs[0].Groups[0].Tiles[0].Widget.Audiences(); !reflect.DeepEqual(got, AudienceList{{Everyone}}) {
			t.Errorf("%s: Widget.Audiences is %v, want [[everyone]]", typ, got)
		}
	}
}

// widgetAudiencesSrc is a config with audiences admin, family and coworkers, and a Seerr tile with
// these audiences at its tab, group, tile and widget; an empty one leaves the key out.
func widgetAudiencesSrc(tab, group, tile, widget string) string {
	line := func(indent, audiences string) string {
		if audiences == "" {
			return ""
		}
		return indent + "audiences: " + audiences + "\n"
	}
	return "version: 1\naudiences:\n  admin: { groups: [a] }\n  family: { groups: [f] }\n  coworkers: { groups: [c] }\n" +
		"tabs:\n  - name: Home\n" + line("    ", tab) +
		"    groups:\n      - name: Media\n" + line("        ", group) +
		"        tiles:\n          - name: Requests\n            url: https://requests.example.com\n" + line("            ", tile) +
		"            widget:\n              type: seerr\n              url: http://seerr\n              api_key: { env: K }\n" + line("              ", widget)
}

func TestWidgetAudiencesMustSeeTheirTile(t *testing.T) {
	const widget = "tabs[0].groups[0].tiles[0].widget.audiences"
	type failure struct{ path, msg string }
	cases := []struct {
		name                      string
		tab, group, tile, figures string
		want                      []failure
	}{
		{"a tile for everyone", "", "", "", "[admin]", nil},
		{"one of the tile's audiences", "", "", "[admin, family]", "[admin]", nil},
		{"the audience of every level", "[admin]", "[admin]", "[admin]", "[admin]", nil},
		{"a tab for everyone, written out", "[everyone]", "", "", "[family]", nil},
		{"everyone, on a tile for everyone", "", "", "", "[everyone]", nil},
		{"no entry", "", "", "[admin]", "[]", nil},
		{"the tile's entry of several names", "", "", "[[admin, family]]", "[[admin, family]]", nil},
		{"an entry of several names, one of them the tile's", "", "", "[admin]", "[[admin, family]]", nil},
		{"the tile's entries, in another order", "", "", "[[admin, family], coworkers]", "[coworkers, [admin, family]]", nil},
		{"an audience the tile leaves out", "", "", "[admin]", "[family]",
			[]failure{{widget + "[0]", `"family" cannot see this tile: tabs[0].groups[0].tiles[0].audiences leaves it out`}}},
		{"an audience the group leaves out", "", "[admin]", "", "[family]",
			[]failure{{widget + "[0]", `"family" cannot see this tile: tabs[0].groups[0].audiences leaves it out`}}},
		{"an audience the tab leaves out", "[admin]", "", "", "[family]",
			[]failure{{widget + "[0]", `"family" cannot see this tile: tabs[0].audiences leaves it out`}}},
		{"one entry of two left out", "", "", "[admin]", "[admin, family]",
			[]failure{{widget + "[1]", `"family" cannot see this tile: tabs[0].groups[0].tiles[0].audiences leaves it out`}}},
		{"everyone, on a tile for fewer", "", "", "[admin]", "[everyone]",
			[]failure{{widget + "[0]", `"everyone" cannot see this tile: tabs[0].groups[0].tiles[0].audiences leaves it out`}}},
		{"one name of the tile's entry of several", "", "", "[[admin, family]]", "[admin]",
			[]failure{{widget + "[0]", `"admin" cannot see this tile: tabs[0].groups[0].tiles[0].audiences leaves it out`}}},
		{"an entry of several names left out", "", "", "[coworkers]", "[[admin, family]]",
			[]failure{{widget + "[0]", `[admin, family] cannot see this tile: tabs[0].groups[0].tiles[0].audiences leaves it out`}}},
		{"the first level that leaves it out", "[admin]", "", "[family]", "[admin]",
			[]failure{{widget + "[0]", `"admin" cannot see this tile: tabs[0].groups[0].tiles[0].audiences leaves it out`}}},
		{"an unknown audience, reported once", "", "", "[admin]", "[admn]",
			[]failure{{widget + "[0]", `unknown audience "admn" (did you mean "admin"?)`}}},
		{"an unknown audience on the tile, reported once", "", "", "[admn]", "[admin]",
			[]failure{{"tabs[0].groups[0].tiles[0].audiences[0]", `unknown audience "admn" (did you mean "admin"?)`}}},
		{"an unknown audience on the tab, reported once", "[admn]", "", "", "[admin]",
			[]failure{{"tabs[0].audiences[0]", `unknown audience "admn" (did you mean "admin"?)`}}},
		{"an entry without names on the tile, reported once", "", "", "[[]]", "[admin]",
			[]failure{{"tabs[0].groups[0].tiles[0].audiences[0]", "lists no audience; write a name, or the names a viewer must all be in"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := widgetAudiencesSrc(tc.tab, tc.group, tc.tile, tc.figures)
			_, err := Parse("test.yaml", []byte(src))
			var got []failure
			if errs, ok := err.(*Errors); ok {
				for _, e := range errs.List {
					got = append(got, failure{e.Path, e.Msg})
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got  %v\nwant %v", got, tc.want)
			}
		})
	}
}

// The check reads the url from Widget.Address, so a type it does not report would skip it.
func TestEveryWidgetTypeTakesOnlyAnAddressAsItsURL(t *testing.T) {
	for _, typ := range WidgetTypes {
		c, err := Parse("test.yaml", []byte(widgetTileSrc(t, typ, "https://app.example", "")))
		if err != nil {
			t.Fatalf("%s: %v", typ, err)
		}
		if got := c.Tabs[0].Groups[0].Tiles[0].Widget.Address(); got != "https://app.example" {
			t.Errorf("%s: Widget.Address is %q, want its url: add the type's case to Widget.Address", typ, got)
			continue
		}
		for _, url := range []string{"https://porch:pa55@app.example", "https://porch@app.example", "https://app.example/?key=pa55", "https://app.example/#pa55"} {
			got := parseErrors(t, widgetTileSrc(t, typ, url, ""))
			if len(got) != 1 || got[0].Path != "tabs[0].groups[0].tiles[0].widget.url" || strings.Contains(got[0].Msg, "pa55") {
				t.Errorf("%s with url %s: got %#v, want one error at the widget's url, without the value", typ, url, got)
			}
		}
	}
}

// Errors are printed and logged, so a password in an address never reaches one.
func TestAddressErrorsNeverShowAPassword(t *testing.T) {
	for name, src := range map[string]string{
		"a wrong scheme":                 "version: 1\nsites:\n  - name: A\n    url: htps://porch:pa55@a.example\n",
		"no scheme":                      "version: 1\nsites:\n  - name: A\n    url: porch:pa55@a.example\n",
		"no host":                        "version: 1\nsites:\n  - name: A\n    url: \"https://porch:pa55@\"\n",
		"a password with / ? and #":      "version: 1\nsites:\n  - name: A\n    url: \"ftp://porch:p/a?5#5@a.example\"\n",
		"a password with @":              "version: 1\nsites:\n  - name: A\n    url: \"ftp://porch:pa55@x@a.example\"\n",
		"a scheme-like text after the @": "version: 1\nsites:\n  - name: A\n    url: \"porch:pa55@host/?next=https://me@x\"\n",
		"a search url without scheme":    "version: 1\nsearch:\n  engine: custom\n  url: \"porch:pa55@search.example/?q={query}\"\n",
		"a monitor given as a string":    "version: 1\ntabs:\n  - name: Home\n    groups:\n      - tiles:\n          - name: A\n            url: https://a.example\n            monitor: \"http://porch:pa55@a.example/health\"\n",
		"a widget's url, wrong scheme":   "version: 1\ntabs:\n  - name: Home\n    groups:\n      - tiles:\n          - name: A\n            url: https://a.example\n            widget: { type: adguard, url: \"htp://porch:pa55@adguard\" }\n",
	} {
		errs := parseErrors(t, src)
		if len(errs) == 0 {
			t.Errorf("%s: no error, so nothing was checked", name)
		}
		for _, e := range errs {
			for _, secret := range []string{"pa55", "p/a?5#5"} {
				if strings.Contains(e.Msg, secret) {
					t.Errorf("%s: error %q shows the password", name, e.Msg)
				}
			}
		}
	}
}

func TestAdGuardCredentialsAreOptional(t *testing.T) {
	widget := func(extra string) Widget {
		t.Helper()
		src := "version: 1\ntabs:\n  - name: Home\n    groups:\n      - tiles:\n          - name: A\n            url: https://a.example\n" +
			"            widget: { type: adguard, url: \"http://adguard:3000\"" + extra + " }\n"
		c, err := Parse("test.yaml", []byte(src))
		if err != nil {
			t.Fatal(err)
		}
		return *c.Tabs[0].Groups[0].Tiles[0].Widget
	}
	if w := widget(""); w.AdGuard == nil || len(w.Secrets()) != 0 {
		t.Errorf("without credentials: %+v, secrets %v", w.AdGuard, w.Secrets())
	}
	if s := widget(", username: { env: U }, password: { file: /run/p }").Secrets(); s["username"].Env != "U" || s["password"].File != "/run/p" {
		t.Errorf("with credentials: %v", s)
	}
}

// Only the credentials that are set reach the widget and its key.
func TestAlertmanagerCredentialsAreOptional(t *testing.T) {
	for _, tc := range []struct {
		name, extra string
		want        []string
	}{
		{"none", "", nil},
		{"a token", "token: { env: T }", []string{"token"}},
		{"a username and password", "username: { env: U }, password: { file: /run/p }", []string{"password", "username"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := mustParse(t, widgetTileSrc(t, "alertmanager", "http://alertmanager:9093", tc.extra))
			if got := slices.Sorted(maps.Keys(c.Tabs[0].Groups[0].Tiles[0].Widget.Secrets())); !slices.Equal(got, tc.want) {
				t.Errorf("secrets %v, want %v", got, tc.want)
			}
		})
	}
}

func TestBackrestCredentialsAreOptional(t *testing.T) {
	for _, tc := range []struct {
		name, extra string
		want        []string
	}{
		{"none", "", nil},
		{"a username and password", "username: { env: U }, password: { file: /run/p }", []string{"password", "username"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := mustParse(t, widgetTileSrc(t, "backrest", "http://backrest:9898", tc.extra))
			if got := slices.Sorted(maps.Keys(c.Tabs[0].Groups[0].Tiles[0].Widget.Secrets())); !slices.Equal(got, tc.want) {
				t.Errorf("secrets %v, want %v", got, tc.want)
			}
		})
	}
}

// The datastore and the limit both reach the widget's key.
func TestPBSDatastoreAndLimit(t *testing.T) {
	for _, tc := range []struct {
		keys          string
		datastore     string
		maxAgeHours   int
		wantKeyOption []string
	}{
		{"datastore: abc", "abc", 26, []string{"datastore=abc", "max_age_hours=26"}},
		{"datastore: _a.b-c_1, max_age_hours: 1", "_a.b-c_1", 1, []string{"datastore=_a.b-c_1", "max_age_hours=1"}},
		{"datastore: abc, max_age_hours: 8760", "abc", 8760, []string{"datastore=abc", "max_age_hours=8760"}},
		{"datastore: " + strings.Repeat("a", 32) + ", max_age_hours: 168", strings.Repeat("a", 32), 168,
			[]string{"datastore=" + strings.Repeat("a", 32), "max_age_hours=168"}},
	} {
		w := mustParse(t, pbsSrc(tc.keys)).Tabs[0].Groups[0].Tiles[0].Widget
		if w.PBS.Datastore != tc.datastore || w.PBS.MaxAgeHours != tc.maxAgeHours || !slices.Equal(w.KeyOptions(), tc.wantKeyOption) {
			t.Errorf("%s: %q, %d hours, key options %q", tc.keys, w.PBS.Datastore, w.PBS.MaxAgeHours, w.KeyOptions())
		}
	}
}
