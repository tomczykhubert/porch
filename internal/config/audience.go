package config

import "slices"

// ForAudiences returns a copy with only what a viewer in these audiences may see. Responses are
// built from it, so another audience's items never reach them. A tile whose widget leaves the
// viewer out keeps its place without the widget.
func (c *Config) ForAudiences(audiences []string) *Config {
	out := *c
	// Clone before deleting: the slices belong to the shared config.
	out.Sites = slices.DeleteFunc(slices.Clone(c.Sites), func(s Site) bool { return !s.Audiences.Admits(audiences) })
	out.Notifications.Sources = slices.DeleteFunc(slices.Clone(c.Notifications.Sources), func(s NotificationSource) bool { return !s.Audiences.Admits(audiences) })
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

// Admits reports whether the list is empty or the viewer is in every name of one of its entries.
// An empty entry admits no one, not everyone.
func (a AudienceList) Admits(viewer []string) bool {
	return len(a) == 0 || slices.ContainsFunc(a, func(entry []string) bool {
		return len(entry) > 0 && allIn(entry, viewer)
	})
}

func allIn(names, set []string) bool {
	return !slices.ContainsFunc(names, func(name string) bool { return !slices.Contains(set, name) })
}

func Overlaps(a, b []string) bool {
	return slices.ContainsFunc(a, func(x string) bool { return slices.Contains(b, x) })
}
