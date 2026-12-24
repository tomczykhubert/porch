import { timeOptions } from "./clock";
import { element, glyph } from "./elements";
import type { Notification } from "./generated/api";
import { webAddress } from "./search";

// The full list of notifications: a dialog that the card opens
// (docs/development/decisions/notifications.md). It draws what the card already has, as text only.

/** What the list says: words in place of the messages, a source that failed, and older messages. */
export interface Shown {
  messages: Notification[];
  message: string;
  note: string;
  older: string;
}

/**
 * Wires the card's button and the dialog's controls. The function it returns gives the list what to
 * show, also while it is open.
 */
export function mountAllNotifications(
  card: HTMLElement,
  labels: Record<string, string>,
  locale: string,
  hide: (messages: Notification[]) => void,
): (shown: Shown) => void {
  const dialog = document.querySelector<HTMLDialogElement>("dialog.all-notifications");
  const part = <E extends HTMLElement>(name: string) =>
    dialog?.querySelector<E>(`.all-notifications-${name}`);
  const open = card.querySelector<HTMLButtonElement>(".notifications-open");
  const [body, list, hideAll, close] = [part("body"), part("list"), part("hide"), part("close")];
  if (!dialog || !open || !body || !list || !hideAll || !close) return () => {};
  let shown: Shown = { messages: [], message: "", note: "", older: "" };
  const update = mountRows(body, list, (m) => row(m, labels, locale, hide));

  const draw = () => {
    const focus = document.activeElement;
    const place = [...list.children].findIndex((li) => li.contains(focus));
    update(shown.messages);
    for (const name of ["message", "note", "older"] as const) {
      const el = part(name);
      if (el) el.textContent = shown[name];
    }
    const none = shown.messages.length === 0;
    if (none && (place >= 0 || focus === hideAll)) close.focus();
    else if (place >= 0 && !list.contains(focus)) {
      // The focused message is gone: on to the one in its place, or the last.
      const next = list.children[Math.min(place, list.children.length - 1)];
      next?.querySelector("button")?.focus();
    }
    hideAll.hidden = none;
  };

  open.addEventListener("click", () => {
    open.focus({ preventScroll: true }); // WebKit focuses no button on a click
    holdPage(true);
    dialog.showModal();
    draw();
    body.focus(); // the arrow keys scroll the messages
    body.scrollTop = 0;
  });
  hideAll.addEventListener("click", () => {
    hideAll.focus();
    hide(shown.messages);
  });
  mountClosing(dialog, close, () => {
    holdPage(false);
    // The browser gives the focus back to the card's button, unless it went with the last message.
    const focus = document.activeElement;
    if (open.hidden && (focus === document.body || dialog.contains(focus))) {
      card.focus({ preventScroll: true });
    }
  });

  return (next) => {
    shown = next;
    open.hidden = shown.messages.length === 0;
    if (dialog.open) draw();
  };
}

/** Esc closes the dialog too, as the browser's own. */
function mountClosing(dialog: HTMLDialogElement, close: HTMLElement, closed: () => void): void {
  close.addEventListener("click", () => dialog.close());
  // On the backdrop, as the dialog's content fills it; not at the end of selecting text.
  let pressed: EventTarget | null = null;
  dialog.addEventListener("pointerdown", (e) => {
    pressed = e.target;
  });
  dialog.addEventListener("click", (e) => {
    if (e.target === dialog && pressed === dialog) dialog.close();
  });
  dialog.addEventListener("close", closed);
}

/**
 * Keeps the rows of messages that did not change, so a refresh moves neither the focus nor what is
 * being read.
 */
function mountRows(
  body: HTMLElement,
  list: HTMLElement,
  make: (m: Notification) => HTMLElement,
): (messages: Notification[]) => void {
  let rows = new Map<string, HTMLElement>(); // by the whole message
  return (messages) => {
    const next = new Map(
      messages.map((m) => {
        const whole = JSON.stringify(m);
        return [whole, rows.get(whole) ?? make(m)];
      }),
    );
    const top = body.getBoundingClientRect().top;
    const reading =
      body.scrollTop > 0
        ? [...next.values()].find((li) => li.getBoundingClientRect().bottom > top)
        : undefined;
    const before = reading?.getBoundingClientRect().top ?? 0;
    for (const [whole, li] of rows) if (!next.has(whole)) li.remove();
    let at = list.firstElementChild;
    for (const li of next.values()) {
      if (li === at) at = at.nextElementSibling;
      else list.insertBefore(li, at);
    }
    rows = next;
    if (reading) body.scrollTop += reading.getBoundingClientRect().top - before;
  };
}

function row(
  m: Notification,
  labels: Record<string, string>,
  locale: string,
  hide: (messages: Notification[]) => void,
): HTMLElement {
  const label = (key: string) => labels[`notifications.${key}`] ?? "";
  const li = element("li", "full-notification");
  const title = element("h3", "full-notification-title");
  title.append(...titleOf(m, labels));

  const button = element(
    "button",
    "all-notifications-button full-notification-hide",
    label("hide"),
  );
  button.type = "button";
  button.setAttribute("aria-label", `${label("hide")}: ${m.title}`);
  button.addEventListener("click", () => {
    button.focus();
    hide([m]);
  });

  const at = new Date(m.time * 1000);
  const day: Intl.DateTimeFormatOptions = { day: "numeric", month: "short", year: "numeric" };
  const format = new Intl.DateTimeFormat(locale, { ...day, ...timeOptions(locale) });
  const time = element("time", undefined, format.format(at));
  time.dateTime = at.toISOString();
  const facts = element("p", "full-notification-facts");
  facts.append(time, " · ", element("span", "visually-hidden", `${label("source")}: `), m.source);
  if (m.tags) facts.append(` · ${m.tags.join(", ")}`);

  li.append(title, button, element("p", "full-notification-text", m.message), facts);
  const address = webAddress(m.link ?? "");
  if (address) {
    const words = label("link").replace("{host}", () => address.host);
    const link = element("a", "all-notifications-button full-notification-link", words);
    link.href = address.href;
    li.append(link);
  }
  return li;
}

/** The title, after the warning glyph and its words on a message of priority 4 or 5. */
export function titleOf(m: Notification, labels: Record<string, string>): (Node | string)[] {
  if (m.priority < 4) return [m.title];
  const words = labels[`notifications.priority_${m.priority > 4 ? "urgent" : "high"}`] ?? "";
  return [
    glyph("status-warn", "notification-warn"),
    element("span", "visually-hidden", `${words}: `),
    m.title,
  ];
}

/** The page behind doesn't scroll. A scrollbar that takes room leaves it empty, so nothing moves. */
function holdPage(held: boolean): void {
  const root = document.documentElement;
  root.style.scrollbarGutter = held && innerWidth > root.clientWidth ? "stable" : "";
  root.style.overflow = held ? "hidden" : "";
}
