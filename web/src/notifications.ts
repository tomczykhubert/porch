import { timeOptions } from "./clock";
import { element, glyph } from "./elements";
import type { Notification, NotificationSource, Notifications } from "./generated/api";
import { askJSON, type Failure, keepFresh, oneAtATime, round } from "./rounds";

// The card of notifications beside the clock (docs/development/decisions/notifications.md). The
// server renders it empty; the messages come from /api/notifications and are drawn as text only.

/** How many messages the card shows; the strip on narrow windows shows one. */
const ROWS = 3;

/**
 * What the card knows. While `loading`, the sources are being read with no message to show yet, and
 * the card stays as it was drawn.
 */
export interface Known {
  messages: Notification[];
  sources: NotificationSource[];
  offline: boolean;
  loading: boolean;
}

export type Answer = { kind: "answer"; body: Notifications } | Failure;

/** Without an answer the messages stay: each says when it was sent. */
export function nextKnown(known: Known, answer: Answer): Known {
  if (answer.kind === "answer") {
    const { messages, sources } = answer.body;
    if (messages.length === 0 && isPending(answer)) return { ...known, sources, loading: true };
    return { messages, sources, offline: false, loading: false };
  }
  if (answer.kind === "network-error") return { ...known, offline: true, loading: false };
  // The round ended with sources still being read, or Porch itself did not answer for any.
  const waited = answer.kind === "timeout" && known.sources.some((s) => s.state === "pending");
  const sources = known.sources.map((s) =>
    waited && s.state !== "pending" ? s : { ...s, state: "unavailable" },
  );
  return { ...known, sources, offline: false, loading: false };
}

export function isPending(answer: Answer): boolean {
  return answer.kind === "answer" && answer.body.sources.some((s) => s.state === "pending");
}

/** The words in place of messages, and the note in the header: a source that failed, or offline. */
export function wordsOf(
  { messages, sources, offline }: Known,
  labels: Record<string, string>,
): { message: string; note: string } {
  const label = (key: string) => labels[key] ?? "";
  const empty = messages.length === 0;
  if (offline) {
    const words = label("widget.offline");
    return empty ? { message: words, note: "" } : { message: "", note: words };
  }
  const failed = sources.filter((s) => s.state === "unavailable").map((s) => s.name);
  if (empty && failed.length === sources.length) {
    return { message: label("notifications.unavailable"), note: "" };
  }
  return {
    message: empty ? label("notifications.empty") : "",
    // A function: a "$" in a name is not a pattern.
    note: failed.length
      ? label("notifications.source_unavailable").replace("{source}", () => failed.join(", "))
      : "",
  };
}

/** The time today, with the weekday in the last week, else with the date. */
export function formatWhen(at: Date, now: Date, locale: string): string {
  // Six days back, so a weekday names one day only.
  const week = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 6);
  const day: Intl.DateTimeFormatOptions =
    at.toDateString() === now.toDateString()
      ? {}
      : at >= week
        ? { weekday: "short" }
        : { day: "numeric", month: "short" };
  return new Intl.DateTimeFormat(locale, { ...day, ...timeOptions(locale) }).format(at);
}

export function mountNotifications(labels: Record<string, string>, locale: string): void {
  const card = document.querySelector<HTMLElement>(".notifications");
  if (!card) return;
  let known: Known = { messages: [], sources: [], offline: false, loading: true };
  const refresh = oneAtATime(() =>
    round(
      (signal) => askJSON<Notifications>("/api/notifications", signal),
      isPending,
      (answer) => {
        known = nextKnown(known, answer);
        if (!known.loading) draw(card, known, labels, locale);
      },
    ),
  );
  void refresh();
  keepFresh(refresh);
}

function draw(card: HTMLElement, known: Known, labels: Record<string, string>, locale: string) {
  const { messages } = known;
  const { message, note } = wordsOf(known, labels);
  const now = new Date();
  const rows = messages.slice(0, ROWS).map((m) => row(m, now, labels, locale));
  card.querySelector(".notifications-list")?.replaceChildren(...rows);
  const set = (name: string, text: string) => {
    const el = card.querySelector(`.notifications-${name}`);
    if (el) el.textContent = text;
  };
  const more = (shown: number) =>
    messages.length > shown
      ? (labels["notifications.more"] ?? "").replace("{n}", `${messages.length - shown}`)
      : "";
  set("message", message);
  set("note", note);
  set("more-card", more(ROWS));
  set("more-strip", more(1));
  card.removeAttribute("aria-busy");
}

function row(
  m: Notification,
  now: Date,
  labels: Record<string, string>,
  locale: string,
): HTMLElement {
  const el = element("li", "notification");
  const title = element("span", "notification-title");
  if (m.priority >= 4) {
    const words = labels[`notifications.priority_${m.priority > 4 ? "urgent" : "high"}`] ?? "";
    title.append(
      glyph("status-warn", "notification-warn"),
      element("span", "visually-hidden", `${words}: `),
    );
  }
  title.append(m.title);
  const at = new Date(m.time * 1000);
  const time = element("time", "notification-time", formatWhen(at, now, locale));
  time.dateTime = at.toISOString();
  el.append(title, element("span", "notification-text", m.message), time);
  return el;
}
