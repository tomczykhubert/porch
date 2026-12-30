import { element, glyph } from "./elements";
import type { Notification } from "./generated/api";

// The mark beside a notification, in the card and in the full list
// (docs/development/decisions/notifications.md).

export type MarkKind = "warn" | "down" | "up" | "note";

/** The emoji that servers often begin a title with, and the page's own mark for each. */
const EMOJI: Record<string, MarkKind> = { "⚠": "warn", "🚨": "warn", "❌": "down", "✅": "up" };

/**
 * The mark of a message, and its title without the emoji the mark stands for. Priorities 4 and 5
 * are a warning, unless the emoji says that something failed.
 */
export function markOf({ title, priority }: Pick<Notification, "title" | "priority">): {
  kind: MarkKind;
  emoji: string;
  title: string;
} {
  // U+FE0F after a character asks for its emoji form.
  const [emoji = "", known = ""] = /^(⚠|🚨|❌|✅)\uFE0F?\s*(?!\uFE0F|\s|$)/u.exec(title) ?? [];
  const said = EMOJI[known] ?? "note";
  const kind = priority >= 4 && said !== "down" ? "warn" : said;
  return { kind, emoji, title: title.slice(emoji.length) };
}

/** The mark, and what the title's element holds: a screen reader gets the priority and the emoji. */
export function markAndTitle(
  m: Notification,
  labels: Record<string, string>,
): { mark: HTMLElement; title: (Node | string)[] } {
  const { kind, emoji, title } = markOf(m);
  const mark = element("span", "notification-mark");
  mark.dataset.mark = kind;
  mark.append(glyph(kind === "note" ? "notification-note" : `status-${kind}`, ""));
  const level = m.priority > 4 ? "urgent" : "high";
  const priority = m.priority < 4 ? "" : `${labels[`notifications.priority_${level}`] ?? ""}: `;
  const hidden = priority + emoji;
  return {
    mark,
    title: hidden ? [element("span", "visually-hidden", hidden), title] : [title],
  };
}
