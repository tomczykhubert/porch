import type { Widget, WidgetField } from "./generated/api";
import { askJSON, keepFresh, oneAtATime, round } from "./rounds";
import { showStatusWords } from "./status";
import {
  atRoundStart,
  figuresPending,
  nextView,
  pastThreshold,
  type WidgetView,
} from "./widgetstate";

// The tiles' widget figures (docs/development/decisions/widgets.md). The page, also the Service
// Worker's copy, carries only placeholders; the figures come from /api/widgets, formatted on the
// server. widgetstate.ts decides what each answer means.

/** The width of a bar, as a CSS percentage. */
export function barWidth(share: number): string {
  return `${(share * 100).toFixed(2)}%`;
}

export function mountWidgets(labels: Record<string, string>): void {
  const tiles = [...document.querySelectorAll<HTMLElement>("[data-widget-key]")];
  if (tiles.length === 0) return;
  const refresh = widgetRounds(
    tiles.map((el) => drawnInto(el, labels)),
    "/api/widgets",
  );
  void refresh();
  keepFresh(refresh);
}

/**
 * The figures of a widget whose tile is off the page, drawn into the preview pane's stand-in of it
 * (standin.ts): asked for that widget alone, one round each time the pane shows it.
 */
export function offPageWidget(el: HTMLElement, labels: Record<string, string>): () => void {
  const url = `/api/widgets?key=${encodeURIComponent(el.dataset.widgetKey ?? "")}`;
  const refresh = widgetRounds([drawnInto(el, labels)], url);
  return () => void refresh();
}

/** What one round's answers are drawn into: a widget's figures, by its key. */
export interface WidgetTarget {
  key: string;
  draw(view: WidgetView): void;
}

function drawnInto(el: HTMLElement, labels: Record<string, string>): WidgetTarget {
  return { key: el.dataset.widgetKey ?? "", draw: (view) => renderWidget(el, view, labels) };
}

export function widgetRounds(targets: WidgetTarget[], url: string): () => Promise<void> {
  const views = new Map<WidgetTarget, WidgetView>(targets.map((t) => [t, { state: "pending" }]));
  const update = (next: (shown: WidgetView, key: string, now: number) => WidgetView) => {
    const now = Date.now();
    for (const [target, shown] of views) {
      const view = next(shown, target.key, now);
      views.set(target, view);
      target.draw(view);
    }
  };
  return oneAtATime(async () => {
    update((shown, _key, now) => atRoundStart(shown, now));
    await round(
      (signal) => askJSON<Record<string, Widget>>(url, signal),
      figuresPending,
      (answer) => update((shown, key, now) => nextView(shown, answer, key, now)),
    );
  });
}

/**
 * "No data" and "Offline" go over the placeholders, which keep the tile's height. While pending,
 * the dashes are hidden from screen readers, which would read them in the tile link's name.
 */
function renderWidget(el: HTMLElement, view: WidgetView, labels: Record<string, string>) {
  const figures = el.querySelector<HTMLElement>(".widget-figures");
  const message = el.querySelector<HTMLElement>(".widget-message");
  if (!figures || !message) return;
  el.dataset.widgetState = view.state;
  if (view.state === "pending") {
    el.setAttribute("aria-busy", "true");
    figures.setAttribute("aria-hidden", "true");
  } else {
    el.removeAttribute("aria-busy");
    figures.removeAttribute("aria-hidden");
  }
  if (view.fields) figures.replaceChildren(...view.fields.map(figure));
  const words = view.state === "unavailable" || view.state === "offline";
  message.hidden = !words;
  message.textContent = words ? (labels[`widget.${view.state}`] ?? "") : "";
  showTileWarning(el, pastThreshold(view), labels);
}

/** tile-warn turns the tile's status glyph into the warning (page.css). */
function showTileWarning(el: HTMLElement, warn: boolean, labels: Record<string, string>) {
  const tile = el.closest(".tile");
  if (!tile || tile.classList.contains("tile-warn") === warn) return;
  tile.classList.toggle("tile-warn", warn);
  const dot = tile.querySelector<HTMLElement>("[data-status-key]");
  if (dot) showStatusWords(dot, labels);
}

/** One figure, built like the server's markup in templates/page.html. */
export function figure(f: WidgetField): HTMLElement {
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
