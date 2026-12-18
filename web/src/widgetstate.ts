import type { Widget, WidgetField } from "./generated/api";

// What a widget tile shows, decided from the answers of /api/widgets (docs/development/decisions/widgets.md).
// Pure functions, no page: widgets.ts asks and draws. The page arrives with a placeholder in every
// widget tile; the server answers only fresh figures, or "pending" while it fetches them.

/** How long to wait before asking again while the server is fetching ("pending"). */
export const RETRY_MS = 2_000;
/** A round (the first ask and its retries) gives up after this, and its request is aborted. */
export const ROUND_TIMEOUT_MS = 10_000;
/** Figures this page received stay through a refresh that brings none for this long. */
export const KEEP_MS = 120_000;

/**
 * What one widget tile shows. Without fresh figures, `fields` are placeholders built from the last
 * figures, so the tile keeps their labels and shape; without them, the page's own placeholder stays.
 */
export type WidgetView =
  | { state: "ok"; fields: WidgetField[]; at: number }
  | { state: "pending" | "unavailable" | "offline"; fields?: WidgetField[] };

/** How one request for /api/widgets ended. */
export type Answer =
  | { kind: "widgets"; widgets: Record<string, Widget> }
  | { kind: "network-error" }
  | { kind: "timeout" } // aborted at the end of the round
  | { kind: "refused" }; // a redirect, a status other than 200, or a body that is not the JSON

/** What the widget with this key shows after the answer, given what it shows now. */
export function nextView(shown: WidgetView, answer: Answer, key: string, now: number): WidgetView {
  switch (answer.kind) {
    case "network-error":
      return keepRecent(shown, now, "offline");
    case "timeout":
    case "refused":
      return keepRecent(shown, now, "unavailable");
  }
  const widget = answer.widgets[key];
  switch (widget?.state) {
    case "ok":
      return { state: "ok", fields: widget.fields ?? [], at: now };
    case "pending":
      return keepRecent(shown, now, "pending");
    default: // "unavailable", or a widget the server no longer lists (config reloaded)
      return without(shown, "unavailable");
  }
}

/**
 * What the widget shows as a round starts, before any answer: figures KEEP_MS or more old give way
 * to placeholders. A tab shown again after hours, or back from the back-forward cache, would
 * otherwise keep its old figures until the server answers, which can take the whole round.
 */
export function atRoundStart(shown: WidgetView, now: number): WidgetView {
  return shown.state === "ok" ? keepRecent(shown, now, "pending") : shown;
}

/** Figures received less than KEEP_MS ago stay; anything else gives way to the state. */
function keepRecent(shown: WidgetView, now: number, state: "pending" | "unavailable" | "offline") {
  // A clock set backwards makes the age negative: the figures count as just received.
  if (shown.state === "ok" && now - shown.at < KEEP_MS) return shown;
  return without(shown, state);
}

/** The state without figures, keeping the shape of the last ones as placeholders. */
function without(shown: WidgetView, state: "pending" | "unavailable" | "offline"): WidgetView {
  const fields = shown.state === "ok" ? placeholderOf(shown.fields) : shown.fields;
  return fields ? { state, fields } : { state };
}

/**
 * Whether the tile shows a figure past its threshold, for its status glyph to warn. Only shown
 * figures count: placeholders, "No data" and "Offline" warn of nothing.
 */
export function pastThreshold(view: WidgetView): boolean {
  return view.state === "ok" && view.fields.some((f) => f.warn);
}

/** Whether the round is over, asks again in RETRY_MS, or gives up because no retry would fit. */
export function roundStep(
  answer: Answer,
  roundStart: number,
  now: number,
): "done" | "retry" | "give-up" {
  const pending =
    answer.kind === "widgets" && Object.values(answer.widgets).some((w) => w.state === "pending");
  if (!pending) return "done";
  return now + RETRY_MS < roundStart + ROUND_TIMEOUT_MS ? "retry" : "give-up";
}

/** The fields as placeholders: labels and units kept, a dash for the value, an empty bar. */
export function placeholderOf(fields: WidgetField[]): WidgetField[] {
  return fields.map((f) => ({
    label: f.label,
    value: "–",
    unit: f.unit,
    ...(f.bar === undefined ? {} : { bar: 0 }),
  }));
}
