import { describe, expect, it } from "vitest";
import type { Notification } from "./generated/api";
import {
  type Answer,
  formatWhen,
  isPending,
  type Known,
  nextKnown,
  olderOf,
  wordsOf,
} from "./notifications";

const message: Notification = {
  key: "a",
  source: "a",
  time: 1000,
  title: "A",
  message: "text",
  priority: 3,
};
const source = (name: string, state: string) => ({ name, state });
const answer = (
  messages: Notification[],
  ...sources: { name: string; state: string }[]
): Answer => ({
  kind: "answer",
  body: { messages, sources },
});
const start: Known = { messages: [], sources: [], offline: false, loading: true };

describe("nextKnown", () => {
  it.each<{ name: string; answers: Answer[]; want: Known }>([
    {
      name: "stays loading while the sources are being read",
      answers: [answer([], source("a", "pending"))],
      want: { ...start, sources: [source("a", "pending")] },
    },
    {
      name: "shows what came while another source is being read",
      answers: [answer([message], source("a", "ok"), source("b", "pending"))],
      want: {
        messages: [message],
        sources: [source("a", "ok"), source("b", "pending")],
        offline: false,
        loading: false,
      },
    },
    {
      name: "a source being read, with no messages yet, leaves the card as it is",
      answers: [
        answer([message], source("a", "ok"), source("b", "ok")),
        answer([], source("a", "ok"), source("b", "pending")),
      ],
      want: {
        messages: [message],
        sources: [source("a", "ok"), source("b", "pending")],
        offline: false,
        loading: true,
      },
    },
    {
      name: "and once it is read, the card has what it said",
      answers: [
        answer([message], source("a", "ok")),
        answer([], source("a", "pending")),
        answer([], source("a", "ok")),
      ],
      want: { ...start, sources: [source("a", "ok")], loading: false },
    },
    {
      name: "a source still being read at the end of the round is unavailable, the others are not",
      answers: [answer([], source("a", "ok"), source("b", "pending")), { kind: "timeout" }],
      want: {
        ...start,
        sources: [source("a", "ok"), source("b", "unavailable")],
        loading: false,
      },
    },
    {
      name: "without an answer from Porch no source is up to date, and the messages stay",
      answers: [answer([message], source("a", "ok"), source("b", "ok")), { kind: "refused" }],
      want: {
        messages: [message],
        sources: [source("a", "unavailable"), source("b", "unavailable")],
        offline: false,
        loading: false,
      },
    },
    {
      name: "offline keeps the messages",
      answers: [answer([message], source("a", "ok")), { kind: "network-error" }],
      want: { messages: [message], sources: [source("a", "ok")], offline: true, loading: false },
    },
    {
      name: "an answer ends offline",
      answers: [{ kind: "network-error" }, answer([], source("a", "ok"))],
      want: { ...start, sources: [source("a", "ok")], loading: false },
    },
  ])("$name", ({ answers, want }) => {
    expect(answers.reduce(nextKnown, start)).toEqual(want);
  });
});

describe("isPending", () => {
  it.each<{ name: string; answer: Answer; want: boolean }>([
    { name: "a source being read", answer: answer([], source("a", "pending")), want: true },
    { name: "a source that failed", answer: answer([], source("a", "unavailable")), want: false },
    { name: "no answer", answer: { kind: "refused" }, want: false },
  ])("$name: $want", ({ answer, want }) => {
    expect(isPending(answer)).toBe(want);
  });
});

describe("wordsOf", () => {
  const labels = {
    "widget.offline": "Offline",
    "notifications.empty": "None",
    "notifications.unavailable": "Unavailable",
    "notifications.source_unavailable": "Unavailable: {source}",
  };
  const ok = source("a", "ok");
  const failed = source("$& b", "unavailable");

  it.each<{ name: string; known: Partial<Known>; message: string; note: string }>([
    { name: "messages", known: { messages: [message], sources: [ok] }, message: "", note: "" },
    { name: "no messages", known: { sources: [ok] }, message: "None", note: "" },
    {
      name: "one source failed",
      known: { messages: [message], sources: [ok, failed] },
      message: "",
      note: "Unavailable: $& b",
    },
    {
      name: "one source failed, the other has no messages",
      known: { sources: [ok, failed] },
      message: "None",
      note: "Unavailable: $& b",
    },
    { name: "every source failed", known: { sources: [failed] }, message: "Unavailable", note: "" },
    {
      name: "every source failed, with messages from before",
      known: { messages: [message], sources: [source("a", "unavailable"), failed] },
      message: "",
      note: "Unavailable: a, $& b",
    },
    { name: "Porch never answered", known: {}, message: "Unavailable", note: "" },
    { name: "offline", known: { sources: [ok], offline: true }, message: "Offline", note: "" },
    {
      name: "offline with messages",
      known: { messages: [message], sources: [ok], offline: true },
      message: "",
      note: "Offline",
    },
  ])("$name", ({ known, message, note }) => {
    expect(wordsOf({ ...start, loading: false, ...known }, labels)).toEqual({ message, note });
  });
});

describe("olderOf", () => {
  const labels = { "notifications.older": "{source}: older in ntfy" };
  const of = (name: string, count: number) => Array(count).fill({ ...message, source: name });
  const sources = [source("a", "ok"), source("$& b", "ok")];

  it.each([
    {
      name: "fewer than the server keeps",
      messages: [...of("a", 49), ...of("$& b", 49)],
      want: "",
    },
    {
      name: "one source sent all the server keeps",
      messages: [...of("a", 3), ...of("$& b", 50)],
      want: "$& b: older in ntfy",
    },
    {
      name: "both did",
      messages: [...of("a", 50), ...of("$& b", 50)],
      want: "a, $& b: older in ntfy",
    },
  ])("$name", ({ messages, want }) => {
    expect(olderOf({ ...start, messages, sources }, labels)).toBe(want);
  });
});

describe("formatWhen", () => {
  const now = new Date(2026, 11, 24, 9, 30); // a Thursday

  it.each([
    { name: "earlier today", at: new Date(2026, 11, 24, 0, 5), en: "12:05 AM", pl: "00:05" },
    {
      name: "last night",
      at: new Date(2026, 11, 23, 23, 59),
      en: "Wed 11:59 PM",
      pl: "śr., 23:59",
    },
    {
      name: "six days ago",
      at: new Date(2026, 11, 18, 0, 0),
      en: "Fri 12:00 AM",
      pl: "pt., 00:00",
    },
    {
      name: "seven days ago, the same weekday as today",
      at: new Date(2026, 11, 17, 23, 59),
      en: "Dec 17, 11:59 PM",
      pl: "17 gru, 23:59",
    },
  ])("$name", ({ at, en, pl }) => {
    const plain = (s: string) => s.replace(/\s/g, " "); // Intl writes a narrow space before AM
    expect(plain(formatWhen(at, now, "en"))).toBe(en);
    expect(plain(formatWhen(at, now, "pl"))).toBe(pl);
  });
});
