import type { SearchItem } from "./generated/api";
import { type Match, Rank } from "./search";

// Browse mode (docs/development/decisions/search.md): the palette's list while the field is empty,
// and the sections the apps are listed in while typing. Pure, so the palette only draws them.

/** The apps of one config group, as the palette lists them. */
export interface AppSection {
  name: string;
  matches: Match[];
}

/** Every app and site, in page order and without a highlight: what an empty field lists. */
export function browseMatches(items: SearchItem[]): Match[] {
  return items
    .filter((item) => item.kind !== "tab")
    .map((item) => ({ item, rank: Rank.NamePrefix, field: "name", start: 0, end: 0 }));
}

/** The names of the groups the apps are in, merged by name, in the order the page first shows them. */
export function groupNames(items: SearchItem[], unnamed: string): string[] {
  const names = items.filter((i) => i.kind === "app").map((i) => groupName(i, unnamed));
  return [...new Set(names)];
}

/** The apps among the matches, split by their group in `names` order; a group without one is left out. */
export function appSections(matches: Match[], names: string[], unnamed: string): AppSection[] {
  const sections = names.map((name) => ({ name, matches: [] as Match[] }));
  for (const m of matches) {
    if (m.item.kind !== "app") continue;
    sections[names.indexOf(groupName(m.item, unnamed))]?.matches.push(m);
  }
  return sections.filter((s) => s.matches.length > 0);
}

/**
 * Where a match's section comes in the palette, for `bestMatch`: tabs, then the groups of apps in
 * `names` order, then sites.
 */
export function sectionPlace(names: string[], unnamed: string): (m: Match) => number {
  return ({ item }) => {
    if (item.kind === "tab") return 0;
    if (item.kind === "app") return 1 + names.indexOf(groupName(item, unnamed));
    return 1 + names.length;
  };
}

/** The group's name, or the word for an app that is in none. */
export function groupName(item: SearchItem, unnamed: string): string {
  return item.group || unnamed;
}
