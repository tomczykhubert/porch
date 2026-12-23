// A tab's dock (docs/development/decisions/ui.md): the server lists every app of the tab that is off
// the page, and this keeps the apps that fit in the dock's rows and shows the "Show all" button.
import { qualifierText } from "./query";

/** How many of the apps show in this many columns and rows. */
export function fitApps(apps: number, columns: number, rows: number): number {
  return Math.min(apps, columns * rows);
}

/**
 * What "Show all" puts in the palette's field: the apps off the page, of this tab when the page has
 * tabs. The trailing space lets the next word start.
 */
export function showAllQuery(tab: string | undefined): string {
  const tabQualifier = tab ? ` ${qualifierText({ key: "tab", value: tab, completes: false })}` : "";
  return `is:hidden${tabQualifier} `;
}

/**
 * Fits each dock's apps to its width, again whenever the width changes, and shows its button, which
 * `openPalette` answers with the query above.
 */
export function mountDocks(openPalette: (query: string) => void): void {
  for (const dock of document.querySelectorAll<HTMLElement>(".dock")) mountDock(dock, openPalette);
}

function mountDock(dock: HTMLElement, openPalette: (query: string) => void): void {
  const list = dock.querySelector<HTMLElement>(".dock-list");
  const button = dock.querySelector<HTMLButtonElement>(".dock-all");
  if (!list || !button) return;
  const apps = [...list.children] as HTMLElement[];
  button.addEventListener("click", () => openPalette(showAllQuery(button.dataset.tab)));
  // The observer is called after layout and before paint, so reading the columns costs no extra
  // layout and the page never shows a list that does not fit. A hidden tab's list has no width.
  new ResizeObserver(([entry]) => {
    if (!entry || entry.contentRect.width === 0) return;
    const columns = getComputedStyle(list).gridTemplateColumns.split(" ").length;
    const rows = Number(getComputedStyle(dock).getPropertyValue("--dock-rows")) || 1;
    const shown = fitApps(apps.length, columns, rows);
    apps.forEach((li, i) => {
      li.hidden = i >= shown;
    });
    button.hidden = false;
  }).observe(list);
}
