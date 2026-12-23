// The Other apps entry (docs/development/decisions/ui.md): the server lists every app off the page,
// and this keeps the apps that fit in two rows, with "+N" in the last place when more are hidden.

/** The entry's rows, as `.other-apps-list`'s height in page.css holds them. */
const ROWS = 2;

/**
 * How many of the apps show in this many places, and how many "+N" stands for (0: no "+N"). "+N"
 * takes the last place, so it always stands for two apps or more.
 */
export function fitApps(apps: number, places: number): { shown: number; more: number } {
  if (apps <= places) return { shown: apps, more: 0 };
  const shown = Math.max(places - 1, 0);
  return { shown, more: apps - shown };
}

/**
 * Fits the entry's apps to its width, again whenever the width changes. `label` names "+N", with
 * {n} for N; `openPalette` opens the palette on the apps off the page, as "+N" does.
 */
export function mountOtherApps(label: string, openPalette: () => void): void {
  const list = document.querySelector<HTMLElement>(".other-apps-list");
  const more = list?.querySelector<HTMLElement>(".other-apps-more");
  const button = more?.querySelector("button");
  const count = more?.querySelector(".other-app-count");
  if (!list || !more || !button || !count) return;
  const apps = [...list.children].filter((li) => li !== more) as HTMLElement[];
  button.addEventListener("click", () => openPalette()); // the click's event is no argument of it
  // The observer is called after layout and before paint, so reading the columns costs no extra
  // layout and the page never shows a list that does not fit. A hidden tab's list has no width.
  new ResizeObserver(([entry]) => {
    if (!entry || entry.contentRect.width === 0) return;
    const columns = getComputedStyle(list).gridTemplateColumns.split(" ").length;
    const { shown, more: n } = fitApps(apps.length, columns * ROWS);
    apps.forEach((li, i) => {
      li.hidden = i >= shown;
    });
    more.hidden = n === 0;
    count.textContent = `+${n}`;
    button.setAttribute("aria-label", label.replace("{n}", String(n)));
  }).observe(list);
}
