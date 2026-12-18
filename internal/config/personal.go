package config

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
)

// A personal tile shows one person's own figures (Widget.Personal): it names one audience of one
// user, and no other person's personal tile may read its secrets
// (docs/development/decisions/widgets.md).

// Person returns the user a personal tile is for, or "" for any other tile.
func (c *Config) Person(t Tile) string {
	if t.Widget == nil || !t.Widget.Personal() || len(t.Audiences) != 1 || len(t.Audiences[0]) != 1 {
		return ""
	}
	if users := c.Audiences[t.Audiences[0][0]].Users; len(users) == 1 {
		return users[0]
	}
	return ""
}

// personalTiles carries the check of the personal tiles across the whole file.
type personalTiles struct {
	audiences map[string]Audience
	secrets   map[string]secretUse // by secretReference: its first use by a personal tile
}

type secretUse struct{ path, person string }

// validatePersonalTile is for a tile whose own audiences are sound.
func (d *decoder) validatePersonalTile(path string, t Tile, p *personalTiles) {
	if person, ok := d.personOf(path+".audiences", t, p.audiences); ok {
		d.checkPersonalSecrets(path+".widget", person, t.Widget.Secrets(), p.secrets)
	}
}

// personOf returns the person a personal tile is for, or reports why its audiences name no single
// person.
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

// userOf returns the one user of the audience name. An audience that is itself a mistake (groups
// and users, or neither) was reported where it is.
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

// checkPersonalSecrets reports a secret another person's personal tile reads too: whoever sees
// either tile would get the key owner's figures. One person's tiles may share a secret.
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

// secretReference names where a secret comes from. A file is named by its absolute path, so two
// spellings of one path are the same reference. Two paths to one file through a link, or two
// variables holding one key, cannot be told apart here.
func secretReference(s Secret) string {
	switch {
	case s.Env != "":
		return "env:" + s.Env
	case s.File != "":
		path, err := filepath.Abs(s.File)
		if err != nil {
			// Abs fails only without a working directory. The cleaned path still matches two
			// spellings of an absolute one.
			path = filepath.Clean(s.File)
		}
		return "file:" + path
	}
	return ""
}
