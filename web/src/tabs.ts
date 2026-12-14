/**
 * Which tab link is current: the one whose fragment is in the URL, else the first. The tabs
 * themselves switch in CSS (page.css); this only marks the link, which CSS cannot know. CSS
 * compares the decoded id, so fragments are compared decoded too: a URL may spell the same name
 * with other percent-encoding case or a written-out letter. A fragment that does not decode
 * compares as written.
 */
export function currentTab(linkHashes: string[], urlHash: string): number {
  const wanted = decodeFragment(urlHash);
  return Math.max(
    linkHashes.findIndex((hash) => decodeFragment(hash) === wanted),
    0,
  );
}

function decodeFragment(hash: string): string {
  try {
    return decodeURIComponent(hash);
  } catch {
    return hash;
  }
}

/**
 * Where to scroll a bar so a tab is fully visible: the bar's new scrollLeft. The bar's visible
 * edges and the tab's are in the same coordinates (the window's). A tab wider than the bar is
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
 * How far a wheel turn scrolls the bar sideways: a mainly vertical turn (a mouse wheel) scrolls
 * it by its distance; a sideways one (a trackpad swipe) is left to the browser, which does that
 * itself.
 */
export function sidewaysWheelDistance(deltaX: number, deltaY: number): number {
  return Math.abs(deltaY) > Math.abs(deltaX) ? deltaY : 0;
}

/**
 * Marks the current tab link with aria-current, now and whenever the URL fragment changes, and
 * keeps the tab bar (not the page) scrolled so the current tab is visible in it. The bar also
 * follows keyboard focus and turns a mouse wheel into sideways scrolling.
 */
export function markCurrentTab(): void {
  const links = () => [...document.querySelectorAll<HTMLAnchorElement>(".tab-links a")];
  const currentLink = () => {
    const all = links();
    return all[
      currentTab(
        all.map((a) => a.hash),
        location.hash,
      )
    ];
  };
  const update = () => {
    const current = currentLink();
    for (const a of links()) {
      if (a === current) a.setAttribute("aria-current", "page");
      else a.removeAttribute("aria-current");
    }
    showInBar(current);
  };
  update();
  window.addEventListener("hashchange", update);

  const bar = document.querySelector<HTMLElement>(".tab-links");
  if (!bar) return;
  // The tabs' sizes are final only after layout and fonts: a tab measured when this runs may
  // move afterwards. The observer's first callback and every later size change put the current
  // tab in view again.
  const sizes = new ResizeObserver(() => showInBar(currentLink()));
  for (const a of links()) sizes.observe(a);
  bar.addEventListener("focusin", (e) => {
    if (e.target instanceof HTMLAnchorElement) showInBar(e.target);
  });
  bar.addEventListener(
    "wheel",
    (e) => {
      const distance = sidewaysWheelDistance(e.deltaX, e.deltaY);
      if (distance === 0 || bar.scrollWidth <= bar.clientWidth) return;
      bar.scrollLeft += distance;
      e.preventDefault();
    },
    { passive: false },
  );
}

/** Scrolls the bar holding the tab link, if it is not fully visible in it. */
function showInBar(link: HTMLAnchorElement | undefined): void {
  const bar = link?.parentElement;
  if (!link || !bar) return;
  // Inside the bar's padding, so the tab does not end flush with the pill's edge.
  const box = bar.getBoundingClientRect();
  const padding = parseFloat(getComputedStyle(bar).paddingLeft);
  const visible = { left: box.left + padding, right: box.right - padding };
  bar.scrollLeft = scrollToShow(bar.scrollLeft, visible, link.getBoundingClientRect());
}
