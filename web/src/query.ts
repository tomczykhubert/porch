import { groupName } from "./browse";
import type { SearchItem } from "./generated/api";
import { fold, wordStart } from "./search";

// Qualifiers (docs/development/decisions/search.md): words such as is:hidden or group:Media typed
// in the palette's field, which keep only some apps, and the suggestions that complete them. Pure,
// so the palette only draws them.

export type Key = "is" | "group" | "tab";

/** A typed qualifier: its key, its value as typed without the quotes, and the value folded. */
export interface Qualifier {
  key: Key;
  value: string;
  folded: string;
}

/** The typed text split into the words to search for and the qualifiers. */
export interface Query {
  text: string;
  qualifiers: Qualifier[];
}

/** What the qualifiers are checked against. */
export interface QueryContext {
  items: SearchItem[];
  /** The tabs' names by their fragment, from the "tab" items. */
  tabs: Map<string, string>;
  /** The apps' groups, merged by name, in page order; `unnamed` for the apps in none. */
  groups: string[];
  unnamed: string;
  statusOf: (item: SearchItem) => string | undefined;
}

/** A row that completes the qualifier being typed. */
export interface Suggestion {
  key: Key;
  /** The value it inserts; none for a keyword alone ("group:"), whose values follow. */
  value?: string;
  /** Typed after the colon, with no whole value yet: chosen first, so Enter completes it. */
  completes: boolean;
}

/** The fixed values of is:, in the order they are suggested. */
const IS_VALUES = ["hidden", "down"];

/** Keywords are suggested once this many of their characters are typed. */
const KEYWORD_MIN = 2;

/**
 * Words separated by whitespace. A qualifier starts a word, so "localhost:3000" and "https://…"
 * stay text, and a quoted value may hold spaces, up to the closing quote or the end.
 */
const TOKEN = /(?<!\S)(is|group|tab):("[^"]*"?|\S*)|\S+/giu;

interface Token {
  start: number;
  end: number;
  text: string;
  qualifier?: Qualifier;
}

export function parseQuery(value: string): Query {
  const all = tokens(value);
  return { text: textOf(all), qualifiers: qualifiersOf(all) };
}

/** Whether an item is kept: an app that every qualifier keeps. */
export function keeps(query: Query, ctx: QueryContext): (item: SearchItem) => boolean {
  const tests = query.qualifiers.map((q) => qualifierTest(q, ctx));
  return (item) => item.kind === "app" && tests.every((test) => test(item));
}

/**
 * The suggestions for the word that ends at the caret, in page order: keywords from their second
 * character, values after the colon. None that keeps no app with the other qualifiers, and none
 * already typed whole.
 */
export function suggest(value: string, caret: number, ctx: QueryContext): Suggestion[] {
  const all = tokens(value);
  const token = all.find((t) => t.end === caret);
  if (!token || /\S/u.test(value[caret] ?? "")) return [];
  const others = qualifiersOf(all.filter((t) => t !== token));
  const keepsSome = (key: Key, name: string) =>
    ctx.items.some(keeps({ text: "", qualifiers: [...others, qualifier(key, name)] }, ctx));
  if (token.qualifier) {
    const { key, folded } = token.qualifier;
    const names = namesOf(key, ctx);
    const whole = names.some((name) => fold(name).text === folded);
    return names
      .filter((name) => fold(name).text !== folded && startsName(fold(name).text, folded))
      .filter((name) => keepsSome(key, name))
      .map((name) => ({ key, value: name, completes: !whole }));
  }
  return keywordSuggestions(token.text).filter((s) =>
    s.value === undefined
      ? namesOf(s.key, ctx).some((name) => keepsSome(s.key, name))
      : keepsSome(s.key, s.value),
  );
}

/** The field with the word at the caret replaced by the suggestion, and where the caret goes. */
export function accept(
  value: string,
  caret: number,
  suggestion: Suggestion,
): { value: string; caret: number } {
  const start = tokens(value).find((t) => t.end === caret)?.start ?? caret;
  const head = value.slice(0, start) + qualifierText(suggestion);
  const rest = value.slice(caret);
  if (suggestion.value === undefined) return { value: head + rest, caret: head.length };
  // A whole qualifier is followed by a space, the one already there or a new one.
  return { value: head + (/^\s/u.test(rest) ? rest : ` ${rest}`), caret: head.length + 1 };
}

/** "group:", "is:hidden", or a value with spaces in quotes: group:"Smart home". */
export function qualifierText(suggestion: Suggestion): string {
  const value = suggestion.value ?? "";
  return `${suggestion.key}:${/\s/u.test(value) ? `"${value}"` : value}`;
}

function tokens(value: string): Token[] {
  return [...value.matchAll(TOKEN)].map((m) => {
    const start = m.index;
    const token: Token = { start, end: start + m[0].length, text: m[0] };
    const key = m[1]?.toLowerCase() as Key | undefined;
    if (key) token.qualifier = qualifier(key, unquoted(m[2] ?? ""));
    return token;
  });
}

function unquoted(value: string): string {
  if (!value.startsWith('"')) return value;
  return value.length > 1 && value.endsWith('"') ? value.slice(1, -1) : value.slice(1);
}

function qualifier(key: Key, value: string): Qualifier {
  return { key, value, folded: fold(value.trim()).text };
}

function textOf(all: Token[]): string {
  return all
    .filter((t) => !t.qualifier)
    .map((t) => t.text)
    .join(" ");
}

function qualifiersOf(all: Token[]): Qualifier[] {
  return all.flatMap((t) => (t.qualifier ? [t.qualifier] : []));
}

/** An empty value keeps every app, so "group:" lists them all while its value is typed. */
function qualifierTest(q: Qualifier, ctx: QueryContext): (item: SearchItem) => boolean {
  if (q.folded === "") return () => true;
  const names = matching(namesOf(q.key, ctx), q.folded);
  switch (q.key) {
    case "is":
      return (item) =>
        (names.includes("hidden") && item.offPage === true) ||
        (names.includes("down") && ctx.statusOf(item) === "down");
    case "group":
      return (item) => names.includes(groupName(item, ctx.unnamed));
    case "tab":
      return (item) => names.includes(ctx.tabs.get(item.tab ?? "") ?? "");
  }
}

/** What a key's values name, in page order. */
function namesOf(key: Key, ctx: QueryContext): string[] {
  if (key === "is") return IS_VALUES;
  return key === "group" ? ctx.groups : [...ctx.tabs.values()];
}

/** The names the folded value equals, else every name it starts or starts a word in. */
function matching(names: string[], folded: string): string[] {
  const equal = names.filter((name) => fold(name).text === folded);
  return equal.length > 0 ? equal : names.filter((name) => startsName(fold(name).text, folded));
}

function startsName(name: string, folded: string): boolean {
  return name.startsWith(folded) || wordStart(name, folded) > 0;
}

/** "is" offers its two values at once; "gr" and "ta" offer the keyword, for a value to follow. */
function keywordSuggestions(typed: string): Suggestion[] {
  const word = typed.toLowerCase();
  if (word.length < KEYWORD_MIN) return [];
  if ("is".startsWith(word))
    return IS_VALUES.map((value) => ({ key: "is", value, completes: false }));
  const keys: Key[] = ["group", "tab"];
  return keys.filter((key) => key.startsWith(word)).map((key) => ({ key, completes: false }));
}
