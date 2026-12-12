/**
 * Which tab link is current: the one whose fragment is in the URL, else the first. The tabs
 * themselves switch in CSS (page.css); this only marks the link, which CSS cannot know.
 */
export function currentTab(linkHashes: string[], urlHash: string): number {
  return Math.max(linkHashes.indexOf(urlHash), 0);
}

/** Marks the current tab link with aria-current, now and whenever the URL fragment changes. */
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
  };
  update();
  window.addEventListener("hashchange", update);
}
