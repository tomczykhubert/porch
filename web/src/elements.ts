import type { SearchItem } from "./generated/api";

// Elements more than one part of the page builds.

const SVG_NS = "http://www.w3.org/2000/svg";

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

/** A symbol of the page's sprites. */
export function glyph(symbol: string, className: string): SVGSVGElement {
  const svg = document.createElementNS(SVG_NS, "svg");
  svg.setAttribute("class", className);
  svg.setAttribute("aria-hidden", "true");
  const use = document.createElementNS(SVG_NS, "use");
  use.setAttribute("href", `#${symbol}`);
  svg.append(use);
  return svg;
}
