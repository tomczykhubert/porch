import type { Widget, WidgetField } from "./generated/api";

// What a widget tile shows, decided from the answers of /api/widgets
// (docs/development/decisions/widgets.md). Pure functions; widgets.ts asks and draws.

/** How often a shown widget's figures are asked for again. */
export const REFRESH_MS = 60_000;
/** How long to wait before asking again while the server is fetching ("pending"). */
export const RETRY_MS = 2_000;
/** A round (the first ask and its retries) gives up after this, and its request is aborted. */
export const ROUND_TIMEOUT_MS = 10_000;
/** Figures this page received stay through a refresh that brings none for this long. */
export const KEEP_MS = 120_000;

/**
 * Without fresh figures, `fields` are placeholders built from the last figures; without those, the
 * page's own placeholder stays.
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
 * Before any answer, figures KEEP_MS or more old give way to placeholders: a tab shown again after
 * hours would otherwise keep them until the server answers, which can take the whole round.
 */
export function atRoundStart(shown: WidgetView, now: number): WidgetView {
  return shown.state === "ok" ? keepRecent(shown, now, "pending") : shown;
}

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

/** Only shown figures count: placeholders, "No data" and "Offline" warn of nothing. */
export function pastThreshold(view: WidgetView): boolean {
  return view.state === "ok" && view.fields.some((f) => f.warn);
}

/** Gives up when no retry would fit in the round. */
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

export function placeholderOf(fields: WidgetField[]): WidgetField[] {
  return fields.map((f) => ({
    label: f.label,
    value: "–",
    unit: f.unit,
    ...(f.bar === undefined ? {} : { bar: 0 }),
  }));
}

/**
 * Whether the preview pane asks for the figures of a widget it shows: when it comes to the widget,
 * once the last ask is REFRESH_MS old; `always` for its own refresh and when the page is seen again.
 */
export function askDue(lastAsked: number, now: number, always: boolean): boolean {
  return always || now - lastAsked >= REFRESH_MS;
}

/**
 * The rows of a widget's further figures in the preview pane: its figures, or while they load the
 * last ones' placeholders. None without data: the tile's copy above already says so.
 */
export function menuRows(view: WidgetView): WidgetField[] {
  if (view.state === "ok") return view.fields;
  return view.state === "pending" ? (view.fields ?? []) : [];
}
