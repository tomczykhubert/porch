import { mountAllNotifications } from "./allnotifications";
import { timeOptions } from "./clock";
import { element } from "./elements";
import type { Notification, NotificationSource, Notifications } from "./generated/api";
import { mountHiding } from "./hiding";
import { markAndTitle } from "./notificationmark";
import { askJSON, type Failure, keepFresh, oneAtATime, round } from "./rounds";

// The card of notifications beside the clock (docs/development/decisions/notifications.md). The
// server renders it empty; the messages come from /api/notifications and are drawn as text only.

/** How many messages the card shows; the strip on narrow windows shows one. */
const ROWS = 3;

/** How many messages of a source the server keeps (internal/notifications/history.go). */
const KEPT = 50;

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

/** Says of which sources ntfy may have older messages than all that are here. */
export function olderOf({ messages, sources }: Known, labels: Record<string, string>): string {
  const full = sources
    .map((s) => s.name)
    .filter((name) => messages.filter((m) => m.source === name).length >= KEPT);
  if (full.length === 0) return "";
  return (labels["notifications.older"] ?? "").replace("{source}", () => full.join(", "));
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

export function mountNotifications(
  user: string,
  labels: Record<string, string>,
  locale: string,
): void {
  const card = document.querySelector<HTMLElement>(".notifications");
  if (!card) return;
  let known: Known = { messages: [], sources: [], offline: false, loading: true };
  const drawAll = () => {
    const visible = { ...known, messages: hiding.visible(known.messages) };
    drawCard(card, visible, labels, locale);
    const older = visible.messages.length > 0 ? olderOf(known, labels) : "";
    drawList({ messages: visible.messages, ...wordsOf(visible, labels), older });
  };
  const hiding = mountHiding(user, () => {
    if (!known.loading) drawAll();
  });
  const drawList = mountAllNotifications(card, labels, locale, (messages) => {
    hiding.hide(messages);
    drawAll();
  });
  const refresh = oneAtATime(() =>
    round(
      (signal) => askJSON<Notifications>("/api/notifications", signal),
      isPending,
      (answer) => {
        known = nextKnown(known, answer);
        if (!known.loading) drawAll();
      },
    ),
  );
  void refresh();
  keepFresh(refresh);
}

function drawCard(card: HTMLElement, known: Known, labels: Record<string, string>, locale: string) {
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
  const named = markAndTitle(m, labels);
  title.append(...named.title);
  const at = new Date(m.time * 1000);
  const time = element("time", "notification-time", formatWhen(at, now, locale));
  time.dateTime = at.toISOString();
  el.append(named.mark, title, element("span", "notification-text", m.message), time);
  return el;
}
