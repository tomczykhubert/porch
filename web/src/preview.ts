import type { SearchItem, WebSearch } from "./generated/api";
import { qualifierText, type Suggestion } from "./query";
import { shownAddress } from "./search";

// What the palette's preview pane says about the chosen row (docs/development/decisions/search.md),
// from the boot data alone. previewpane.ts draws it.

/**
 * The chosen row: a found item, a typed address to visit, the web search for the typed text, or a
 * suggested qualifier with what it keeps.
 */
export type Subject =
  | { kind: "item"; item: SearchItem }
  | { kind: "url"; address: string }
  | { kind: "web"; query: string }
  | { kind: "filter"; suggestion: Suggestion; description: string };

/** The pane's text slots. Every kind has each one, empty when it has nothing for it. */
export interface PreviewText {
  kind: "app" | "site" | "tab" | "url" | "web" | "filter";
  name: string;
  description: string;
  place: string;
  address: string;
}

export function previewText(
  subject: Subject,
  items: SearchItem[],
  web: WebSearch,
  visitLabel: string,
): PreviewText {
  const none = { place: "", address: "" };
  if (subject.kind === "url") {
    return { kind: "url", name: hostOf(subject.address), description: visitLabel, ...none };
  }
  if (subject.kind === "filter") {
    const { suggestion, description } = subject;
    return { kind: "filter", name: qualifierText(suggestion), description, ...none };
  }
  if (subject.kind === "web") {
    return {
      kind: "web",
      name: subject.query,
      description: web.label,
      ...none,
      address: hostOf(web.url),
    };
  }
  const { item } = subject;
  if (item.kind === "tab") {
    return {
      kind: "tab",
      name: item.name,
      description: groupsOn(item, items).join(" · "),
      ...none,
    };
  }
  return {
    kind: item.kind === "site" ? "site" : "app",
    name: item.name,
    description: item.description ?? "",
    place: placeOf(item, items),
    address: shownAddress(item.url),
  };
}

/** "https://www.example.com:8080/a?b" → "example.com:8080". */
function hostOf(url: string): string {
  return shownAddress(url).split(/[/?#]/, 1)[0] ?? "";
}

function groupsOn(tab: SearchItem, items: SearchItem[]): string[] {
  const names = appsOn(tab, items).map((app) => app.group ?? "");
  return [...new Set(names)].filter((name) => name);
}

/** The apps of a tab that are on the page, in page order. */
export function appsOn(tab: SearchItem, items: SearchItem[]): SearchItem[] {
  return items.filter((i) => i.kind === "app" && i.tab === tab.url && !i.offPage);
}

/** "Home › Media"; the tab or the group alone when the other has no name; "" for a site. */
function placeOf(item: SearchItem, items: SearchItem[]): string {
  const tab = item.tab ? items.find((i) => i.kind === "tab" && i.url === item.tab)?.name : "";
  return [tab, item.group].filter((part) => part).join(" › ");
}

/**
 * At most `cells` icons. With more apps the last cell says how many more there are, so the icons
 * never take another row.
 */
export function tabIcons(apps: SearchItem[], cells: number): { shown: SearchItem[]; more: number } {
  if (apps.length <= cells) return { shown: apps, more: 0 };
  return { shown: apps.slice(0, cells - 1), more: apps.length - cells + 1 };
}

/**
 * How long a pointer that stopped on its way to the pane waits before choosing the row under it.
 * The pane waits as long on an app off the page before asking for its figures.
 */
export const REST_MS = 150;

/**
 * Whether the pointer moves mostly rightwards, towards the pane. On its way it may cross other
 * rows, which must not change the row the pane shows.
 */
export function towardsPane(dx: number, dy: number): boolean {
  return dx > 0 && dx >= Math.abs(dy);
}
