import type { SearchItem } from "./generated/api";

/** How well an item matches, best first. */
export const Rank = {
  NamePrefix: 0,
  WordPrefix: 1,
  InName: 2,
  InDescription: 3,
  InAddress: 4,
  InGroup: 5,
} as const;
export type Rank = (typeof Rank)[keyof typeof Rank];

/** A found item, with where the query matched so the row can highlight it. */
export interface Match {
  item: SearchItem;
  rank: Rank;
  /**
   * "address" is the item's address as `shownAddress` gives it. "group" is an app's group, which
   * its row does not show, so its range is empty.
   */
  field: "name" | "description" | "address" | "group";
  /** The matched part of that text, as indices into it. */
  start: number;
  end: number;
}

/** Best first; equal ranks keep the items' order. */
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
 * The match Enter takes: the best rank, and among equal ranks the one whose section comes first
 * (`place` is its index among the palette's sections), so a tab still beats an app of the same
 * name, and an app of an earlier group one of a later group.
 */
export function bestMatch(matches: Match[], place: (m: Match) => number): Match | undefined {
  let best: Match | undefined;
  for (const m of matches) {
    if (!best || m.rank < best.rank || (m.rank === best.rank && place(m) < place(best))) best = m;
  }
  return best;
}

/** Pasted text as a query: every run of whitespace, line breaks and tabs included, is one space. */
export function pastedQuery(pasted: string): string {
  return pasted.replace(/\s+/g, " ").trim();
}

/** An address as a row shows it: "https://www.example.com/" → "example.com". */
export function shownAddress(url: string): string {
  return url
    .replace(/^[a-z][a-z0-9+.-]*:\/\//i, "")
    .replace(/^www\./i, "")
    .replace(/\/$/, "");
}

/** The text goes encoded but otherwise as typed (docs/development/decisions/search.md). */
export function webSearchURL(template: string, query: string): string {
  return template.replaceAll("{query}", encodeURIComponent(query));
}

/** The address to visit when the typed text looks like one; https:// is added to a bare host. */
export function typedAddress(query: string): string | undefined {
  const text = query.trim();
  if (/\s/.test(text)) return undefined;
  if (/^https?:\/\/[^/?#]/i.test(text)) return webAddress(text) ? text : undefined;
  const hostAndPort = text.split(/[/?#]/, 1)[0] ?? "";
  return looksLikeHost(hostAndPort) && webAddress(`https://${text}`)
    ? `https://${text}`
    : undefined;
}

/** The address as the browser takes it, when it is a web address: no other scheme is a link. */
export function webAddress(address: string): URL | undefined {
  try {
    const url = new URL(address);
    return url.protocol === "https:" || url.protocol === "http:" ? url : undefined;
  } catch {
    return undefined;
  }
}

function looksLikeHost(hostAndPort: string): boolean {
  const parts = /^(\[[0-9a-f:.]+\]|[\p{L}\p{N}.-]+)(:\d{1,5})?$/iu.exec(hostAndPort);
  if (!parts) return false;
  const [, host = "", port] = parts;
  return (
    port !== undefined ||
    host.startsWith("[") || // an IPv6 address
    host.toLowerCase() === "localhost" ||
    isIPv4(host) ||
    hasTopLevelDomain(host)
  );
}

function isIPv4(host: string): boolean {
  const octets = host.split(".");
  return octets.length === 4 && octets.every((o) => /^\d{1,3}$/.test(o) && Number(o) <= 255);
}

/** A dot, and an ending of two or more letters ("example.com", not "1.2.3"). */
function hasTopLevelDomain(host: string): boolean {
  return /^(?:[\p{L}\p{N}-]+\.)+\p{L}{2,}$/u.test(host);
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

  if (item.kind === "tab") return undefined; // its "address" is only the tab's fragment

  // A typed address may carry a scheme or "www." the shown address does not.
  const address = fold(shownAddress(item.url));
  const typed = shownAddress(q);
  const inAddress = typed === "" ? -1 : address.text.indexOf(typed);
  if (inAddress >= 0) {
    return found(item, Rank.InAddress, "address", address, inAddress, typed.length);
  }
  return item.kind === "app" && inGroup(item.group ?? "", q)
    ? { item, rank: Rank.InGroup, field: "group", start: 0, end: 0 }
    : undefined;
}

/** Below this many characters a group's name matches only whole. */
const GROUP_MIN = 3;

/**
 * Whether q starts the group's name or a word in it (docs/development/decisions/search.md), so
 * typing a group's name lists its apps.
 */
function inGroup(group: string, q: string): boolean {
  const name = fold(group).text;
  if (q.length < GROUP_MIN && name !== q) return false;
  return name.startsWith(q) || wordStart(name, q) > 0;
}

/** Where q starts a word of text after the first; -1 if nowhere. */
export function wordStart(text: string, q: string): number {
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
 * Prepares text for matching (docs/development/decisions/search.md): lower case, without
 * diacritics. A character may become several ("ß" → "ss") or none (a combining mark), so each
 * folded character remembers where in the original it came from, for the highlight.
 */
export function fold(original: string): Folded {
  let text = "";
  const from: number[] = []; // for each folded code unit, the index of its original character
  let i = 0;
  for (const ch of original) {
    const folded = foldCharacter(ch);
    text += folded;
    for (let k = 0; k < folded.length; k++) from.push(i);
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

/**
 * Strips only the combining marks that are diacritics, not vowel signs
 * (docs/development/decisions/search.md).
 */
function foldCharacter(ch: string): string {
  // ASCII has no accents and nothing in the table; most text is ASCII and this runs per keystroke.
  if (ch < "\x80") return ch.toLowerCase();
  const bare = ch
    .toLowerCase()
    .normalize("NFD")
    .replace(/(?=\p{Diacritic})\p{Mn}/gu, "");
  let folded = "";
  for (const c of bare) folded += letterFolds[c] ?? c;
  return folded;
}

/**
 * Letters that NFD does not decompose, as people type them without the diacritic. One table for
 * all locales (docs/development/decisions/search.md). Lower case only: the text is lower-cased
 * first.
 */
const letterFolds: Readonly<Record<string, string>> = {
  æ: "ae",
  ð: "d",
  đ: "d",
  ħ: "h",
  ı: "i",
  ł: "l",
  ŀ: "l",
  ø: "o",
  œ: "oe",
  ß: "ss",
  ſ: "s",
  þ: "th",
  ŧ: "t",
};
