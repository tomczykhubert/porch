// A tab's Other apps button (docs/development/decisions/ui.md): the server renders it hidden, and
// this shows it and makes it open the palette on the tab's apps that are off the page.
import { qualifierText } from "./query";

/**
 * What the button puts in the palette's field: the apps off the page, of this tab when the page has
 * tabs. The trailing space lets the next word start.
 */
export function otherAppsQuery(tab: string | undefined): string {
  const tabQualifier = tab ? ` ${qualifierText({ key: "tab", value: tab, completes: false })}` : "";
  return `is:hidden${tabQualifier} `;
}

/** Shows each tab's button, which `openPalette` answers with the query above. */
export function mountOtherApps(openPalette: (query: string) => void): void {
  for (const button of document.querySelectorAll<HTMLButtonElement>(".other-apps")) {
    button.addEventListener("click", () => openPalette(otherAppsQuery(button.dataset.tab)));
    button.hidden = false;
  }
}
