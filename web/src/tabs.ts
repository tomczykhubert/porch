/**
 * Which tab link is current: the one whose fragment is in the URL, else the first. The tabs
 * themselves switch in CSS (page.css); this only marks the link, which CSS cannot know.
 */
export function currentTab(linkHashes: string[], urlHash: string): number {
  return Math.max(linkHashes.indexOf(urlHash), 0);
}

/**
 * Where to scroll a bar so a tab is fully visible: the bar's new scrollLeft. The bar's visible
 * edges and the tab's are in the same coordinates (the page's). A tab wider than the bar is
 * shown from its start.
 */
export function scrollToShow(
  scrollLeft: number,
  bar: { left: number; right: number },
  tab: { left: number; right: number },
): number {
  if (tab.left < bar.left) return scrollLeft - (bar.left - tab.left);
  if (tab.right > bar.right) {
    return scrollLeft + Math.min(tab.right - bar.right, tab.left - bar.left);
  }
  return scrollLeft;
}

/**
 * Marks the current tab link with aria-current, now and whenever the URL fragment changes, and
 * scrolls the tab bar (not the page) so the current tab is visible in it.
 */
export function markCurrentTab(): void {
  const update = () => {
    const links = [...document.querySelectorAll<HTMLAnchorElement>(".tab-links a")];
    const current = currentTab(
      links.map((a) => a.hash),
      location.hash,
    );
    links.forEach((a, i) => {
      if (i === current) a.setAttribute("aria-current", "page");
      else a.removeAttribute("aria-current");
    });
    showCurrentTab(links[current]);
  };
  update();
  window.addEventListener("hashchange", update);
}

function showCurrentTab(link: HTMLAnchorElement | undefined): void {
  const bar = link?.parentElement;
  if (!link || !bar) return;
  // Inside the bar's padding, so the tab does not end flush with the pill's edge.
  const box = bar.getBoundingClientRect();
  const padding = parseFloat(getComputedStyle(bar).paddingLeft);
  const visible = { left: box.left + padding, right: box.right - padding };
  bar.scrollLeft = scrollToShow(bar.scrollLeft, visible, link.getBoundingClientRect());
}
