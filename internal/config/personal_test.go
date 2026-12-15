package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// personalSrc is a config in forward mode with audiences of users alice and bob, alsoalice (alice
// again), parents (alice and bob), the audience of groups family, and one group of these tiles
// under a tab; tab and group are the audiences of the tab and the group (left out when empty).
func personalSrc(tab, group string, tiles ...string) string {
	if tab != "" {
		tab = "    audiences: " + tab + "\n"
	}
	if group != "" {
		group = "        audiences: " + group + "\n"
	}
	return "version: 1\nauth:\n  mode: forward\n  preset: authelia\n  trusted_proxies: [10.0.0.1]\n" +
		"audiences:\n  alice: { users: [alice] }\n  bob: { users: [bob] }\n  alsoalice: { users: [alice] }\n" +
		"  parents: { users: [alice, bob] }\n  family: { groups: [family] }\n" +
		"tabs:\n  - name: Home\n" + tab + "    groups:\n      - name: Health\n" + group + "        tiles:\n" + strings.Join(tiles, "")
}

// fitnessTile is a SparkyFitness tile whose audiences line is audiences (left out when empty), with
// its key at key and extra widget keys.
func fitnessTile(audiences, key, extra string) string {
	if audiences != "" {
		audiences = "            audiences: " + audiences + "\n"
	}
	return "          - name: Fitness\n            url: https://fitness.example.com\n" + audiences +
		"            widget: { type: sparkyfitness, url: \"http://sparky:3010\", api_key: " + key + extra + " }\n"
}

// personalFailures lists a config's errors by path and message, or none.
func personalFailures(t *testing.T, src string) [][2]string {
	t.Helper()
	_, err := Parse("test.yaml", []byte(src))
	var got [][2]string
	if errs, ok := err.(*Errors); ok {
		for _, e := range errs.List {
			got = append(got, [2]string{e.Path, e.Msg})
		}
	} else if err != nil {
		t.Fatal(err)
	}
	return got
}

// A personal tile is for one person: exactly one audience, of exactly one user. Its secrets are
// that person's: the same reference in another person's personal tile is an error.
func TestPersonalTiles(t *testing.T) {
	const tile = "tabs[0].groups[0].tiles[0]"
	const hint = "a sparkyfitness widget shows one person's own figures: its tile lists one audience with users: [<name>]"
	env := func(name string) string { return "{ env: " + name + " }" }
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	sameSecret := [][2]string{{"tabs[0].groups[0].tiles[1].widget.api_key", "is the secret of " + tile + ".widget.api_key, another person's tile: each person's tile needs a secret of their own"}}
	cases := []struct {
		name string
		src  string
		want [][2]string
	}{
		{"one audience of one user", personalSrc("", "", fitnessTile("[alice]", env("K"), "")), nil},
		{"one audience of one user, as an entry", personalSrc("", "", fitnessTile("[[alice]]", env("K"), "")), nil},
		{"no audiences", personalSrc("", "", fitnessTile("", env("K"), "")),
			[][2]string{{tile + ".audiences", "lists no audience; " + hint}}},
		{"an empty list", personalSrc("", "", fitnessTile("[]", env("K"), "")),
			[][2]string{{tile + ".audiences", "lists no audience; " + hint}}},
		{"everyone", personalSrc("", "", fitnessTile("[everyone]", env("K"), "")),
			[][2]string{{tile + ".audiences[0]", `"everyone" is every viewer; ` + hint}}},
		{"two audiences", personalSrc("", "", fitnessTile("[alice, bob]", env("K"), "")),
			[][2]string{{tile + ".audiences", "lists 2 audiences; " + hint}}},
		{"an entry of several audiences", personalSrc("", "", fitnessTile("[[alice, family]]", env("K"), "")),
			[][2]string{{tile + ".audiences[0]", "[alice, family] is an entry of several audiences; " + hint}}},
		{"an audience of groups", personalSrc("", "", fitnessTile("[family]", env("K"), "")),
			[][2]string{{tile + ".audiences[0]", `"family" is an audience of groups; ` + hint}}},
		{"an audience of two users", personalSrc("", "", fitnessTile("[parents]", env("K"), "")),
			[][2]string{{tile + ".audiences[0]", `"parents" has 2 users; ` + hint}}},
		{"an unknown audience, reported once", personalSrc("", "", fitnessTile("[alcie]", env("K"), "")),
			[][2]string{{tile + ".audiences[0]", `unknown audience "alcie" (did you mean "alice"?)`}}},
		{"audiences on the widget are not a key", personalSrc("", "", fitnessTile("[alice]", env("K"), ", audiences: [alice]")),
			[][2]string{{tile + ".widget", `unknown key "audiences"`}}},
		{"a tab for fewer viewers above it", personalSrc("[family]", "", fitnessTile("[alice]", env("K"), "")), nil},
		{"a tab for viewers in all of several audiences above it", personalSrc("[[alice, family]]", "", fitnessTile("[alice]", env("K"), "")), nil},
		{"a group for fewer viewers above it", personalSrc("", "[bob]", fitnessTile("[alice]", env("K"), "")), nil},
		{"the same variable in two persons' tiles", personalSrc("", "", fitnessTile("[alice]", env("K"), ""), fitnessTile("[bob]", env("K"), "")), sameSecret},
		{"the same file, written another way, in two persons' tiles",
			personalSrc("", "", fitnessTile("[alice]", "{ file: /run/secrets/fitness }", ""), fitnessTile("[bob]", "{ file: /run/secrets/./fitness }", "")), sameSecret},
		{"the same file, by a relative path and by its absolute one, in two persons' tiles",
			personalSrc("", "", fitnessTile("[alice]", "{ file: secrets/fitness }", ""), fitnessTile("[bob]", `{ file: "`+filepath.Join(wd, "secrets/fitness")+`" }`, "")), sameSecret},
		{"each person's own variable", personalSrc("", "", fitnessTile("[alice]", env("K_ALICE"), ""), fitnessTile("[bob]", env("K_BOB"), "")), nil},
		{"the same variable in two tiles of one person", personalSrc("", "", fitnessTile("[alice]", env("K"), ""), fitnessTile("[alice]", env("K"), "")), nil},
		{"the same variable for one person through two audiences",
			personalSrc("", "", fitnessTile("[alice]", env("K"), ""), fitnessTile("[alsoalice]", env("K"), "")), nil},
		{"a variable and a file of the same name are not the same secret",
			personalSrc("", "", fitnessTile("[alice]", env("K"), ""), fitnessTile("[bob]", "{ file: K }", "")), nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := personalFailures(t, tc.src); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got  %q\nwant %q", got, tc.want)
			}
		})
	}
}

// A mistake in the audience a personal tile names is reported once, where the audience is: the
// tile adds no error of its own.
func TestPersonalTileReportsAnAudienceMistakeOnce(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      [][2]string
	}{
		{"an audience with groups and users",
			strings.Replace(personalSrc("", "", fitnessTile("[alice]", "{ env: K }", "")), "alice: { users: [alice] }", "alice: { groups: [family], users: [alice] }", 1),
			[][2]string{{"audiences.alice", "has groups and users; an audience takes one of them: split it into two audiences and list both where it is used"}}},
		{"no login",
			"version: 1\naudiences:\n  alice: { users: [alice] }\ntabs:\n  - name: Home\n    groups:\n      - tiles:\n" + fitnessTile("[alice]", "{ env: K }", ""),
			[][2]string{{"audiences.alice.users", "an audience of users needs auth.mode forward; with mode none every viewer is anonymous"}}},
		{"granted to anonymous viewers",
			strings.Replace(personalSrc("", "", fitnessTile("[alice]", "{ env: K }", "")), "  trusted_proxies: [10.0.0.1]\n", "  trusted_proxies: [10.0.0.1]\n  anonymous_audiences: [alice]\n", 1),
			[][2]string{{"auth.anonymous_audiences[0]", `"alice" is an audience of users; an anonymous viewer has no user name`}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := personalFailures(t, tc.src); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got  %q\nwant %q", got, tc.want)
			}
		})
	}
}

// The person of a personal tile is the one user of its one audience; any other tile has none.
func TestPersonOfATile(t *testing.T) {
	c := mustParse(t, personalSrc("", "", fitnessTile("[alsoalice]", "{ env: K }", ""),
		"          - { name: Mail, url: \"https://mail.example.com\", audiences: [bob] }\n"))
	tiles := c.Tabs[0].Groups[0].Tiles
	if got := c.Person(tiles[0]); got != "alice" {
		t.Errorf("the personal tile's person: %q, want alice", got)
	}
	if got := c.Person(tiles[1]); got != "" {
		t.Errorf("a plain tile of one user: %q, want none", got)
	}
}
