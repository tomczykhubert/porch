import type { Widget, WidgetField } from "./generated/api";
import { showStatusWords } from "./status";
import {
  type Answer,
  atRoundStart,
  nextView,
  pastThreshold,
  REFRESH_MS,
  RETRY_MS,
  ROUND_TIMEOUT_MS,
  roundStep,
  type WidgetView,
} from "./widgetstate";

// The tiles' widget figures (docs/development/decisions/widgets.md). The page, also the Service
// Worker's copy, carries only placeholders; the figures come from /api/widgets, formatted on the
// server. widgetstate.ts decides what each answer means.

/** The width of a bar, as a CSS percentage. */
export function barWidth(share: number): string {
  return `${(share * 100).toFixed(2)}%`;
}

/** pageshow is for the back-forward cache: Safari may send neither focus nor visibilitychange then. */
export function mountWidgets(labels: Record<string, string>): void {
  const tiles = [...document.querySelectorAll<HTMLElement>("[data-widget-key]")];
  if (tiles.length === 0) return;
  const refresh = widgetRounds(
    tiles.map((el) => drawnInto(el, labels)),
    "/api/widgets",
  );
  void refresh();
  setInterval(() => {
    if (!document.hidden) void refresh();
  }, REFRESH_MS);
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible") void refresh();
  });
  window.addEventListener("pageshow", (event) => {
    if (event.persisted) void refresh();
  });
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

/** One round at a time: a round asked for during another is dropped, as that one is fresh. */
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
  let busy = false;
  return async () => {
    if (busy) return;
    busy = true;
    try {
      update((shown, _key, now) => atRoundStart(shown, now));
      await round(
        (signal) => askWidgets(url, signal),
        (answer) => update((shown, key, now) => nextView(shown, answer, key, now)),
      );
    } finally {
      busy = false;
    }
  };
}

/**
 * One round: asks again every RETRY_MS while the server is fetching, until ROUND_TIMEOUT_MS. The
 * request still open then is aborted: a connection left half-open by a sleeping laptop can hang
 * for minutes.
 */
export async function round(
  ask: (signal: AbortSignal) => Promise<Answer>,
  apply: (answer: Answer) => void,
): Promise<void> {
  const start = Date.now();
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), ROUND_TIMEOUT_MS);
  try {
    for (;;) {
      const answer = await ask(controller.signal);
      apply(answer);
      const step = roundStep(answer, start, Date.now());
      if (step === "done") return;
      if (step === "give-up") {
        apply({ kind: "timeout" });
        return;
      }
      await new Promise((resolve) => setTimeout(resolve, RETRY_MS));
    }
  } finally {
    clearTimeout(timer);
  }
}

/**
 * Does not follow redirects: a redirect is the proxy's login, and leaving for it is the session
 * check's decision alone.
 */
async function askWidgets(url: string, signal: AbortSignal): Promise<Answer> {
  let response: Response;
  try {
    response = await fetch(url, { redirect: "manual", cache: "no-store", signal });
  } catch {
    return signal.aborted ? { kind: "timeout" } : { kind: "network-error" };
  }
  if (response.status !== 200) return { kind: "refused" };
  try {
    const widgets: unknown = await response.json();
    if (typeof widgets !== "object" || widgets === null) return { kind: "refused" };
    return { kind: "widgets", widgets: widgets as Record<string, Widget> };
  } catch {
    return signal.aborted ? { kind: "timeout" } : { kind: "refused" };
  }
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
