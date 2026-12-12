import type { SearchItem } from "./generated/api";

/**
 * How well an item matches, best first (docs/design.md §6): the name starts with the query, a word
 * of the name does, the name contains it, the description does, the address does.
 */
export const Rank = {
  NamePrefix: 0,
  WordPrefix: 1,
  InName: 2,
  InDescription: 3,
  InAddress: 4,
} as const;
export type Rank = (typeof Rank)[keyof typeof Rank];

/** A found item, with where the query matched so the row can highlight it. */
export interface Match {
  item: SearchItem;
  rank: Rank;
  /** The text the query was found in; "address" is the item's address as `shownAddress` gives it. */
  field: "name" | "description" | "address";
  /** The matched part of that text, as indices into it. */
  start: number;
  end: number;
}

/** Finds the items that match the query, best first; equal ranks keep the items' order. */
export function search(items: SearchItem[], query: string): Match[] {
  const q = fold(query.trim()).text;
  if (q === "") return [];
  const matches: Match[] = [];
  for (const item of items) {
    const m = matchItem(item, q);
    if (m) matches.push(m);
  }
  return matches.sort((a, b) => a.rank - b.rank); // sort is stable
}

/**
 * An address as people type it and as a row shows it: no scheme, no "www.", no trailing slash
 * ("https://www.example.com/" → "example.com").
 */
export function shownAddress(url: string): string {
  return url
    .replace(/^[a-z][a-z0-9+.-]*:\/\//i, "")
    .replace(/^www\./i, "")
    .replace(/\/$/, "");
}

/**
 * The web search address for the typed text: the engine's template with {query} replaced by the
 * text, encoded but otherwise as typed (docs/design.md §6: the typed text is never rewritten).
 */
export function webSearchURL(template: string, query: string): string {
  return template.replaceAll("{query}", encodeURIComponent(query));
}

function matchItem(item: SearchItem, q: string): Match | undefined {
  const name = fold(item.name);
  const at = name.text.indexOf(q);
  if (at === 0) return found(item, Rank.NamePrefix, "name", name, 0, q.length);
  const word = wordStart(name.text, q);
  if (word > 0) return found(item, Rank.WordPrefix, "name", name, word, q.length);
  if (at > 0) return found(item, Rank.InName, "name", name, at, q.length);

  const description = fold(item.description ?? "");
  const inDescription = description.text.indexOf(q);
  if (inDescription >= 0) {
    return found(item, Rank.InDescription, "description", description, inDescription, q.length);
  }

  // A typed address may carry a scheme or "www." the shown address does not.
  const address = fold(shownAddress(item.url));
  const typed = shownAddress(q);
  const inAddress = typed === "" ? -1 : address.text.indexOf(typed);
  if (inAddress >= 0) {
    return found(item, Rank.InAddress, "address", address, inAddress, typed.length);
  }
  return undefined;
}

/** Where q starts a word of text after the first (a letter or digit not preceded by one); -1 if nowhere. */
function wordStart(text: string, q: string): number {
  for (let at = text.indexOf(q, 1); at > 0; at = text.indexOf(q, at + 1)) {
    if (!isWordChar(text[at - 1] ?? "")) return at;
  }
  return -1;
}

function isWordChar(c: string): boolean {
  return /[\p{L}\p{N}]/u.test(c);
}

function found(
  item: SearchItem,
  rank: Rank,
  field: Match["field"],
  folded: Folded,
  at: number,
  length: number,
): Match {
  const [start, end] = folded.original(at, at + length);
  return { item, rank, field, start, end };
}

/** Text prepared for matching, which can map a range of it back to the original text. */
export interface Folded {
  text: string;
  /** The range of the original text that the folded range [start, end) came from. */
  original(start: number, end: number): [number, number];
}

/**
 * Prepares text for matching: lower case. One character may become several (e.g. "İ"), so each
 * folded character remembers where in the original it came from, for the highlight.
 */
export function fold(original: string): Folded {
  let text = "";
  const from: number[] = []; // for each folded code unit, the index of its original character
  let i = 0;
  for (const ch of original) {
    const lower = ch.toLowerCase();
    text += lower;
    for (let k = 0; k < lower.length; k++) from.push(i);
    i += ch.length;
  }
  return {
    text,
    original(start, end) {
      const first = from[start] ?? original.length;
      // The end is the start of the next original character after the last folded one matched.
      const last = from[end - 1] ?? first;
      const next = from.findIndex((o, k) => k >= end && o > last);
      return [first, next === -1 ? original.length : (from[next] ?? original.length)];
    },
  };
}
