import { type AppSection, appSections, browseMatches, groupNames, sectionPlace } from "./browse";
import { element, icon } from "./elements";
import type { SearchItem, WebSearch } from "./generated/api";
import { type Chip, chipMatches, groupChips, stepChip } from "./groupfilter";
import { REST_MS, type Subject, towardsPane } from "./preview";
import { mountPreview, type PreviewPane } from "./previewpane";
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

/** What other parts of the page open the palette for. */
export interface Palette {
  /** Opens the palette on the apps off the page, Other pressed: the Other apps entry's "+N". */
  showHiddenApps(): void;
}

/**
 * Wires the search field and the palette (docs/development/decisions/search.md): a click on the
 * field, "/" or the All apps button opens it listing every app (browse mode), and typing or
 * pasting anywhere on the page opens it searching. Each of those openings shows every group.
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
  const field = document.querySelector<HTMLButtonElement>(".search-field");
  if (!dialog || !input || !results || !pane || !field) return { showHiddenApps: () => {} };
  const visitLabel = labels["search.visit"] ?? "";
  const close = () => dialog.close();
  const preview = mountPreview(pane, items, web, labels, (e) => {
    if (!opensElsewhere(e)) close();
  });
  const unnamed = results.querySelector<HTMLElement>(".palette-apps")?.dataset.label ?? "";
  const groups = groupNames(items, unnamed);
  const list = new ResultList(results, input, web, visitLabel, close, preview, groups, unnamed);
  const browse = browseMatches(items);
  const { chips, other } = paletteChips(dialog, items, groups, unnamed);
  const filter = mountFilter(dialog, input, chips, () => showResults());
  const allApps = document.querySelector<HTMLButtonElement>(".all-apps");

  // Cleared on opening, not on closing: Chromium sends "close" late when typing follows Esc at
  // once, after the palette is open again, so clearing then would drop the new text. showModal
  // focuses the input, the dialog's first focusable element, which reads the chip pressed before.
  // `chip` is its index, All's by default.
  const open = (browsing: boolean, chip = 0) => {
    input.value = "";
    filter.reset(chip);
    dialog.showModal();
    filter.showPressed(); // the row scrolls only once it shows
    if (browsing) showResults();
    else list.show([], ""); // the character that opened it follows at once
  };
  const showResults = () => {
    const query = input.value.trim();
    filter.showHint(query === "");
    const matches = query === "" ? browse : search(items, input.value);
    list.show(chipMatches(matches, filter.chip()), query);
  };
  field.addEventListener("click", () => open(true));
  allApps?.addEventListener("click", () => open(true)); // the server renders it only with apps
  document.addEventListener("keydown", (e) => {
    if (dialog.open || !startsTyping(e, input)) return;
    if (e.key === "/") {
      e.preventDefault(); // it opens the palette; it is not typed, and holding it opens it once
      if (!e.repeat) open(true);
      return;
    }
    // Opening during the keydown moves the focus to the input before the character is inserted,
    // so the browser types it there (the event is not cancelled).
    open(false);
  });
  document.addEventListener("paste", (e) => {
    if (dialog.open || !outsideField(e.target, input)) return;
    const query = pastedQuery(e.clipboardData?.getData("text/plain") ?? "");
    if (query === "") return;
    e.preventDefault();
    open(false);
    input.value = query; // the cursor goes to the end
    showResults();
  });
  input.addEventListener("input", showResults);
  // WebKit leaves the focus in the closed palette's input right after Esc.
  input.addEventListener("keydown", (e) => {
    if (dialog.open) list.onKey(e);
  });
  dialog.addEventListener("click", (e) => {
    if (e.target === dialog) dialog.close(); // the backdrop: the box inside fills the dialog
  });
  return { showHiddenApps: () => open(true, other) };
}

/**
 * The group filter's chips, with Other last when an app is off the page. `other` is the index of
 * the chip "+N" presses: Other's, or All's without it.
 */
function paletteChips(
  dialog: HTMLDialogElement,
  items: SearchItem[],
  groups: string[],
  unnamed: string,
): { chips: Chip[]; other: number } {
  const all = dialog.querySelector(".palette-chip")?.textContent ?? "";
  const word = dialog.querySelector<HTMLElement>(".palette-chips")?.dataset.other;
  const offPage = items.some((item) => item.offPage);
  const chips = groupChips(all, groups, unnamed, offPage ? word : undefined);
  return { chips, other: offPage ? chips.length - 1 : 0 };
}

/** The group filter as the palette uses it: the pressed chip, and what an opening resets. */
interface Filter {
  chip(): Chip;
  /** Presses chip `index`, All by default, silently but described, and shows the hint. */
  reset(index?: number): void;
  /** Scrolls the pressed chip into view, once the palette shows. */
  showPressed(): void;
  showHint(shown: boolean): void;
}

/**
 * The chips under the input (docs/development/decisions/search.md): Tab and Shift+Tab in the
 * input, or a click, press one, and the live region announces it once. A group other than All
 * also describes the input, so an opening on it says so. With one group there is no group to
 * choose, so the row stays hidden and Tab does what it does.
 */
function mountFilter(
  dialog: HTMLDialogElement,
  input: HTMLInputElement,
  chips: Chip[],
  changed: () => void,
): Filter {
  const row = dialog.querySelector<HTMLElement>(".palette-filter");
  const hint = row?.querySelector<HTMLElement>(".palette-hint");
  const live = dialog.querySelector<HTMLElement>(".palette-announce");
  const described = dialog.querySelector<HTMLElement>("#search-chosen");
  const everything = chips[0] ?? { label: "", keeps: () => true };
  if (!row || !hint || !live || !described || chips.length < 3) {
    return { chip: () => everything, reset() {}, showPressed() {}, showHint() {} };
  }
  let pressed = 0;
  const words = (index: number) => {
    const label = chips[index]?.label ?? "";
    // A function, so a "$" in the group's name is not a replacement pattern.
    return index === 0
      ? (live.dataset.all ?? "")
      : (live.dataset.words ?? "").replace("{group}", () => label);
  };
  const press = (index: number) => {
    pressed = index;
    pressChip(buttons, index);
    described.textContent = index === 0 ? "" : words(index);
  };
  const choose = (index: number) => {
    if (index === pressed) return;
    press(index);
    live.textContent = words(index);
    changed();
  };
  const buttons = chipButtons(row, chips, choose);
  // The hint shows only where the pointer is fine (page.css), so it describes the input only there.
  const fine = matchMedia("(pointer: fine)").matches;
  input.setAttribute("aria-describedby", fine ? `${described.id} ${hint.id}` : described.id);
  input.addEventListener("keydown", (e) => {
    if (!dialog.open || e.key !== "Tab" || e.isComposing || e.altKey || e.ctrlKey || e.metaKey) {
      return;
    }
    e.preventDefault(); // the input stays the dialog's only focus stop
    choose(stepChip(pressed, e.shiftKey ? -1 : 1, chips.length));
  });
  row.hidden = false;
  return {
    chip: () => chips[pressed] ?? everything,
    reset(index = 0) {
      press(index);
      live.textContent = ""; // so the next choice is a change, even of the same words
      hint.hidden = false;
    },
    showPressed: () => scrollToChip(buttons, pressed),
    showHint: (shown) => {
      hint.hidden = !shown;
    },
  };
}

/** A button per chip: the template's All, and a copy of it for each group after it. */
function chipButtons(
  row: HTMLElement,
  chips: Chip[],
  choose: (index: number) => void,
): HTMLButtonElement[] {
  const first = row.querySelector<HTMLButtonElement>(".palette-chip");
  if (!first) return [];
  const buttons = chips.map((chip, i) => {
    const button = i === 0 ? first : (first.cloneNode() as HTMLButtonElement);
    button.textContent = chip.label;
    button.addEventListener("mousedown", (e) => e.preventDefault()); // the focus stays in the input
    button.addEventListener("click", () => choose(i));
    return button;
  });
  first.after(...buttons.slice(1));
  return buttons;
}

/** Shows which chip is pressed, scrolled into view where the row scrolls. */
function pressChip(buttons: HTMLButtonElement[], index: number): void {
  buttons.forEach((b, i) => {
    b.setAttribute("aria-pressed", String(i === index));
  });
  scrollToChip(buttons, index);
}

/** Scrolls the chip into view where the row scrolls; All, back to the row's start. */
function scrollToChip(buttons: HTMLButtonElement[], index: number): void {
  const button = buttons[index];
  if (index === 0) button?.parentElement?.scrollTo({ left: 0 });
  else button?.scrollIntoView({ block: "nearest", inline: "nearest" });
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

/** The palette's results: the rows of each group, the chosen row, and opening it. */
class ResultList {
  private rows: HTMLAnchorElement[] = [];
  private subjects: Subject[] = []; // what each row stands for, for the preview pane
  private firstMatch: number | undefined; // the index of the best match's row, if any
  private chosen = 0;
  private best: Match | undefined; // the match Enter takes, whichever group it is in
  private pointer: { x: number; y: number } | undefined; // where it was last seen over these rows
  private resting: ReturnType<typeof setTimeout> | undefined; // chooses the row under the pointer

  constructor(
    private readonly results: HTMLElement,
    private readonly input: HTMLInputElement,
    private readonly web: WebSearch,
    private readonly visitLabel: string,
    private readonly close: () => void,
    private readonly preview: PreviewPane,
    private readonly groups: string[], // the apps' groups, in the page's order
    private readonly unnamed: string, // the heading of the apps that are in no group
  ) {}

  /**
   * The sections keep the page's order, the apps' groups being the config's. The best match
   * (`bestMatch`) is chosen even below another section or the typed address, so a half-typed host
   * never opens a wrong address; with no match, the first row is.
   */
  show(matches: Match[], query: string): void {
    const address = typedAddress(query);
    this.rows = [];
    this.subjects = [];
    this.firstMatch = undefined;
    // Where the pointer was over the old rows says nothing about its way over the new ones.
    this.pointer = undefined;
    clearTimeout(this.resting);
    this.best = bestMatch(matches, sectionPlace(this.groups, this.unnamed));
    for (const part of this.results.children as HTMLCollectionOf<HTMLElement>) {
      if (part.classList.contains("palette-apps")) {
        const sections = appSections(matches, this.groups, this.unnamed);
        part.replaceChildren(...sections.map((s, i) => this.appGroup(s, i)));
        continue;
      }
      const rows = this.groupRows(part.dataset.kind, matches, query, address);
      part.hidden = rows.length === 0;
      part.querySelector(".palette-rows")?.replaceChildren(...rows);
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
    if (row.dataset.kind === "tab") this.close();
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
      if (!opensElsewhere(e)) this.close();
    });
    return row;
  }

  private urlRow(address: string): HTMLAnchorElement {
    const subject: Subject = { kind: "url", address };
    return this.typedRow(address, subject, [glyph("search-url")], address, this.visitLabel);
  }

  private webRow(query: string): HTMLAnchorElement {
    const url = webSearchURL(this.web.url, query);
    return this.typedRow(url, { kind: "web", query }, icon(this.web), query, this.web.label);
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
