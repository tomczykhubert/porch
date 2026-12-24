import type { Notification } from "./generated/api";

// Which notifications this browser hides (docs/development/decisions/notifications.md). They are
// kept per user in localStorage, by the messages' keys, which say nothing about them.

/** Until when each key is kept, in Unix time. */
export type Hidden = Record<string, number>;

/** A message that never says when it expires is hidden for this long. */
const UNKNOWN_EXPIRY_S = 30 * 24 * 60 * 60;

/** The keys to keep after hiding messages. */
export function withHidden(hidden: Hidden, messages: Notification[], now: number): Hidden {
  const added = messages.map((m) => [m.key, m.expires ?? now + UNKNOWN_EXPIRY_S]);
  return { ...hidden, ...Object.fromEntries(added) };
}

/**
 * The keys still needed: a message's key goes when the message has expired. While the page still
 * lists the message, offline or with a clock ahead of ntfy's, the key stays. An update of a hidden
 * message expires later than the first version, and stays hidden as long.
 */
export function stillHidden(hidden: Hidden, messages: Notification[], now: number): Hidden {
  const expiry = new Map(messages.map((m) => [m.key, m.expires ?? 0]));
  return Object.fromEntries(
    Object.entries(hidden)
      .filter(([key, until]) => until > now || (expiry.get(key) ?? Infinity) <= until)
      .map(([key, until]) => [key, Math.max(until, expiry.get(key) ?? 0)]),
  );
}

export interface Hiding {
  /** The messages that are not hidden. */
  visible(messages: Notification[]): Notification[];
  hide(messages: Notification[]): void;
}

/** changed is called when another tab of this browser hides a message. */
export function mountHiding(user: string, changed: () => void): Hiding {
  const storageKey = `porch-hidden-notifications-${user}`;
  // Where storage is blocked or full, what is hidden lasts for this page only.
  let known: Hidden = {};
  const read = (): Hidden => {
    try {
      return { ...known, ...JSON.parse(localStorage.getItem(storageKey) ?? "{}") };
    } catch {
      return known;
    }
  };
  const write = (hidden: Hidden) => {
    known = hidden;
    try {
      localStorage.setItem(storageKey, JSON.stringify(hidden));
    } catch {}
  };
  const now = () => Date.now() / 1000;
  window.addEventListener("storage", (e) => {
    if (e.key === storageKey) changed();
  });
  return {
    visible(messages) {
      const before = read();
      const hidden = stillHidden(before, messages, now());
      if (JSON.stringify(hidden) !== JSON.stringify(before)) write(hidden);
      return messages.filter((m) => !(m.key in hidden));
    },
    hide: (messages) => write(withHidden(read(), messages, now())),
  };
}
