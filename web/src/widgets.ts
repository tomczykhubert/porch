import type { Widget, WidgetField } from "./generated/api";
import { showStatusWords } from "./status";
import {
  type Answer,
  atRoundStart,
  nextView,
  pastThreshold,
  RETRY_MS,
  ROUND_TIMEOUT_MS,
  roundStep,
  type WidgetView,
} from "./widgetstate";

// The tiles' widget figures (docs/development/decisions/widgets.md). The page, also the Service Worker's copy,
// carries only placeholders; the figures come from /api/widgets, formatted on the server.
// widgetstate.ts decides what each answer means.

const REFRESH_MS = 60_000;

/** The width of a bar as the server writes it into the page: a share of 0–1 as a percentage. */
export function barWidth(share: number): string {
  return `${(share * 100).toFixed(2)}%`;
}

/** Keeps the widgets current. Does nothing on a page without them. */
export function mountWidgets(labels: Record<string, string>): void {
  if (!document.querySelector("[data-widget-key]")) return;
  startWidgetRefresh((views) => {
    for (const el of document.querySelectorAll<HTMLElement>("[data-widget-key]")) {
      const view = views.get(el.dataset.widgetKey ?? "");
      if (view) renderWidget(el, view, labels);
    }
  });
}

/**
 * Runs the rounds of asking /api/widgets and hands every widget's view to onViews after each
 * answer: at once, every minute while the tab is visible, when it is shown again, and when it comes
 * back from the back-forward cache (Safari may send neither focus nor visibilitychange then). One
 * round at a time: a round asked for during another is dropped, as that one is fresh.
 */
function startWidgetRefresh(onViews: (views: ReadonlyMap<string, WidgetView>) => void) {
  const views = new Map<string, WidgetView>();
  for (const el of document.querySelectorAll<HTMLElement>("[data-widget-key]")) {
    views.set(el.dataset.widgetKey ?? "", { state: "pending" });
  }
  const update = (next: (shown: WidgetView, key: string, now: number) => WidgetView) => {
    const now = Date.now();
    for (const [key, shown] of views) views.set(key, next(shown, key, now));
    onViews(views);
  };
  let busy = false;
  const refresh = async () => {
    if (busy) return;
    busy = true;
    try {
      update((shown, _key, now) => atRoundStart(shown, now));
      await round(askWidgets, (answer) =>
        update((shown, key, now) => nextView(shown, answer, key, now)),
      );
    } finally {
      busy = false;
    }
  };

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
 * One round: asks, and asks again every RETRY_MS while the server is fetching, until the figures
 * are there or ROUND_TIMEOUT_MS is up. The request still open then is aborted: a connection left
 * half-open by a sleeping laptop can hang for minutes. ask is askWidgets, or a stand-in in tests.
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
 * Asks /api/widgets without following redirects: a redirect is the proxy's login, which this
 * request must never reach. Leaving for the login is the session check's decision alone.
 */
async function askWidgets(signal: AbortSignal): Promise<Answer> {
  let response: Response;
  try {
    response = await fetch("/api/widgets", { redirect: "manual", cache: "no-store", signal });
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
 * Shows a view on a widget element: its figures, its placeholders, or the words for no data or
 * offline over the placeholders (which keep the tile's height), and on its tile whether a figure is
 * past its threshold. While pending, the dashes are hidden from screen readers, which would
 * otherwise read them in the tile link's name.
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

/**
 * Marks the widget's tile while a figure is past its threshold, which turns its status glyph into
 * the warning (page.css), and rewrites the status's words to match.
 */
function showTileWarning(el: HTMLElement, warn: boolean, labels: Record<string, string>) {
  const tile = el.closest(".tile");
  if (!tile || tile.classList.contains("tile-warn") === warn) return;
  tile.classList.toggle("tile-warn", warn);
  const dot = tile.querySelector<HTMLElement>("[data-status-key]");
  if (dot) showStatusWords(dot, labels);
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
