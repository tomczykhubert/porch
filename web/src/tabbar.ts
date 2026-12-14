import { type BarSizes, currentTab, tabsOnBar } from "./tabs";

/** The tab bar's elements, as the server renders them (templates/page.html). */
interface TabBar {
  bar: HTMLElement; // the nav: the pill of tabs and the menu
  strip: HTMLElement; // the pill
  tabs: HTMLAnchorElement[]; // on the pill, one per tab
  more: HTMLButtonElement;
  menu: HTMLElement;
  items: HTMLLIElement[]; // in the menu, one per tab, in the same order
}

/**
 * Runs the tab bar (docs/design.md §8): marks the current tab, keeps as many tabs on the bar as
 * fit and the rest in the More menu, and opens and closes that menu (a disclosure: the button
 * shows or hides a list of links).
 */
export function mountTabBar(): void {
  const bar = document.querySelector<HTMLElement>(".tab-bar");
  const strip = bar?.querySelector<HTMLElement>(".tab-links");
  const more = bar?.querySelector<HTMLButtonElement>(".tab-more");
  const menu = bar?.querySelector<HTMLElement>(".tab-menu");
  if (!bar || !strip || !more || !menu) return;
  const parts: TabBar = {
    bar,
    strip,
    more,
    menu,
    tabs: [...strip.querySelectorAll<HTMLAnchorElement>(":scope > a")],
    items: [...menu.querySelectorAll<HTMLLIElement>(":scope > li")],
  };
  mark(parts);
  refitOnResize(parts);
  // Inter can arrive after the first fit, in the short wait `font-display: optional` allows
  // (page.css), and it changes the tabs' widths. `fonts.ready` would not do: it is already
  // settled when the page's fonts have not started loading yet.
  document.fonts.addEventListener("loadingdone", () => fitBar(parts));
  wireMenu(parts);
}

function current(parts: TabBar): number {
  return currentTab(
    parts.tabs.map((a) => a.hash),
    location.hash,
  );
}

/** Marks the current tab, on the bar and in the menu. */
function mark(parts: TabBar): void {
  const at = current(parts);
  parts.tabs.forEach((a, i) => {
    markLink(a, i === at);
  });
  parts.items.forEach((li, i) => {
    markLink(li.querySelector("a"), i === at);
  });
}

function markLink(a: HTMLAnchorElement | null, isCurrent: boolean): void {
  if (isCurrent) a?.setAttribute("aria-current", "page");
  else a?.removeAttribute("aria-current");
}

/**
 * Fits the bar to the top bar's width when that width changes. The observer's first callback
 * comes after the first layout, before the first paint: measured when this module runs, the tabs
 * may not have their final size yet (in WebKit the stylesheet or the font may not be applied).
 * Fitting changes the bar's width but not the top bar's, so it does not call itself again.
 */
function refitOnResize(parts: TabBar): void {
  const topBar = parts.bar.parentElement;
  if (!topBar) return;
  let width = -1;
  new ResizeObserver(([entry]) => {
    if (!entry || entry.contentRect.width === width) return;
    width = entry.contentRect.width;
    fitBar(parts);
  }).observe(topBar);
}

/**
 * Shows as many tabs as fit, and the rest in the menu. Every tab is shown and measured first, in
 * one layout; a second one only when the current tab goes into the menu, for the width of More
 * with its name.
 */
function fitBar(parts: TabBar): void {
  const { tabs, more, items } = parts;
  const at = current(parts);
  const names = tabs.map((a) => a.querySelector(".tab-name")?.textContent ?? "");
  const currentName = names[at] ?? "";
  const { sizes, cut } = measure(parts, at);
  let shown = tabsOnBar(sizes);
  let moreCut = false;
  if (shown < tabs.length && at >= shown) {
    const label = showOnMore(more, 0, currentName);
    sizes.currentMoreWidth = more.getBoundingClientRect().width;
    moreCut = label.scrollWidth > label.clientWidth || sizes.currentMoreWidth > sizes.room;
    shown = tabsOnBar(sizes);
  }

  tabs.forEach((a, i) => {
    a.hidden = i >= shown;
    setTitle(a, cut[i] ? (names[i] ?? "") : "");
  });
  items.forEach((li, i) => {
    li.hidden = i < shown;
  });
  const named = at >= shown;
  showOnMore(more, tabs.length - shown, named ? currentName : "");
  setTitle(more, named && moreCut ? currentName : "");
  more.hidden = shown === tabs.length;
  delete more.dataset.measuring;
  if (more.hidden) close(parts);
}

/**
 * Shows every tab and More with the largest number, out of the flow, and reads their widths, the
 * room in the pill, and which names are cut short.
 */
function measure(parts: TabBar, at: number): { sizes: BarSizes; cut: boolean[] } {
  const { strip, tabs, more } = parts;
  for (const a of tabs) a.hidden = false;
  more.hidden = false;
  more.dataset.measuring = "";
  showOnMore(more, tabs.length - 1, "");

  const style = getComputedStyle(strip);
  const padding = Number.parseFloat(style.paddingLeft) + Number.parseFloat(style.paddingRight);
  const moreWidth = more.getBoundingClientRect().width;
  const sizes = {
    widths: tabs.map((a) => a.getBoundingClientRect().width),
    gap: Number.parseFloat(style.columnGap) || 0,
    room: strip.getBoundingClientRect().width - padding,
    moreWidth,
    currentMoreWidth: moreWidth, // until More is measured with the name, if it needs it
    current: at,
  };
  const cut = tabs.map((a) => {
    const name = a.querySelector(".tab-name");
    return !!name && name.scrollWidth > name.clientWidth;
  });
  return { sizes, cut };
}

/**
 * Sets what More shows: the number of the other tabs, or, given a name, the current tab's name in
 * the current tab's look (data-current). Returns the element holding the name.
 */
function showOnMore(more: HTMLButtonElement, count: number, name: string): HTMLElement {
  const label = more.querySelector<HTMLElement>(".tab-more-current") as HTMLElement;
  label.textContent = name;
  const number = more.querySelector(".tab-more-count");
  if (number) number.textContent = name ? "" : String(count);
  more.toggleAttribute("data-current", name !== "");
  return label;
}

function setTitle(e: HTMLElement, title: string): void {
  if (title) e.title = title;
  else e.removeAttribute("title");
}

/**
 * Opens and closes the menu: the button toggles it; Escape closes it and gives the focus back to
 * the button; focus or a press anywhere outside the bar closes it (typing a search moves the focus
 * to the palette). Tab goes from the button through the menu's links, which follow it in the page.
 * A change of tab, from the menu or not, marks and fits the bar again and closes the menu.
 */
function wireMenu(parts: TabBar): void {
  const { bar, more, menu } = parts;
  more.addEventListener("click", () => {
    if (menu.hidden) open(parts);
    else close(parts);
  });
  // A link in the menu: its navigation moves the focus to the page (a tab's panel cannot take
  // it), so once the tab has changed the focus goes back to the button, as on Escape. The current
  // tab's own link changes nothing, so it only closes the menu.
  let fromMenu = false;
  menu.addEventListener("click", (e) => {
    const link = e.target instanceof Element ? e.target.closest("a") : null;
    if (!link) return;
    fromMenu = link.hash !== location.hash;
    if (fromMenu) return;
    e.preventDefault();
    close(parts);
    more.focus();
  });
  window.addEventListener("hashchange", () => {
    mark(parts);
    close(parts);
    fitBar(parts);
    if (fromMenu) (more.hidden ? parts.tabs[current(parts)] : more)?.focus();
    fromMenu = false;
  });
  document.addEventListener("keydown", (e) => {
    if (e.key !== "Escape" || menu.hidden) return;
    const focusInBar = bar.contains(document.activeElement);
    close(parts);
    if (focusInBar) more.focus();
  });
  document.addEventListener("focusin", (e) => {
    if (!bar.contains(e.target as Node)) close(parts);
  });
  document.addEventListener("pointerdown", (e) => {
    if (!bar.contains(e.target as Node)) close(parts);
  });
}

function open(parts: TabBar): void {
  parts.menu.hidden = false;
  parts.more.setAttribute("aria-expanded", "true");
}

function close(parts: TabBar): void {
  parts.menu.hidden = true;
  parts.more.setAttribute("aria-expanded", "false");
}
