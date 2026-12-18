import type { SearchItem } from "./generated/api";

/**
 * How well an item matches, best first: the name starts with the query,
 * a word of the name does, the name contains it, the description does, the address does.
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
 * text, encoded but otherwise as typed (docs/development/decisions/search.md: the typed text is never
 * rewritten).
 */
export function webSearchURL(template: string, query: string): string {
  return template.replaceAll("{query}", encodeURIComponent(query));
}

/**
 * The address to visit when the typed text looks like one,
 * with https:// added when it has no scheme; undefined otherwise.
 */
export function typedAddress(query: string): string | undefined {
  const text = query.trim();
  if (/\s/.test(text)) return undefined;
  if (/^https?:\/\/[^/?#]/i.test(text)) return text;
  const hostAndPort = text.split(/[/?#]/, 1)[0] ?? "";
  return looksLikeHost(hostAndPort) ? `https://${text}` : undefined;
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

/** Whether the name has a dot and ends in letters only, two or more ("example.com", not "1.2.3"). */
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
 * Prepares text for matching (docs/development/decisions/search.md): lower case, without diacritics, so
 * "tlumacz" finds "Tłumacz". A character may become several ("ß" → "ss") or none (a combining
 * mark), so each folded character remembers where in the original it came from, for the highlight.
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
 * One character folded: lower-cased, decomposed (NFD) and stripped of its accents ("ą" → "a"),
 * the combining marks that are diacritics (not vowel signs, see docs/development/decisions/search.md).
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
 * Letters that NFD does not decompose, as people type them without the diacritic. One table
 * shared by all locales, not one per locale (docs/development/decisions/search.md). Lower case only: the text
 * is lower-cased first.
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
