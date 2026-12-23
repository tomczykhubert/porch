import { element, icon } from "./elements";
import type { SearchItem, WebSearch } from "./generated/api";
import { menus } from "./menu";
import { appsOn, type PreviewText, previewText, REST_MS, type Subject, tabIcons } from "./preview";
import { standIns } from "./standin";
import { REFRESH_MS } from "./widgetstate";

// The palette's preview pane (docs/development/decisions/search.md): the chosen row, beside the
// results on a wide window. An app's status and figures are copies of its tile's, which status.ts
// and widgets.ts keep current; an app off the page has a stand-in of its tile (standin.ts). Below
// them, on a window tall enough, the rest of its widget's menu (menu.ts).

/** Where page.css shows the pane. Elsewhere it is not filled at all. */
const WIDE = "(min-width: 53.125em) and (min-height: 36.5em)";
/** Where page.css shows the rest of a widget's menu in the pane. Elsewhere it is not asked for. */
const TALL = "(min-width: 53.125em) and (min-height: 46.75em)";
/** Two rows of icons at the pane's width. */
const TAB_ICON_CELLS = 18;

/** The chosen row, and what it stands for. */
export interface Chosen {
  subject: Subject;
  row: HTMLAnchorElement;
}

export interface PreviewPane {
  show(chosen: Chosen | undefined): void;
  shown(): boolean;
}

/** showTab closes the palette after a click on a tab's "Show", unless that opens it elsewhere. */
export function mountPreview(
  pane: HTMLElement,
  items: SearchItem[],
  web: WebSearch,
  labels: Record<string, string>,
  showTab: (e: MouseEvent) => void,
): PreviewPane {
  const wide = matchMedia(WIDE);
  const tall = matchMedia(TALL);
  const visitLabel = labels["search.visit"] ?? "";
  const standIn = standIns(labels);
  const menu = menus();
  const ask = (item: SearchItem, always: boolean) => {
    if (item.offPage) standIn.ask(item, always);
    if (tall.matches) menu.ask(item, always);
  };
  let last: Chosen | undefined;
  let tile: Element | undefined;
  let resting: ReturnType<typeof setTimeout> | undefined;
  // The copies follow the tile itself, not the scripts that change it, so they match it whichever
  // answer comes first, the status or the figures.
  const follow = new MutationObserver(() => tile && mirror(pane, tile));
  const show = (chosen: Chosen | undefined) => {
    last = chosen;
    clearTimeout(resting);
    follow.disconnect();
    pane.hidden = !(chosen && wide.matches);
    if (!chosen || pane.hidden) return;
    fill(pane, chosen, previewText(chosen.subject, items, web, visitLabel), items);
    const item = chosen.subject.kind === "item" ? chosen.subject.item : undefined;
    const list = item && tall.matches ? menu.listOf(item) : undefined;
    const title = slot(pane, ".preview-menu-title");
    slot(pane, ".preview-menu").replaceChildren(title, ...(list ? [list] : []));
    tile = item && (item.offPage ? standIn.tileOf(item) : tileOf(item));
    if (!item || !tile) return;
    // Once the pane rests on it: an arrow held down through apps asks for none of them.
    if (item.offPage || list) resting = setTimeout(() => ask(item, false), REST_MS);
    mirror(pane, tile);
    follow.observe(tile, { subtree: true, childList: true, attributes: true });
  };
  // Every opening shows its row: a closed palette neither refills the pane nor asks for figures.
  const again = () => {
    if (pane.closest("dialog")?.open) show(last);
  };
  wide.addEventListener("change", again);
  tall.addEventListener("change", again);
  watchChosenApp(pane, () => last, ask);
  if (/Mac|iPhone|iPad/.test(navigator.platform)) {
    slot(pane, ".preview-new-tab kbd").textContent = "⌘↵";
  }
  slot(pane, ".preview-open").addEventListener("click", (e) => {
    if (pane.dataset.kind === "tab") showTab(e);
  });
  for (const a of pane.querySelectorAll("a")) {
    a.addEventListener("mousedown", (e) => e.preventDefault()); // the typing stays in the input
  }
  return { show, shown: () => !pane.hidden };
}

/**
 * While the pane shows an app off the page, or a widget's further figures, they are asked for again
 * as a tile's figures are: every REFRESH_MS, and when the page is seen again (pageshow for the
 * back-forward cache).
 */
function watchChosenApp(
  pane: HTMLElement,
  chosen: () => Chosen | undefined,
  ask: (item: SearchItem, always: boolean) => void,
) {
  const again = () => {
    const subject = chosen()?.subject;
    // The palette keeps its last row when it closes.
    const open = !pane.hidden && pane.closest("dialog")?.open;
    if (subject?.kind === "item" && open) ask(subject.item, true);
  };
  setInterval(() => {
    if (!document.hidden) again();
  }, REFRESH_MS);
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible") again();
  });
  window.addEventListener("pageshow", (event) => {
    if (event.persisted) again();
  });
}

/** The text, the row's own icon drawn larger, and the body of the kinds that are not tiles. */
function fill(pane: HTMLElement, chosen: Chosen, text: PreviewText, items: SearchItem[]): void {
  pane.dataset.kind = text.kind;
  pane.classList.remove("tile-warn");
  slot(pane, ".preview-name").textContent = text.name;
  slot(pane, ".preview-description").textContent = text.description;
  slot(pane, ".preview-place").textContent = text.place;
  slot(pane, ".preview-address").textContent = text.address;
  const icons = [...chosen.row.querySelectorAll(".palette-icon")].map((i) => i.cloneNode(true));
  slot(pane, ".preview-icon").replaceChildren(...icons);
  slot(pane, ".preview-status").replaceChildren();
  slot(pane, ".preview-body").replaceChildren(...content(chosen.subject, items));
  for (const a of pane.querySelectorAll("a")) {
    if (chosen.row.hasAttribute("href")) a.href = chosen.row.href;
    else a.removeAttribute("href"); // "" would reload the page
  }
}

/** Throws when the page's markup lacks the slot, so a template and this file never drift apart. */
function slot(pane: HTMLElement, selector: string): HTMLElement {
  const el = pane.querySelector<HTMLElement>(selector);
  if (!el) throw new Error(`porch: the preview pane has no ${selector}`);
  return el;
}

/** A tab's apps, or the whole address to visit. */
function content(subject: Subject, items: SearchItem[]): Node[] {
  if (subject.kind === "url") return [element("span", "preview-full-address", subject.address)];
  if (subject.kind !== "item" || subject.item.kind !== "tab") return [];
  const { shown, more } = tabIcons(appsOn(subject.item, items), TAB_ICON_CELLS);
  const grid = element("span", "preview-tab-icons");
  grid.append(...shown.flatMap((app) => icon(app)));
  if (more) grid.append(element("span", "preview-more", `+${more}`));
  return [grid];
}

/**
 * The tile an app's item stands for; a shortcut has none. A plain tile is not taken for a widget
 * tile of the same address, whose warning is its own.
 */
function tileOf(item: SearchItem): Element | undefined {
  const tile = item.widgetKey
    ? document.querySelector(`[data-widget-key="${item.widgetKey}"]`)?.closest(".tile")
    : item.statusKey
      ? document.querySelector(`.tile:not(.tile-widget) > [data-status-key="${item.statusKey}"]`)
          ?.parentElement
      : undefined;
  return tile ?? undefined;
}

/** Copies the tile's status and figures, without the keys status.ts and widgets.ts look for. */
function mirror(pane: HTMLElement, tile: Element): void {
  const warn = tile.classList.contains("tile-warn");
  pane.classList.toggle("tile-warn", warn);
  const status = tile.querySelector(".tile-status");
  // A widget tile without a status has only its warning glyph, shown while it warns.
  const shown = status && (warn || !status.classList.contains("tile-flag"));
  slot(pane, ".preview-status").replaceChildren(...(shown ? [copyStatus(status)] : []));
  const widget = tile.querySelector(".widget");
  slot(pane, ".preview-body").replaceChildren(...(widget ? [copy(widget, "data-widget-key")] : []));
}

/** The status with its words in sight. The warning glyph alone has them only in its tooltip. */
function copyStatus(status: Element): Element {
  const c = copy(status, "data-status-key");
  c.removeAttribute("aria-hidden");
  if (!c.querySelector(".tile-status-text")) {
    c.append(element("span", "tile-status-text", status.getAttribute("title") ?? ""));
  }
  return c;
}

function copy(el: Element, key: string): Element {
  const c = el.cloneNode(true) as Element;
  c.removeAttribute(key);
  return c;
}
