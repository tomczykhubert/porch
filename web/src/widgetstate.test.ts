import { describe, expect, it } from "vitest";
import type { Widget, WidgetField } from "./generated/api";
import {
  type Answer,
  askDue,
  atRoundStart,
  figuresPending,
  KEEP_MS,
  menuRows,
  nextView,
  pastThreshold,
  placeholderOf,
  REFRESH_MS,
  RETRY_MS,
  ROUND_TIMEOUT_MS,
  roundStep,
  type WidgetView,
} from "./widgetstate";

const NOW = 1_000_000;
const KEY = "k1";

const photos: WidgetField = { label: "photos", value: "3527", unit: "" };
const disk: WidgetField = {
  label: "disk",
  value: "96",
  unit: "%",
  bar: 0.961,
  warn: true,
  warnText: "almost full",
};
const placeholders: WidgetField[] = [
  { label: "photos", value: "–", unit: "" },
  { label: "disk", value: "–", unit: "%", bar: 0 },
];

const pagePlaceholder: WidgetView = { state: "pending" };
const figuresAgo = (ms: number): WidgetView => ({
  state: "ok",
  fields: [photos, disk],
  at: NOW - ms,
});
const answer = (widget?: Widget): Answer => ({
  kind: "answer",
  body: widget ? { [KEY]: widget } : {},
});
const fresh = answer({ state: "ok", fields: [photos, disk] });
const pending = answer({ state: "pending" });

describe("nextView", () => {
  it.each<{ name: string; shown: WidgetView; answer: Answer; want: WidgetView }>([
    {
      name: "the first figures replace the page's placeholder",
      shown: pagePlaceholder,
      answer: fresh,
      want: { state: "ok", fields: [photos, disk], at: NOW },
    },
    {
      name: "pending keeps the page's placeholder",
      shown: pagePlaceholder,
      answer: pending,
      want: { state: "pending" },
    },
    {
      name: "pending keeps figures received a minute ago",
      shown: figuresAgo(60_000),
      answer: pending,
      want: figuresAgo(60_000),
    },
    {
      name: "pending blanks figures received three minutes ago in place",
      shown: figuresAgo(180_000),
      answer: pending,
      want: { state: "pending", fields: placeholders },
    },
    {
      name: "on the first load, a network error says offline at once",
      shown: pagePlaceholder,
      answer: { kind: "network-error" },
      want: { state: "offline" },
    },
    {
      name: "on a refresh, a network error keeps figures received a minute ago",
      shown: figuresAgo(60_000),
      answer: { kind: "network-error" },
      want: figuresAgo(60_000),
    },
    {
      name: "a network error says offline over figures older than two minutes",
      shown: figuresAgo(KEEP_MS),
      answer: { kind: "network-error" },
      want: { state: "offline", fields: placeholders },
    },
    {
      name: "ten seconds without an answer means no data",
      shown: pagePlaceholder,
      answer: { kind: "timeout" },
      want: { state: "unavailable" },
    },
    {
      name: "ten seconds without an answer keeps figures received a minute ago",
      shown: figuresAgo(60_000),
      answer: { kind: "timeout" },
      want: figuresAgo(60_000),
    },
    {
      name: "a refused answer means no data",
      shown: pagePlaceholder,
      answer: { kind: "refused" },
      want: { state: "unavailable" },
    },
    {
      name: "the server's no data blanks the figures under the message",
      shown: figuresAgo(10_000),
      answer: answer({ state: "unavailable" }),
      want: { state: "unavailable", fields: placeholders },
    },
    {
      name: "a widget the server no longer lists has no data",
      shown: figuresAgo(10_000),
      answer: answer(),
      want: { state: "unavailable", fields: placeholders },
    },
    {
      name: "offline recovers with the next figures",
      shown: { state: "offline" },
      answer: fresh,
      want: { state: "ok", fields: [photos, disk], at: NOW },
    },
    {
      name: "after no data, pending shows the placeholders again",
      shown: { state: "unavailable", fields: placeholders },
      answer: pending,
      want: { state: "pending", fields: placeholders },
    },
    {
      name: "a clock set backwards keeps the figures",
      shown: figuresAgo(-3_600_000),
      answer: { kind: "network-error" },
      want: figuresAgo(-3_600_000),
    },
  ])("$name", ({ shown, answer, want }) => {
    expect(nextView(shown, answer, KEY, NOW)).toEqual(want);
  });
});

describe("atRoundStart", () => {
  it.each<{ name: string; shown: WidgetView; want: WidgetView }>([
    {
      name: "figures received a minute ago stay while the round asks",
      shown: figuresAgo(60_000),
      want: figuresAgo(60_000),
    },
    {
      name: "figures two minutes old give way to placeholders before any answer",
      shown: figuresAgo(KEEP_MS),
      want: { state: "pending", fields: placeholders },
    },
    {
      name: "figures hours old, on a tab shown again, give way to placeholders",
      shown: figuresAgo(5 * 3_600_000),
      want: { state: "pending", fields: placeholders },
    },
    {
      name: "a clock set backwards keeps the figures",
      shown: figuresAgo(-3_600_000),
      want: figuresAgo(-3_600_000),
    },
    { name: "the page's placeholder stays", shown: pagePlaceholder, want: pagePlaceholder },
    {
      name: "no data stays until an answer says otherwise",
      shown: { state: "unavailable", fields: placeholders },
      want: { state: "unavailable", fields: placeholders },
    },
    {
      name: "offline stays until an answer says otherwise",
      shown: { state: "offline" },
      want: { state: "offline" },
    },
  ])("$name", ({ shown, want }) => {
    expect(atRoundStart(shown, NOW)).toEqual(want);
  });
});

describe("roundStep", () => {
  it.each<{ name: string; answer: Answer; elapsed: number; want: string }>([
    { name: "fresh figures end the round", answer: fresh, elapsed: 0, want: "done" },
    { name: "no data ends the round", answer: { kind: "refused" }, elapsed: 0, want: "done" },
    { name: "offline ends the round", answer: { kind: "network-error" }, elapsed: 0, want: "done" },
    { name: "pending at once asks again", answer: pending, elapsed: 0, want: "retry" },
    { name: "pending at 7.9 s asks again", answer: pending, elapsed: 7_900, want: "retry" },
    {
      name: "pending at 8 s gives up: no retry could be answered in the round",
      answer: pending,
      elapsed: ROUND_TIMEOUT_MS - RETRY_MS,
      want: "give-up",
    },
    { name: "a clock set backwards asks again", answer: pending, elapsed: -60_000, want: "retry" },
  ])("$name", ({ answer, elapsed, want }) => {
    expect(roundStep(figuresPending(answer), NOW - elapsed, NOW)).toBe(want);
  });

  it("allows at most four retries in a round", () => {
    let retries = 0;
    for (let t = 0; roundStep(figuresPending(pending), 0, t) === "retry"; t += RETRY_MS) retries++;
    expect(retries).toBe(4);
  });
});

describe("placeholderOf", () => {
  it("keeps labels, units and the bar track, and drops values and warnings", () => {
    expect(placeholderOf([photos, disk])).toEqual(placeholders);
  });
});

describe("pastThreshold", () => {
  it.each<{ what: string; view: WidgetView; warns: boolean }>([
    { what: "figures, one past its threshold", view: figuresAgo(0), warns: true },
    { what: "figures, none past", view: { state: "ok", fields: [photos], at: NOW }, warns: false },
    { what: "the page's placeholder", view: pagePlaceholder, warns: false },
    {
      what: "placeholders while pending",
      view: { state: "pending", fields: placeholders },
      warns: false,
    },
    { what: "no data", view: { state: "unavailable", fields: placeholders }, warns: false },
    { what: "offline", view: { state: "offline", fields: placeholders }, warns: false },
  ])("$what: warns $warns", ({ view, warns }) => {
    expect(pastThreshold(view)).toBe(warns);
  });
});

describe("menuRows", () => {
  it.each<{ what: string; view: WidgetView; rows: WidgetField[] }>([
    { what: "figures", view: figuresAgo(0), rows: [photos, disk] },
    { what: "nothing yet", view: pagePlaceholder, rows: [] },
    {
      what: "the last figures' placeholders while pending",
      view: { state: "pending", fields: placeholders },
      rows: placeholders,
    },
    { what: "no data", view: { state: "unavailable", fields: placeholders }, rows: [] },
    { what: "offline", view: { state: "offline", fields: placeholders }, rows: [] },
  ])("$what", ({ view, rows }) => {
    expect(menuRows(view)).toEqual(rows);
  });
});

describe("askDue", () => {
  it.each([
    { what: "never asked", last: -Infinity, now: NOW, always: false, due: true },
    { what: "asked a moment ago", last: NOW - 1, now: NOW, always: false, due: false },
    { what: "asked a refresh ago", last: NOW - REFRESH_MS, now: NOW, always: false, due: true },
    { what: "a refresh, asked a moment ago", last: NOW - 1, now: NOW, always: true, due: true },
  ])("$what: $due", ({ last, now, always, due }) => {
    expect(askDue(last, now, always)).toBe(due);
  });
});
