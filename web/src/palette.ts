import type { SearchItem } from "./generated/api";
import { type Match, search, shownAddress } from "./search";

/**
 * Wires the search field and the palette (docs/design.md §6): a click on the field, or typing
 * anywhere on the page, opens the palette; the results follow the input; ↑ ↓ choose, Enter opens
 * in this tab and ⌘/Ctrl+Enter in a new one, Esc or a click outside closes.
 */
export function mountPalette(items: SearchItem[]): void {
  const dialog = document.querySelector<HTMLDialogElement>("dialog.palette");
  const input = dialog?.querySelector<HTMLInputElement>("input");
  const results = dialog?.querySelector<HTMLElement>(".palette-results");
  const field = document.querySelector<HTMLButtonElement>(".search-field");
  if (!dialog || !input || !results || !field) return;
  const list = new ResultList(results, input);

  // showModal focuses the input, the dialog's first focusable element.
  field.addEventListener("click", () => dialog.showModal());
  document.addEventListener("keydown", (e) => {
    // Opening during the keydown moves the focus to the input before the character is inserted,
    // so the browser types it there (the event is not cancelled).
    if (!dialog.open && startsTyping(e)) dialog.showModal();
  });
  input.addEventListener("input", () => list.show(search(items, input.value)));
  input.addEventListener("keydown", (e) => list.onKey(e));
  dialog.addEventListener("click", (e) => {
    if (e.target === dialog) dialog.close(); // the backdrop: the box inside fills the dialog
  });
  dialog.addEventListener("close", () => {
    input.value = "";
    list.show([]);
  });
}

/**
 * Whether a key press is the start of typing a search: a printable character that no shortcut
 * uses (Ctrl/⌘ combinations stay with the browser; AltGr, which reports Ctrl+Alt, still types),
 * not a space (it scrolls), and not inside a field.
 */
function startsTyping(e: KeyboardEvent): boolean {
  if (e.defaultPrevented || e.isComposing || e.metaKey || (e.ctrlKey && !e.altKey)) return false;
  if ([...e.key].length !== 1 || e.key.trim() === "") return false;
  const t = e.target;
  return !(
    t instanceof HTMLElement &&
    (t.isContentEditable || t.closest("input, textarea, select"))
  );
}

/** The palette's results: the rows of each group, the chosen row, and opening it. */
class ResultList {
  private matches: Match[] = [];
  private rows: HTMLAnchorElement[] = [];
  private chosen = 0;

  constructor(
    private readonly results: HTMLElement,
    private readonly input: HTMLInputElement,
  ) {}

  /** Shows the matches, grouped by kind in the order the page gives the groups. */
  show(matches: Match[]): void {
    this.rows = [];
    this.matches = [];
    for (const group of this.results.querySelectorAll<HTMLElement>(".palette-group")) {
      const inGroup = matches.filter((m) => m.item.kind === group.dataset.kind);
      group.hidden = inGroup.length === 0;
      group.querySelector(".palette-rows")?.replaceChildren(...inGroup.map((m) => this.row(m)));
      this.matches.push(...inGroup);
    }
    this.results.hidden = this.rows.length === 0;
    this.input.setAttribute("aria-expanded", String(!this.results.hidden));
    this.choose(0);
  }

  onKey(e: KeyboardEvent): void {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault(); // the caret stays where it is
      this.choose(this.chosen + (e.key === "ArrowDown" ? 1 : -1));
    } else if (e.key === "Enter" && !e.isComposing) {
      const url = this.matches[this.chosen]?.item.url;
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

  /** A row: the icon (or the initial on the item's colour), the name, and the description or address. */
  private row(m: Match): HTMLAnchorElement {
    const index = this.rows.length;
    const a = element("a", "palette-row");
    a.id = `search-result-${index}`;
    a.href = m.item.url;
    a.tabIndex = -1;
    a.setAttribute("role", "option");
    a.addEventListener("mousemove", () => {
      if (this.chosen !== index) this.choose(index);
    });
    a.append(icon(m.item), text("palette-name", m.item.name, m.field === "name" ? m : undefined));
    const detail = m.field === "address" ? shownAddress(m.item.url) : (m.item.description ?? "");
    if (detail) {
      a.append(text("palette-detail", detail, m.field === "name" ? undefined : m));
    }
    this.rows.push(a);
    return a;
  }
}

function icon(item: SearchItem): HTMLElement {
  if (item.iconUrl) {
    const img = element("img", "palette-icon");
    img.src = item.iconUrl;
    img.alt = "";
    return img;
  }
  const initial = element("span", "palette-icon");
  initial.textContent = item.initial;
  initial.style.background = item.color;
  initial.setAttribute("aria-hidden", "true");
  return initial;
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
