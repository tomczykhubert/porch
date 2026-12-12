import type { Widget, WidgetField } from "./generated/api";

// The tiles' widget figures (docs/design.md §7). The server renders them into the page and
// formats every value for the viewer's locale; this only puts fresh strings in place: shortly after
// load, every minute while the tab is visible, and when it is shown again.

const REFRESH_MS = 60_000;
/** The first refresh waits for the fetches the page request started on the server. */
const FIRST_REFRESH_MS = 2_000;

/** The width of a bar as the server writes it into the page: a share of 0–1 as a percentage. */
export function barWidth(share: number): string {
  return `${(share * 100).toFixed(2)}%`;
}

/** Shows each widget's state and figures on the tile with the same key. */
export function showWidgets(widgets: Record<string, Widget>): void {
  for (const el of document.querySelectorAll<HTMLElement>("[data-widget-key]")) {
    const widget = widgets[el.dataset.widgetKey ?? ""];
    if (!widget) continue;
    el.dataset.widgetState = widget.state;
    const figures = el.querySelector<HTMLElement>(".widget-figures");
    const unavailable = el.querySelector<HTMLElement>(".widget-unavailable");
    if (!figures || !unavailable) continue;
    figures.hidden = widget.state === "unavailable";
    unavailable.hidden = widget.state !== "unavailable";
    unavailable.textContent = widget.unavailable ?? "";
    figures.replaceChildren(...(widget.fields ?? []).map(figure));
  }
}

/** One figure, built like the server's markup in templates/page.html. */
function figure(f: WidgetField): HTMLElement {
  const el = span(f.warn ? "widget-figure widget-warn" : "widget-figure");
  const value = span("widget-value", f.value);
  value.append(span("widget-unit", f.unit));
  el.append(value);
  if (f.bar !== undefined) {
    const bar = span("widget-bar");
    bar.setAttribute("aria-hidden", "true");
    const fill = document.createElement("i");
    fill.style.setProperty("--bar", barWidth(f.bar));
    bar.append(fill);
    el.append(bar);
  }
  el.append(span("widget-label", f.label));
  if (f.warn) el.append(span("visually-hidden", f.warnText ?? ""));
  return el;
}

function span(className: string, text?: string): HTMLSpanElement {
  const el = document.createElement("span");
  el.className = className;
  if (text !== undefined) el.textContent = text;
  return el;
}

/** Keeps the widgets current. Does nothing on a page without them. */
export function mountWidgets(): void {
  if (!document.querySelector("[data-widget-key]")) return;
  const refresh = async () => {
    try {
      const res = await fetch("/api/widgets");
      if (res.ok) showWidgets((await res.json()) as Record<string, Widget>);
    } catch {
      // Offline: keep what is shown.
    }
  };
  setTimeout(refresh, FIRST_REFRESH_MS);
  setInterval(() => {
    if (!document.hidden) void refresh();
  }, REFRESH_MS);
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible") void refresh();
  });
}
