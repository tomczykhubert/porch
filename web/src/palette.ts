import type { SearchItem, WebSearch } from "./generated/api";
import { type Match, search, shownAddress, typedAddress, webSearchURL } from "./search";

const SVG_NS = "http://www.w3.org/2000/svg";

/**
 * Wires the search field and the palette (docs/development/decisions/search.md): a click on the field, or
 * typing anywhere on the page, opens the palette; the results follow the input, with a typed
 * address first and the web search last; ↑ ↓ choose, Enter opens in this tab and ⌘/Ctrl+Enter in a
 * new one, Esc or a click outside closes.
 */
export function mountPalette(
  items: SearchItem[],
  web: WebSearch,
  labels: Record<string, string>,
): void {
  const dialog = document.querySelector<HTMLDialogElement>("dialog.palette");
  const input = dialog?.querySelector<HTMLInputElement>("input");
  const results = dialog?.querySelector<HTMLElement>(".palette-results");
  const field = document.querySelector<HTMLButtonElement>(".search-field");
  if (!dialog || !input || !results || !field) return;
  const list = new ResultList(results, input, web, labels["search.visit"] ?? "");

  // The palette opens empty. It is cleared on opening, not on closing: Chromium sends "close"
  // late when typing follows Esc at once, after the palette is open again, so clearing then would
  // drop the new text. showModal focuses the input, the dialog's first focusable element.
  const open = () => {
    input.value = "";
    list.show([], "");
    dialog.showModal();
  };
  field.addEventListener("click", open);
  document.addEventListener("keydown", (e) => {
    // Opening during the keydown moves the focus to the input before the character is inserted,
    // so the browser types it there (the event is not cancelled).
    if (!dialog.open && startsTyping(e, input)) open();
  });
  input.addEventListener("input", () => {
    list.show(search(items, input.value), input.value.trim());
  });
  input.addEventListener("keydown", (e) => list.onKey(e));
  dialog.addEventListener("click", (e) => {
    if (e.target === dialog) dialog.close(); // the backdrop: the box inside fills the dialog
  });
}

/**
 * Whether a key press is the start of typing a search: a printable character that no shortcut
 * uses (Ctrl/⌘ combinations stay with the browser; AltGr, which reports Ctrl+Alt, still types),
 * not a space (it scrolls), and not inside a field other than the closed palette's own input
 * (WebKit leaves the focus there right after Esc).
 */
function startsTyping(e: KeyboardEvent, paletteInput: HTMLInputElement): boolean {
  if (e.defaultPrevented || e.isComposing || e.metaKey || (e.ctrlKey && !e.altKey)) return false;
  if ([...e.key].length !== 1 || e.key.trim() === "") return false;
  const t = e.target;
  if (t === paletteInput) return true;
  return !(
    t instanceof HTMLElement &&
    (t.isContentEditable || t.closest("input, textarea, select"))
  );
}

/** The palette's results: the rows of each group, the chosen row, and opening it. */
class ResultList {
  private rows: HTMLAnchorElement[] = [];
  private firstMatch: number | undefined; // the index of the best match's row, if any
  private chosen = 0;

  constructor(
    private readonly results: HTMLElement,
    private readonly input: HTMLInputElement,
    private readonly web: WebSearch,
    private readonly visitLabel: string,
  ) {}

  /**
   * Shows the rows in the order the page gives the groups: the typed text as an address if it
   * looks like one, the matches by kind, and the web search for the typed text. The best match is
   * chosen even below the address, so a half-typed host never opens a wrong address; with no
   * match, the first row is.
   */
  show(matches: Match[], query: string): void {
    const address = typedAddress(query);
    this.rows = [];
    this.firstMatch = undefined;
    for (const group of this.results.querySelectorAll<HTMLElement>(".palette-group")) {
      const rows = this.groupRows(group.dataset.kind, matches, query, address);
      group.hidden = rows.length === 0;
      group.querySelector(".palette-rows")?.replaceChildren(...rows);
    }
    this.results.hidden = this.rows.length === 0;
    this.input.setAttribute("aria-expanded", String(!this.results.hidden));
    this.choose(this.firstMatch ?? 0);
  }

  onKey(e: KeyboardEvent): void {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault(); // the caret stays where it is
      this.choose(this.chosen + (e.key === "ArrowDown" ? 1 : -1));
    } else if (e.key === "Enter" && !e.isComposing) {
      const url = this.rows[this.chosen]?.href;
      if (!url) return;
      e.preventDefault();
      if (e.metaKey || e.ctrlKey) window.open(url, "_blank", "noopener");
      else window.location.assign(url);
    }
  }

  private choose(index: number): void {
    if (this.rows.length === 0) {
      this.input.removeAttribute("aria-activedescendant");
      return;
    }
    this.chosen = Math.min(Math.max(index, 0), this.rows.length - 1);
    this.rows.forEach((row, i) => {
      row.setAttribute("aria-selected", String(i === this.chosen));
    });
    const row = this.rows[this.chosen];
    if (!row) return;
    this.input.setAttribute("aria-activedescendant", row.id);
    row.scrollIntoView({ block: "nearest" });
  }

  /** The rows of one group: the typed address, the web search, or the matches of that kind. */
  private groupRows(
    kind: string | undefined,
    matches: Match[],
    query: string,
    address: string | undefined,
  ): HTMLAnchorElement[] {
    switch (kind) {
      case "url":
        return address === undefined ? [] : [this.urlRow(address)];
      case "web":
        return query === "" ? [] : [this.webRow(query)];
      default:
        return matches.filter((m) => m.item.kind === kind).map((m) => this.matchRow(m));
    }
  }

  /** A found item's row: its icon, its name, and its description or address. */
  private matchRow(m: Match): HTMLAnchorElement {
    this.firstMatch ??= this.rows.length;
    const name = text("palette-name", m.item.name, m.field === "name" ? m : undefined);
    const detail = m.field === "address" ? shownAddress(m.item.url) : (m.item.description ?? "");
    const content = [...icon(m.item), name];
    if (detail) content.push(text("palette-detail", detail, m.field === "name" ? undefined : m));
    return this.row(m.item.url, ...content);
  }

  /** The typed address's row: a link glyph, the address it opens, and "Visit URL". */
  private urlRow(address: string): HTMLAnchorElement {
    return this.typedRow(address, [urlIcon()], address, this.visitLabel);
  }

  /** The web search row: the engine's icon, the typed text, and "Search with <engine>". */
  private webRow(query: string): HTMLAnchorElement {
    return this.typedRow(webSearchURL(this.web.url, query), icon(this.web), query, this.web.label);
  }

  /** A row that shows the typed text beside a fixed label; the text gives way to the label. */
  private typedRow(
    url: string,
    rowIcons: Element[],
    typed: string,
    label: string,
  ): HTMLAnchorElement {
    const row = this.row(
      url,
      ...rowIcons,
      text("palette-name", typed),
      text("palette-detail", label),
    );
    row.classList.add("palette-row-typed");
    return row;
  }

  /** A row that opens url, chosen when the pointer moves over it. */
  private row(url: string, ...content: Node[]): HTMLAnchorElement {
    const index = this.rows.length;
    const a = element("a", "palette-row");
    a.id = `search-result-${index}`;
    a.href = url;
    a.tabIndex = -1;
    a.setAttribute("role", "option");
    a.addEventListener("mousemove", () => {
      if (this.chosen !== index) this.choose(index);
    });
    a.append(...content);
    this.rows.push(a);
    return a;
  }
}

/** The link glyph of the typed address's row, from the palette's sprite. */
function urlIcon(): SVGSVGElement {
  const svg = document.createElementNS(SVG_NS, "svg");
  svg.classList.add("palette-icon", "palette-icon-url");
  svg.setAttribute("aria-hidden", "true");
  const use = document.createElementNS(SVG_NS, "use");
  use.setAttribute("href", "#search-url");
  svg.append(use);
  return svg;
}

/**
 * The icon of a row, or the initial on its colour. An icon with a file per theme is two images,
 * of which page.css shows the one of the page's theme, as on the page.
 */
function icon(
  item: Pick<SearchItem, "iconUrl" | "iconDarkUrl" | "initial" | "color">,
): HTMLElement[] {
  if (item.iconUrl && item.iconDarkUrl) {
    return [
      image(item.iconUrl, "palette-icon palette-logo light-only"),
      image(item.iconDarkUrl, "palette-icon palette-logo dark-only"),
    ];
  }
  if (item.iconUrl) return [image(item.iconUrl)];
  const initial = element("span", "palette-icon palette-initial");
  initial.textContent = item.initial;
  initial.style.background = item.color;
  initial.setAttribute("aria-hidden", "true");
  return [initial];
}

function image(url: string, className = "palette-icon palette-logo"): HTMLImageElement {
  const img = element("img", className);
  img.src = url;
  img.alt = "";
  return img;
}

/** A span of text with the matched part, if given, in a <mark>. */
function text(className: string, value: string, hit?: Match): HTMLElement {
  const span = element("span", className);
  if (!hit) {
    span.textContent = value;
    return span;
  }
  const mark = element("mark");
  mark.textContent = value.slice(hit.start, hit.end);
  span.append(value.slice(0, hit.start), mark, value.slice(hit.end));
  return span;
}

function element<K extends keyof HTMLElementTagNameMap>(
  tag: K,
  className?: string,
): HTMLElementTagNameMap[K] {
  const el = document.createElement(tag);
  if (className) el.className = className;
  return el;
}
