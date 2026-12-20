import type { SearchItem } from "./generated/api";

// Elements the palette's rows and its preview pane both build.

/** An icon with a file per theme is two images; page.css shows the one of the page's theme. */
export function icon(
  item: Pick<SearchItem, "iconUrl" | "iconDarkUrl" | "initial" | "color">,
): HTMLElement[] {
  if (item.iconUrl && item.iconDarkUrl) {
    return [
      image(item.iconUrl, "palette-icon palette-logo light-only"),
      image(item.iconDarkUrl, "palette-icon palette-logo dark-only"),
    ];
  }
  if (item.iconUrl) return [image(item.iconUrl)];
  const initial = element("span", "palette-icon palette-initial", item.initial);
  initial.style.background = item.color;
  initial.setAttribute("aria-hidden", "true");
  return [initial];
}

function image(url: string, className = "palette-icon palette-logo"): HTMLImageElement {
  const img = element("img", className);
  img.src = url;
  img.alt = "";
  return img;
}

export function element<K extends keyof HTMLElementTagNameMap>(
  tag: K,
  className?: string,
  text?: string,
): HTMLElementTagNameMap[K] {
  const el = document.createElement(tag);
  if (className) el.className = className;
  if (text !== undefined) el.textContent = text;
  return el;
}
