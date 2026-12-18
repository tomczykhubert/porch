package config

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
)

// Personal tiles: a widget type that shows one person's own figures (Widget.Personal) puts its tile
// in that person's hands alone. The tile names one audience of one user, its widget takes no
// audiences of its own, and its secrets are that person's: another person's personal tile may not
// read the same one (docs/development/decisions/widgets.md).

// Person returns the user a personal tile is for: the one user of its one audience, which
// validation requires of every personal tile. It is empty for any other tile.
func (c *Config) Person(t Tile) string {
	if t.Widget == nil || !t.Widget.Personal() || len(t.Audiences) != 1 || len(t.Audiences[0]) != 1 {
		return ""
	}
	if users := c.Audiences[t.Audiences[0][0]].Users; len(users) == 1 {
		return users[0]
	}
	return ""
}

// personalTiles carries what checking the personal tiles needs across the whole file: the
// audiences, and where each secret reference was first read by a personal tile.
type personalTiles struct {
	audiences map[string]Audience
	secrets   map[string]secretUse // by secretReference
}

// secretUse is a personal tile's secret: where it is written and whose tile it is.
type secretUse struct{ path, person string }

// validatePersonalTile checks a personal tile at path, whose own audiences are sound: it is for one
// person, and no other person's personal tile reads its secrets.
func (d *decoder) validatePersonalTile(path string, t Tile, p *personalTiles) {
	if person, ok := d.personOf(path+".audiences", t, p.audiences); ok {
		d.checkPersonalSecrets(path+".widget", person, t.Widget.Secrets(), p.secrets)
	}
}

// personOf returns the person a personal tile is for, or reports why its audiences, at path, name
// no single person.
func (d *decoder) personOf(path string, t Tile, audiences map[string]Audience) (string, bool) {
	hint := fmt.Sprintf("a %s widget shows one person's own figures: its tile lists one audience with users: [<name>]", t.Widget.Type)
	switch list := t.Audiences; {
	case len(list) == 0:
		d.at(path, "lists no audience; %s", hint)
	case len(list) > 1:
		d.at(path, "lists %d audiences; %s", len(list), hint)
	case len(list[0]) > 1:
		d.at(path+"[0]", "%s is an entry of several audiences; %s", describeEntry(list[0]), hint)
	default:
		return d.userOf(d.namePath(path, 0, 0), list[0][0], audiences, hint)
	}
	return "", false
}

// userOf returns the one user of the audience name, written at path, or reports why it has none.
// An audience that is itself a mistake (groups and users, neither) was reported where it is.
func (d *decoder) userOf(path, name string, audiences map[string]Audience, hint string) (string, bool) {
	a := audiences[name]
	switch {
	case name == Everyone:
		d.at(path, "%q is every viewer; %s", name, hint)
	case len(a.Groups) > 0 && len(a.Users) > 0, len(a.Groups)+len(a.Users) == 0:
	case len(a.Groups) > 0:
		d.at(path, "%q is an audience of groups; %s", name, hint)
	case len(a.Users) > 1:
		d.at(path, "%q has %d users; %s", name, len(a.Users), hint)
	default:
		return a.Users[0], true
	}
	return "", false
}

// checkPersonalSecrets reports a secret of person's tile, at path, that another person's personal
// tile reads too: whoever sees either tile would get the figures of the key's owner. The same
// person's tiles may share one.
func (d *decoder) checkPersonalSecrets(path, person string, secrets map[string]Secret, seen map[string]secretUse) {
	for _, name := range slices.Sorted(maps.Keys(secrets)) {
		ref, at := secretReference(secrets[name]), path+"."+name
		first, ok := seen[ref]
		switch {
		case ref == "":
			continue // not a whole secret: the decoder said so
		case !ok:
			seen[ref] = secretUse{at, person}
		case first.person != person:
			d.at(at, "is the secret of %s, another person's tile: each person's tile needs a secret of their own", first.path)
		}
	}
}

// secretReference names where a secret comes from: its environment variable, or its file by its
// absolute path, resolved against the working directory as the secret is read, so two spellings of
// one path (relative or absolute, with "." or "..") are the same reference. Two paths to one file
// through a link, or two variables holding one key, cannot be told apart here.
func secretReference(s Secret) string {
	switch {
	case s.Env != "":
		return "env:" + s.Env
	case s.File != "":
		path, err := filepath.Abs(s.File)
		if err != nil {
			// Abs fails only without a working directory: the check then falls back to the
			// cleaned path, which still matches two spellings of an absolute one.
			path = filepath.Clean(s.File)
		}
		return "file:" + path
	}
	return ""
}
