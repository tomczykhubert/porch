import { groupName } from "./browse";
import type { SearchItem } from "./generated/api";
import type { Match } from "./search";

// The group filter (docs/development/decisions/search.md): chips under the palette's input, one
// of them pressed, which limit the list to the items it keeps. Pure, so the palette only draws it.

/** A chip: its label, and which items it keeps. */
export interface Chip {
  label: string;
  keeps: (item: SearchItem) => boolean;
}

/**
 * "All", which keeps every item, then a chip per group of the apps in `names` order, then, given
 * its label, `other` for the apps off the page.
 */
export function groupChips(all: string, names: string[], unnamed: string, other?: string): Chip[] {
  const group = (name: string): Chip => ({
    label: name,
    keeps: (item) => item.kind === "app" && groupName(item, unnamed) === name,
  });
  const chips = [{ label: all, keeps: () => true }, ...names.map(group)];
  if (other !== undefined) chips.push({ label: other, keeps: (item) => item.offPage === true });
  return chips;
}

/** The chip `by` (1 or -1) steps away from `index`, round from the last to the first and back. */
export function stepChip(index: number, by: number, count: number): number {
  return (index + by + count) % count;
}

/** The matches whose items the chip keeps. */
export function chipMatches(matches: Match[], chip: Chip): Match[] {
  return matches.filter((m) => chip.keeps(m.item));
}
