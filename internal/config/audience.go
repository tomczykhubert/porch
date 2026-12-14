package config

import "slices"

// ForAudiences returns the part of the config a viewer in these audiences may see: tabs, groups,
// tiles, links and sites whose audiences, at every level, admit them (AudienceList.Admits). A
// tile whose widget's audiences leave the viewer out keeps its place without the widget. Groups
// and tabs left empty are dropped. Responses are built from this copy, so an item another audience
// may not see never reaches them. The shared config is not modified.
func (c *Config) ForAudiences(audiences []string) *Config {
	out := *c
	// Slices are cloned before deleting from them: the originals belong to the shared config.
	out.Header.Links = slices.DeleteFunc(slices.Clone(c.Header.Links), func(l Link) bool { return !l.Audiences.Admits(audiences) })
	out.Sites = slices.DeleteFunc(slices.Clone(c.Sites), func(s Site) bool { return !s.Audiences.Admits(audiences) })
	out.Tabs = nil
	for _, tab := range c.Tabs {
		if !tab.Audiences.Admits(audiences) {
			continue
		}
		tab.Groups = visibleGroups(tab.Groups, audiences)
		if len(tab.Groups) > 0 {
			out.Tabs = append(out.Tabs, tab)
		}
	}
	return &out
}

func visibleGroups(groups []Group, audiences []string) []Group {
	var out []Group
	for _, g := range groups {
		if !g.Audiences.Admits(audiences) {
			continue
		}
		g.Tiles = slices.DeleteFunc(slices.Clone(g.Tiles), func(t Tile) bool { return !t.Audiences.Admits(audiences) })
		for i, t := range g.Tiles {
			// The clone's own field is cleared; the widget itself belongs to the shared config.
			if t.Widget != nil && !t.Widget.Audiences().Admits(audiences) {
				g.Tiles[i].Widget = nil
			}
		}
		g.Links = slices.DeleteFunc(slices.Clone(g.Links), func(l Link) bool { return !l.Audiences.Admits(audiences) })
		if len(g.Tiles)+len(g.Links) > 0 {
			out = append(out, g)
		}
	}
	return out
}

// Admits reports whether a viewer in these audiences passes the list: it is empty, or the viewer is
// in every name of one of its entries. An entry is never empty in a valid config; were it, it
// would admit no one rather than everyone.
func (a AudienceList) Admits(viewer []string) bool {
	return len(a) == 0 || slices.ContainsFunc(a, func(entry []string) bool {
		return len(entry) > 0 && allIn(entry, viewer)
	})
}

// allIn reports whether every one of names is in set.
func allIn(names, set []string) bool {
	return !slices.ContainsFunc(names, func(name string) bool { return !slices.Contains(set, name) })
}

// Overlaps reports whether a and b have an element in common.
func Overlaps(a, b []string) bool {
	return slices.ContainsFunc(a, func(x string) bool { return slices.Contains(b, x) })
}
