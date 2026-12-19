import type { SearchItem, WebSearch } from "./generated/api";
import {
  bestMatch,
  type Match,
  pastedQuery,
  search,
  shownAddress,
  typedAddress,
  webSearchURL,
} from "./search";

const SVG_NS = "http://www.w3.org/2000/svg";

/**
 * Wires the search field and the palette (docs/development/decisions/search.md): a click on the
 * field, or typing or pasting anywhere on the page, opens the palette.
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
  const list = new ResultList(results, input, web, labels["search.visit"] ?? "", () =>
    dialog.close(),
  );

  // Cleared on opening, not on closing: Chromium sends "close" late when typing follows Esc at
  // once, after the palette is open again, so clearing then would drop the new text. showModal
  // focuses the input, the dialog's first focusable element.
  const open = () => {
    input.value = "";
    list.show([], "");
    dialog.showModal();
  };
  const showResults = () => list.show(search(items, input.value), input.value.trim());
  field.addEventListener("click", open);
  document.addEventListener("keydown", (e) => {
    // Opening during the keydown moves the focus to the input before the character is inserted,
    // so the browser types it there (the event is not cancelled).
    if (!dialog.open && startsTyping(e, input)) open();
  });
  document.addEventListener("paste", (e) => {
    if (dialog.open || !outsideField(e.target, input)) return;
    const query = pastedQuery(e.clipboardData?.getData("text/plain") ?? "");
    if (query === "") return;
    e.preventDefault();
    open();
    input.value = query; // the cursor goes to the end
    showResults();
  });
  input.addEventListener("input", showResults);
  input.addEventListener("keydown", (e) => list.onKey(e));
  dialog.addEventListener("click", (e) => {
    if (e.target === dialog) dialog.close(); // the backdrop: the box inside fills the dialog
  });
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

/** The palette's results: the rows of each group, the chosen row, and opening it. */
class ResultList {
  private rows: HTMLAnchorElement[] = [];
  private firstMatch: number | undefined; // the index of the best match's row, if any
  private chosen = 0;
  private best: Match | undefined; // the match Enter takes, whichever group it is in

  constructor(
    private readonly results: HTMLElement,
    private readonly input: HTMLInputElement,
    private readonly web: WebSearch,
    private readonly visitLabel: string,
    private readonly close: () => void,
  ) {}

  /**
   * The groups keep the page's order. The best match (`bestMatch`) is chosen even below another
   * group or the typed address, so a half-typed host never opens a wrong address; with no match,
   * the first row is.
   */
  show(matches: Match[], query: string): void {
    const address = typedAddress(query);
    this.rows = [];
    this.firstMatch = undefined;
    const groups = [...this.results.querySelectorAll<HTMLElement>(".palette-group")];
    this.best = bestMatch(
      matches,
      groups.map((g) => g.dataset.kind ?? ""),
    );
    for (const group of groups) {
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
      const row = this.rows[this.chosen];
      if (!row) return;
      e.preventDefault();
      if (e.metaKey || e.ctrlKey) window.open(row.href, "_blank", "noopener");
      else this.open(row);
    }
  }

  /** Opens a row in this tab; a tab is shown as a click on it does, and the palette gives way. */
  private open(row: HTMLAnchorElement): void {
    window.location.assign(row.href);
    if (row.dataset.kind === "tab") this.close();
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

  private matchRow(m: Match): HTMLAnchorElement {
    if (m === this.best) this.firstMatch = this.rows.length;
    const name = text("palette-name", m.item.name, m.field === "name" ? m : undefined);
    if (m.item.kind === "tab") return this.tabRow(m.item.url, name);
    const detail = m.field === "address" ? shownAddress(m.item.url) : (m.item.description ?? "");
    const content = [...icon(m.item), name];
    if (detail) content.push(text("palette-detail", detail, m.field === "name" ? undefined : m));
    return this.row(m.item.url, ...content);
  }

  private tabRow(url: string, name: HTMLElement): HTMLAnchorElement {
    const row = this.row(url, glyph("search-tab"), name);
    row.dataset.kind = "tab";
    // The link itself switches the tab; a click that opens it elsewhere keeps the palette.
    row.addEventListener("click", (e) => {
      if (!(e.metaKey || e.ctrlKey || e.shiftKey || e.altKey)) this.close();
    });
    return row;
  }

  private urlRow(address: string): HTMLAnchorElement {
    return this.typedRow(address, [glyph("search-url")], address, this.visitLabel);
  }

  private webRow(query: string): HTMLAnchorElement {
    return this.typedRow(webSearchURL(this.web.url, query), icon(this.web), query, this.web.label);
  }

  /** The typed text beside a fixed label; the text gives way to the label. */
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

/** An icon with a file per theme is two images; page.css shows the one of the page's theme. */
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

/** The matched part, if given, goes in a <mark>. */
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
