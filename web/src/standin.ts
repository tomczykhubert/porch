import { element } from "./elements";
import type { SearchItem } from "./generated/api";
import { followStatuses, showStatusWords } from "./status";
import { figure, offPageWidget } from "./widgets";

// Stand-ins for tiles that are off the page (config key page: false), so the preview pane copies
// one as it copies a tile on the page. A stand-in is built like a tile of templates/page.html but
// never enters the document; status.ts and widgets.ts keep it current as they keep a tile.

const SVG_NS = "http://www.w3.org/2000/svg";

/**
 * The stand-in of an app's tile, made the first time the pane shows the app and kept for the next
 * time; undefined for an app with neither a status nor a widget. A new stand-in asks for its
 * figures, and an old one when `ask` says so.
 */
export function standIns(
  labels: Record<string, string>,
): (item: SearchItem, ask: boolean) => Element | undefined {
  const made = new Map<SearchItem, { tile: Element; refresh?: () => void }>();
  return (item, ask) => {
    if (!item.statusKey && !item.widgetKey) return undefined;
    let standIn = made.get(item);
    if (standIn && !ask) return standIn.tile;
    if (!standIn) {
      standIn = build(item, labels);
      made.set(item, standIn);
    }
    standIn.refresh?.();
    return standIn.tile;
  };
}

function build(item: SearchItem, labels: Record<string, string>) {
  const tile = element("span", "tile");
  tile.append(item.statusKey ? statusDot(item, labels) : warningFlag(labels));
  followStatuses(tile, labels);
  if (!item.widgetKey) return { tile };
  const widget = element("span", "widget");
  widget.dataset.widgetKey = item.widgetKey;
  const figures = element("span", "widget-figures");
  figures.append(...(item.widgetPlaceholder ?? []).map(figure));
  const message = element("span", "widget-message");
  message.hidden = true;
  widget.append(figures, message);
  tile.append(widget);
  return { tile, refresh: offPageWidget(widget, labels) };
}

/** Checking, until the first answer of /api/status; with the warning glyph of a widget tile. */
function statusDot(item: SearchItem, labels: Record<string, string>): HTMLElement {
  const dot = element("span", "tile-status");
  dot.dataset.statusKey = item.statusKey;
  dot.dataset.status = "unknown";
  const checking = svg("status-checking");
  checking.setAttribute("viewBox", "0 0 24 24");
  for (const cx of ["5", "12", "19"]) {
    const circle = document.createElementNS(SVG_NS, "circle");
    circle.setAttribute("cx", cx);
    circle.setAttribute("cy", "12");
    circle.setAttribute("r", "2.25");
    checking.append(circle);
  }
  dot.append(checking);
  if (item.widgetKey) dot.append(warningGlyph());
  dot.append(element("span", "tile-status-text visually-hidden"));
  showStatusWords(dot, labels);
  return dot;
}

/** A widget tile without a status has the warning glyph alone, shown while it warns. */
function warningFlag(labels: Record<string, string>): HTMLElement {
  const flag = element("span", "tile-status tile-flag");
  flag.title = labels["status.attention"] ?? "";
  flag.append(warningGlyph());
  return flag;
}

function warningGlyph(): SVGSVGElement {
  const glyph = svg("status-warn");
  const use = document.createElementNS(SVG_NS, "use");
  use.setAttribute("href", "#status-warn");
  glyph.append(use);
  return glyph;
}

function svg(className: string): SVGSVGElement {
  const el = document.createElementNS(SVG_NS, "svg");
  el.setAttribute("class", className);
  el.setAttribute("aria-hidden", "true");
  return el;
}
