import { type AppSection, appSections, groupNames, sectionPlace } from "./browse";
import { element, icon } from "./elements";
import type { SearchItem, WebSearch } from "./generated/api";
import { REST_MS, type Subject, towardsPane } from "./preview";
import { mountPreview, type PreviewPane } from "./previewpane";
import {
  accept,
  type Listing,
  listing,
  type QueryContext,
  qualifierText,
  type Suggestion,
} from "./query";
import {
  bestMatch,
  type Match,
  pastedQuery,
  shownAddress,
  typedAddress,
  webSearchURL,
} from "./search";
import { statusOf } from "./status";

const SVG_NS = "http://www.w3.org/2000/svg";

/** What other parts of the page open the palette for. */
export interface Palette {
  /** Opens the palette with this text in the field: the Other apps button gives is:hidden tab:<name>. */
  open(query: string): void;
}

/**
 * Wires the search field and the palette (docs/development/decisions/search.md): a click on the
 * field or "/" opens it listing every app (browse mode), and typing or pasting anywhere on the page
 * opens it searching. Qualifiers in the field keep only some apps, and suggestions complete them.
 */
export function mountPalette(
  items: SearchItem[],
  web: WebSearch,
  labels: Record<string, string>,
): Palette {
  const dialog = document.querySelector<HTMLDialogElement>("dialog.palette");
  const input = dialog?.querySelector<HTMLInputElement>("input");
  const results = dialog?.querySelector<HTMLElement>(".palette-results");
  const pane = dialog?.querySelector<HTMLElement>(".palette-preview");
  const empty = dialog?.querySelector<HTMLElement>(".palette-empty");
  const field = document.querySelector<HTMLButtonElement>(".search-field");
  if (!dialog || !input || !results || !pane || !empty || !field) return { open: () => {} };
  const close = () => dialog.close();
  const preview = mountPreview(pane, items, web, labels, (e) => {
    if (!opensElsewhere(e)) close();
  });
  const unnamed = results.querySelector<HTMLElement>(".palette-apps")?.dataset.label ?? "";
  const groups = groupNames(items, unnamed);
  const list = new ResultList(
    results,
    input,
    preview,
    { web, labels, groups, unnamed },
    {
      close,
      accept: (s) => typing.accept(s),
    },
  );
  const typing = mountTyping(dialog, input, empty, list, queryContext(items, groups, unnamed));
  // Cleared on opening, not on closing: Chromium sends "close" late when typing follows Esc at
  // once, after the palette is open again, so clearing then would drop the new text. Without a
  // query the character that opened it follows at once. A query is set once the input shows:
  // WebKit puts the caret at the start of a value set before.
  const open = (query?: string) => {
    input.value = "";
    dialog.showModal();
    if (query === undefined) {
      typing.clear();
      return;
    }
    input.value = query; // the caret goes to the end
    typing.refresh();
  };
  mountOpenings(dialog, input, field, open);
  // WebKit leaves the focus in the closed palette's input right after Esc.
  input.addEventListener("keydown", (e) => {
    if (dialog.open) list.onKey(e);
  });
  dialog.addEventListener("click", (e) => {
    if (e.target === dialog) dialog.close(); // the backdrop: the box inside fills the dialog
  });
  return { open };
}

/** What the qualifiers are checked against: the tabs come from the tab results. */
function queryContext(items: SearchItem[], groups: string[], unnamed: string): QueryContext {
  const tabs = new Map(items.filter((i) => i.kind === "tab").map((i) => [i.url, i.name]));
  return { items, tabs, groups, unnamed, statusOf };
}

/** The list for the field as it is typed in, and accepting a suggestion. */
interface Typing {
  refresh(): void;
  /** An empty list, for the character that is about to be typed. */
  clear(): void;
  accept(suggestion: Suggestion): void;
}

const NOTHING: Listing = { matches: [], typed: "", suggestions: [], none: false };

/**
 * Shows the list for the field's text and caret, again when either changes: the suggestions are
 * for the word at the caret, which also moves without an input event (an arrow, a tap, a drag). A
 * suggestion is accepted at the caret the rows were made for.
 */
function mountTyping(
  dialog: HTMLDialogElement,
  input: HTMLInputElement,
  empty: HTMLElement,
  list: ResultList,
  ctx: QueryContext,
): Typing {
  let caret = 0;
  const show = (shown: Listing) => {
    list.show(shown);
    const words = shown.none ? (empty.dataset.words ?? "") : "";
    if (empty.textContent !== words) empty.textContent = words; // announced once
  };
  const refresh = () => {
    caret = input.selectionStart ?? input.value.length;
    show(listing(input.value, caret, ctx));
  };
  input.addEventListener("input", () => {
    if (dialog.open) refresh();
  });
  document.addEventListener("selectionchange", () => {
    const moved = document.activeElement === input && input.selectionStart !== caret;
    if (dialog.open && moved) refresh();
  });
  return {
    refresh,
    clear: () => show(NOTHING),
    accept(suggestion) {
      const next = accept(input.value, caret, suggestion);
      input.value = next.value;
      input.setSelectionRange(next.caret, next.caret);
      refresh();
    },
  };
}

/** A click on the search field or "/" opens the palette browsing; typing or pasting, searching. */
function mountOpenings(
  dialog: HTMLDialogElement,
  input: HTMLInputElement,
  field: HTMLButtonElement,
  open: (query?: string) => void,
): void {
  field.addEventListener("click", () => open(""));
  document.addEventListener("keydown", (e) => {
    if (dialog.open || !startsTyping(e, input)) return;
    if (e.key === "/") {
      e.preventDefault(); // it opens the palette; it is not typed, and holding it opens it once
      if (!e.repeat) open("");
      return;
    }
    // Opening during the keydown moves the focus to the input before the character is inserted,
    // so the browser types it there (the event is not cancelled).
    open();
  });
  document.addEventListener("paste", (e) => {
    if (dialog.open || !outsideField(e.target, input)) return;
    const query = pastedQuery(e.clipboardData?.getData("text/plain") ?? "");
    if (query === "") return;
    e.preventDefault();
    open(query);
  });
}

/**
 * A row's address, when it is one the server gives or the user types: a tab's fragment on this
 * page, or a web address, taken as parsed so that no other scheme becomes a link.
 */
function linkable(url: string): string | undefined {
  if (url.startsWith("#")) return url;
  try {
    const parsed = new URL(url);
    return parsed.protocol === "https:" || parsed.protocol === "http:" ? parsed.href : undefined;
  } catch {
    return undefined; // not an address
  }
}

/** A click that opens a link elsewhere: in a new tab or window, or as a download. */
function opensElsewhere(e: MouseEvent): boolean {
  return e.metaKey || e.ctrlKey || e.shiftKey || e.altKey;
}

/**
 * A printable character that no shortcut uses: Ctrl/⌘ combinations stay with the browser, but
 * AltGr, which reports Ctrl+Alt, still types. Not a space (it scrolls), and not inside a field
 * other than the closed palette's own input (WebKit leaves the focus there right after Esc).
 */
function startsTyping(e: KeyboardEvent, paletteInput: HTMLInputElement): boolean {
  if (e.defaultPrevented || e.isComposing || e.metaKey || (e.ctrlKey && !e.altKey)) return false;
  if ([...e.key].length !== 1 || e.key.trim() === "") return false;
  return outsideField(e.target, paletteInput);
}

/** Whether a target is outside the fields a viewer writes in; the closed palette's own input is. */
function outsideField(t: EventTarget | null, paletteInput: HTMLInputElement): boolean {
  if (t === paletteInput) return true;
  return !(
    t instanceof HTMLElement &&
    (t.isContentEditable || t.closest("input, textarea, select"))
  );
}

/** What the rows show beyond the page: the web search, the labels, and the apps' groups. */
interface RowSources {
  web: WebSearch;
  labels: Record<string, string>;
  groups: string[]; // in the page's order
  unnamed: string; // the heading of the apps that are in no group
}

/** What the list asks of the palette. */
interface ListActions {
  close(): void;
  accept(suggestion: Suggestion): void;
}

/** The palette's results: the rows of each group, the chosen row, and opening or accepting it. */
class ResultList {
  private rows: HTMLAnchorElement[] = [];
  private suggestions: Suggestion[] = [];
  private whole: Suggestion | undefined; // the value already typed whole, which Tab accepts
  private subjects: Subject[] = []; // what each row stands for, for the preview pane
  private firstMatch: number | undefined; // the index of the best match's row, if any
  private chosen = 0;
  private best: Match | undefined; // the match Enter takes, whichever group it is in
  private pointer: { x: number; y: number } | undefined; // where it was last seen over these rows
  private resting: ReturnType<typeof setTimeout> | undefined; // chooses the row under the pointer

  constructor(
    private readonly results: HTMLElement,
    private readonly input: HTMLInputElement,
    private readonly preview: PreviewPane,
    private readonly sources: RowSources,
    private readonly actions: ListActions,
  ) {}

  /**
   * The sections keep the page's order, the apps' groups being the config's. The best match
   * (`bestMatch`) is chosen even below another section or the typed address, so a half-typed host
   * never opens a wrong address; with no match, the first row after the suggestions is. A
   * suggestion that completes a value is chosen instead, so Enter completes it.
   */
  show({ matches, typed, suggestions, whole }: Listing): void {
    const { groups, unnamed } = this.sources;
    const address = typedAddress(typed);
    this.suggestions = suggestions;
    this.whole = whole;
    this.rows = [];
    this.subjects = [];
    this.firstMatch = undefined;
    // Where the pointer was over the old rows says nothing about its way over the new ones.
    this.pointer = undefined;
    clearTimeout(this.resting);
    this.best = bestMatch(matches, sectionPlace(groups, unnamed));
    for (const part of this.results.children as HTMLCollectionOf<HTMLElement>) {
      if (part.classList.contains("palette-apps")) {
        const sections = appSections(matches, groups, unnamed);
        part.replaceChildren(...sections.map((s, i) => this.appGroup(s, i)));
        continue;
      }
      const rows = this.groupRows(part, matches, typed, address);
      part.hidden = rows.length === 0;
      part.querySelector(".palette-rows")?.replaceChildren(...rows);
    }
    this.results.hidden = this.rows.length === 0;
    this.input.setAttribute("aria-expanded", String(!this.results.hidden));
    // The suggestions are the first rows.
    const after = this.rows.length > suggestions.length ? suggestions.length : 0;
    this.choose(suggestions[0]?.completes ? 0 : (this.firstMatch ?? after));
  }

  onKey(e: KeyboardEvent): void {
    const subject = this.subjects[this.chosen];
    const suggestion = subject?.kind === "filter" ? subject.suggestion : undefined;
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault(); // the caret stays where it is
      this.choose(this.chosen + (e.key === "ArrowDown" ? 1 : -1));
    } else if (e.key === "Tab" && !(e.shiftKey || e.altKey || e.ctrlKey || e.metaKey)) {
      // The chosen suggestion, else the value typed whole, else the first; with none, Tab is the
      // browser's. Held down, it accepts once.
      const taken = suggestion ?? this.whole ?? this.suggestions[0];
      if (!taken || e.isComposing) return;
      e.preventDefault();
      if (!e.repeat) this.actions.accept(taken);
    } else if (e.key === "Enter" && suggestion && !e.isComposing) {
      e.preventDefault();
      this.actions.accept(suggestion);
    } else if (e.key === "Enter" && !e.isComposing) {
      const row = this.rows[this.chosen];
      // A row without an address (linkable) opens nothing: "" would reload the page.
      if (!row?.hasAttribute("href")) return;
      e.preventDefault();
      if (e.metaKey || e.ctrlKey) window.open(row.href, "_blank", "noopener");
      else this.open(row);
    }
  }

  /** Opens a row in this tab; a tab is shown as a click on it does, and the palette gives way. */
  private open(row: HTMLAnchorElement): void {
    window.location.assign(row.href);
    if (row.dataset.kind === "tab") this.actions.close();
  }

  private choose(index: number): void {
    if (this.rows.length === 0) {
      this.input.removeAttribute("aria-activedescendant");
      this.preview.show(undefined);
      return;
    }
    this.chosen = Math.min(Math.max(index, 0), this.rows.length - 1);
    this.rows.forEach((row, i) => {
      row.setAttribute("aria-selected", String(i === this.chosen));
    });
    const row = this.rows[this.chosen];
    const subject = this.subjects[this.chosen];
    if (!row || !subject) return;
    this.input.setAttribute("aria-activedescendant", row.id);
    row.scrollIntoView({ block: "nearest" });
    this.preview.show({ subject, row });
  }

  /** The rows of one config group, under its name. */
  private appGroup(section: AppSection, index: number): HTMLElement {
    const group = element("div", "palette-group");
    const heading = element("h2", undefined, section.name);
    heading.id = `search-group-app-${index}`;
    group.setAttribute("role", "group");
    group.setAttribute("aria-labelledby", heading.id);
    const rows = element("div", "palette-rows");
    rows.append(...section.matches.map((m) => this.matchRow(m)));
    group.append(heading, rows);
    return group;
  }

  /** The rows of one of the template's groups, by its kind. */
  private groupRows(
    part: HTMLElement,
    matches: Match[],
    query: string,
    address: string | undefined,
  ): HTMLAnchorElement[] {
    const kind = part.dataset.kind;
    switch (kind) {
      case "filter":
        return this.suggestions.map((s) => this.filterRow(s, part.dataset.key ?? ""));
      case "url":
        return address === undefined ? [] : [this.urlRow(address)];
      case "web":
        return query === "" ? [] : [this.webRow(query)];
      default:
        return matches.filter((m) => m.item.kind === kind).map((m) => this.matchRow(m));
    }
  }

  private matchRow(m: Match): HTMLAnchorElement {
    if (m === this.best) this.firstMatch = this.rows.length;
    const subject: Subject = { kind: "item", item: m.item };
    const name = text("palette-name", m.item.name, m.field === "name" ? m : undefined);
    if (m.item.kind === "tab") return this.tabRow(m.item.url, subject, name);
    const detail = m.field === "address" ? shownAddress(m.item.url) : (m.item.description ?? "");
    const content = [...icon(m.item), name];
    if (detail) content.push(text("palette-detail", detail, m.field === "name" ? undefined : m));
    return this.row(m.item.url, subject, ...content);
  }

  private tabRow(url: string, subject: Subject, name: HTMLElement): HTMLAnchorElement {
    const row = this.row(url, subject, glyph("search-tab"), name);
    row.dataset.kind = "tab";
    // The link itself switches the tab; a click that opens it elsewhere keeps the palette.
    row.addEventListener("click", (e) => {
      if (!opensElsewhere(e)) this.actions.close();
    });
    return row;
  }

  /**
   * A suggestion, with the key that accepts it (`tabKey`) where page.css shows it. A click accepts
   * it too.
   */
  private filterRow(suggestion: Suggestion, tabKey: string): HTMLAnchorElement {
    const words = suggestion.key === "is" ? suggestion.value : suggestion.key;
    const description = this.sources.labels[`search.qualifier_${words}`] ?? "";
    const subject: Subject = { kind: "filter", suggestion, description };
    const key = element("kbd", "palette-key", tabKey);
    key.setAttribute("aria-hidden", "true");
    const name = text("palette-name", qualifierText(suggestion));
    const row = this.row(
      "",
      subject,
      glyph("search-filter"),
      name,
      text("palette-detail", description),
      key,
    );
    row.addEventListener("mousedown", (e) => e.preventDefault()); // the focus stays in the input
    row.addEventListener("click", () => this.actions.accept(suggestion));
    return row;
  }

  private urlRow(address: string): HTMLAnchorElement {
    const subject: Subject = { kind: "url", address };
    const label = this.sources.labels["search.visit"] ?? "";
    return this.typedRow(address, subject, [glyph("search-url")], address, label);
  }

  private webRow(query: string): HTMLAnchorElement {
    const { web } = this.sources;
    const url = webSearchURL(web.url, query);
    return this.typedRow(url, { kind: "web", query }, icon(web), query, web.label);
  }

  /** The typed text beside a fixed label; the text gives way to the label. */
  private typedRow(
    url: string,
    subject: Subject,
    rowIcons: Element[],
    typed: string,
    label: string,
  ): HTMLAnchorElement {
    const row = this.row(
      url,
      subject,
      ...rowIcons,
      text("palette-name", typed),
      text("palette-detail", label),
    );
    row.classList.add("palette-row-typed");
    return row;
  }

  private row(url: string, subject: Subject, ...content: Node[]): HTMLAnchorElement {
    const index = this.rows.length;
    const a = element("a", "palette-row");
    a.id = `search-result-${index}`;
    const href = linkable(url);
    if (href !== undefined) a.href = href;
    a.tabIndex = -1;
    a.setAttribute("role", "option");
    a.addEventListener("mousemove", (e) => this.pointAt(index, e));
    a.addEventListener("mouseleave", () => clearTimeout(this.resting));
    a.append(...content);
    this.rows.push(a);
    this.subjects.push(subject);
    return a;
  }

  /**
   * A pointer on its way to the pane keeps the chosen row (`towardsPane`). One that rests on a row
   * chooses it after all, so the chosen row is never another than the one under the pointer.
   */
  private pointAt(index: number, e: MouseEvent): void {
    const from = this.pointer;
    this.pointer = { x: e.clientX, y: e.clientY };
    clearTimeout(this.resting);
    if (from && this.preview.shown() && towardsPane(e.clientX - from.x, e.clientY - from.y)) {
      this.resting = setTimeout(() => this.choose(index), REST_MS);
    } else if (this.chosen !== index) {
      this.choose(index);
    }
  }
}

/** A line glyph from the dialog's sprite, drawn like a logo. */
function glyph(symbol: string): SVGSVGElement {
  const svg = document.createElementNS(SVG_NS, "svg");
  svg.classList.add("palette-icon", "palette-glyph");
  svg.setAttribute("aria-hidden", "true");
  const use = document.createElementNS(SVG_NS, "use");
  use.setAttribute("href", `#${symbol}`);
  svg.append(use);
  return svg;
}

/** The matched part, if given, goes in a <mark>. */
function text(className: string, value: string, hit?: Match): HTMLElement {
  const span = element("span", className);
  if (!hit || hit.start === hit.end) {
    span.textContent = value;
    return span;
  }
  const mark = element("mark");
  mark.textContent = value.slice(hit.start, hit.end);
  span.append(value.slice(0, hit.start), mark, value.slice(hit.end));
  return span;
}
