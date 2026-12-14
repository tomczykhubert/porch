import { type BarSizes, currentTab, moreNameCut, tabsOnBar } from "./tabs";

/** The tab bar's elements, as the server renders them (templates/page.html), found once. */
interface TabBar {
  bar: HTMLElement; // the nav: the pill and the menu
  pill: HTMLElement; // the tabs on the bar and More
  tabs: HTMLAnchorElement[]; // on the pill, one per tab
  names: HTMLElement[]; // each tab's name on the pill, which may be cut short
  more: HTMLButtonElement;
  moreName: HTMLElement; // where More shows the current tab's name
  moreCount: HTMLElement; // where More shows the number of the other tabs
  menu: HTMLElement;
  menuLinks: HTMLAnchorElement[]; // one per tab, in the same order
  fitted?: { sizes: BarSizes; shown: number }; // the last fit: what was measured, how many fit
}

/**
 * Runs the tab bar (docs/design.md §8): marks the current tab, keeps as many tabs on the bar as
 * fit and the rest in the More menu, and opens and closes that menu (a disclosure: the button
 * shows or hides a list of links).
 */
export function mountTabBar(): void {
  const parts = findParts();
  if (!parts) return;
  fitOnResize(parts);
  // Inter can arrive after the first fit, in the short wait `font-display: optional` allows
  // (page.css), and it changes the tabs' widths. Once fonts start loading, `fonts.ready` settles
  // when they are in, in every engine (WebKit fires no `loadingdone` for a stylesheet's fonts).
  const fitWhenLoaded = () => document.fonts.ready.then(() => fitBar(parts));
  document.fonts.addEventListener("loading", fitWhenLoaded);
  if (document.fonts.status === "loading") fitWhenLoaded();
  wireMenu(parts);
}

function findParts(): TabBar | undefined {
  const bar = document.querySelector<HTMLElement>(".tab-bar");
  const pill = bar?.querySelector<HTMLElement>(".tab-links");
  const more = bar?.querySelector<HTMLButtonElement>(".tab-more");
  const moreName = more?.querySelector<HTMLElement>(".tab-more-current");
  const moreCount = more?.querySelector<HTMLElement>(".tab-more-count");
  const menu = bar?.querySelector<HTMLElement>(".tab-menu");
  if (!bar || !pill || !more || !moreName || !moreCount || !menu) return undefined;
  const tabs = [...pill.querySelectorAll<HTMLAnchorElement>(":scope > a")];
  return {
    bar,
    pill,
    tabs,
    names: tabs.map((a) => a.querySelector<HTMLElement>(".tab-name") ?? a),
    more,
    moreName,
    moreCount,
    menu,
    menuLinks: [...menu.querySelectorAll<HTMLAnchorElement>(":scope > li > a")],
  };
}

/**
 * Fits the bar to the top bar's width when that width changes. The observer's first callback
 * comes after the first layout, before the first paint: measured when this module runs, the tabs
 * may not have their final size yet (in WebKit the stylesheet or the font may not be applied).
 * Fitting changes the bar's width but not the top bar's, so it does not call itself again.
 */
function fitOnResize(parts: TabBar): void {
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
 * Shows as many tabs as fit and the rest in the menu, then shows the current tab. Which tabs fit
 * depends only on the widths (tabsOnBar), so a change of tab needs no new fit.
 */
function fitBar(parts: TabBar): void {
  const { tabs, names, menuLinks } = parts;
  const { sizes, cut } = measure(parts);
  const shown = tabsOnBar(sizes);
  tabs.forEach((a, i) => {
    a.hidden = i >= shown;
    setTitle(a, cut[i] ? (names[i]?.textContent ?? "") : "");
  });
  menuLinks.forEach((a, i) => {
    (a.parentElement as HTMLElement).hidden = i < shown;
  });
  parts.fitted = { sizes, shown };
  showCurrent(parts);
}

/**
 * Marks the current tab, on the bar and in the menu, and sets More: the number of the tabs in the
 * menu, or the current tab's name when that tab is one of them.
 */
function showCurrent(parts: TabBar): void {
  const { tabs, names, more, menuLinks, fitted } = parts;
  if (!fitted) return;
  const { sizes, shown } = fitted;
  const at = currentTab(
    tabs.map((a) => a.hash),
    location.hash,
  );
  tabs.forEach((a, i) => {
    markCurrent(a, i === at);
  });
  menuLinks.forEach((a, i) => {
    markCurrent(a, i === at);
  });
  const currentName = at >= shown ? (names[at]?.textContent ?? "") : "";
  showOnMore(parts, tabs.length - shown, currentName);
  setTitle(more, moreNameCut(sizes, shown, sizes.names[at] ?? 0) ? currentName : "");
  more.hidden = shown === tabs.length;
  if (more.hidden) close(parts);
}

/**
 * Shows every tab and More, and reads in a first layout the tabs' widths and whole names, the
 * room in the pill and More's width with the largest number: with a number, More keeps its own
 * width (page.css), so it is measured in place, after the tabs past the pill's edge. In a second
 * layout it reads More's width around an empty name, with no tab beside it to squeeze it.
 */
function measure(parts: TabBar): { sizes: BarSizes; cut: boolean[] } {
  const { pill, tabs, names, more } = parts;
  for (const a of tabs) a.hidden = false;
  more.hidden = false;
  showOnMore(parts, tabs.length - 1, "");

  const style = getComputedStyle(pill);
  const padding = Number.parseFloat(style.paddingLeft) + Number.parseFloat(style.paddingRight);
  const widths = tabs.map((a) => a.getBoundingClientRect().width);
  const room = pill.getBoundingClientRect().width - padding;
  const moreWidth = more.getBoundingClientRect().width;
  const nameWidths = names.map((name) => name.scrollWidth);
  const cut = names.map((name, i) => (nameWidths[i] ?? 0) > name.clientWidth);

  // With a name, More gives way when the row is full (page.css).
  for (const a of tabs) a.hidden = true;
  more.toggleAttribute("data-current", true);
  const labelFrame = more.getBoundingClientRect().width;
  const sizes = {
    widths,
    names: nameWidths,
    gap: Number.parseFloat(style.columnGap) || 0,
    room,
    moreWidth,
    labelFrame,
    // Room for a name is kept up to 10rem: a long name in the menu would otherwise push several
    // tabs off the bar. More may still show more of it, in room the tabs leave.
    nameCap: 10 * Number.parseFloat(getComputedStyle(document.documentElement).fontSize),
  };
  return { sizes, cut };
}

/**
 * Sets what More shows: the number of the other tabs, or, given a name, the current tab's name in
 * the current tab's look (data-current); page.css shows one of the two.
 */
function showOnMore(parts: TabBar, count: number, name: string): void {
  parts.moreName.textContent = name;
  parts.moreCount.textContent = String(count);
  parts.more.toggleAttribute("data-current", name !== "");
}

function markCurrent(a: HTMLAnchorElement, isCurrent: boolean): void {
  if (isCurrent) a.setAttribute("aria-current", "page");
  else a.removeAttribute("aria-current");
}

function setTitle(e: HTMLElement, title: string): void {
  if (title) e.title = title;
  else e.removeAttribute("title");
}

/**
 * Opens and closes the menu: the button toggles it; Escape closes it and gives the focus back to
 * the button; focus or a press anywhere outside the bar closes it (typing a search moves the focus
 * to the palette). Tab goes from the button through the menu's links, which follow it in the page.
 * A change of tab, from the menu or not, closes the menu and shows the new current tab.
 */
function wireMenu(parts: TabBar): void {
  const { bar, more, menu } = parts;
  more.addEventListener("click", () => {
    if (menu.hidden) open(parts);
    else close(parts);
  });
  // A link in the menu: its navigation moves the focus to the page before the hashchange (a tab's
  // panel cannot take it), so the focus is given back to the button there, as on Escape. The
  // current tab's own link changes nothing and fires no hashchange, so it only closes the menu. A
  // click with a modifier key opens the link elsewhere (a new tab, a window) and changes nothing
  // here, so it is left to the browser.
  let fromMenu = false;
  menu.addEventListener("click", (e) => {
    const link = e.target instanceof Element ? e.target.closest("a") : null;
    if (!link || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return;
    fromMenu = link.hash !== location.hash;
    if (fromMenu) return;
    e.preventDefault();
    close(parts);
    more.focus();
  });
  window.addEventListener("hashchange", () => {
    close(parts);
    showCurrent(parts);
    if (fromMenu) more.focus();
    fromMenu = false;
  });
  document.addEventListener("keydown", (e) => {
    if (e.key !== "Escape" || menu.hidden) return;
    const focusInBar = bar.contains(document.activeElement);
    close(parts);
    if (focusInBar) more.focus();
  });
  for (const type of ["focusin", "pointerdown"]) {
    document.addEventListener(type, (e) => {
      if (!bar.contains(e.target as Node)) close(parts);
    });
  }
}

function open(parts: TabBar): void {
  parts.menu.hidden = false;
  parts.more.setAttribute("aria-expanded", "true");
}

function close(parts: TabBar): void {
  parts.menu.hidden = true;
  parts.more.setAttribute("aria-expanded", "false");
}
