import { type BarSizes, currentTab, moreNameCut, tabsOnBar } from "./tabs";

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

/** The tab bar (docs/development/decisions/ui.md#the-top-bar). */
export function mountTabBar(): void {
  const parts = findParts();
  if (!parts) return;
  // Linux WebKit can hold back the observer's first callback while a web font loads, so fit now
  // too; if the stylesheet has yet to apply, that first callback fits again.
  fitBar(parts);
  fitOnResize(parts);
  // Inter can arrive after the first fit and change the tabs' widths. WebKit fires no
  // `loadingdone` for a stylesheet's fonts, but `fonts.ready` settles once they are in.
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
 * When this module runs, the tabs may not have their final size (in WebKit the stylesheet or font
 * may not apply yet); the observer's first callback comes after the first layout, when they have
 * it. A fit changes the bar's width but not the top bar's, so it does not call itself again.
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

/** Which tabs fit depends only on the widths, so a change of tab needs no new fit. */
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
 * With a number, More keeps its own width, so it is measured in place after every tab. With a name
 * it gives way to the tabs, so its frame is measured with the tabs hidden.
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
    // A longer name would push several tabs off the bar. More may still show it in room left over.
    nameCap: 10 * Number.parseFloat(getComputedStyle(document.documentElement).fontSize),
  };
  return { sizes, cut };
}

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

function wireMenu(parts: TabBar): void {
  const { bar, more, menu } = parts;
  more.addEventListener("click", () => {
    if (menu.hidden) open(parts);
    else close(parts);
  });
  // A link in the menu moves the focus to the page, so the hashchange gives it back to More. The
  // current tab's link fires no hashchange; a click with a modifier key opens the link elsewhere.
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
