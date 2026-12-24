import { describe, expect, it } from "vitest";
import type { Notification } from "./generated/api";
import { stillHidden, withHidden } from "./hiding";

const now = 1_800_000_000;
const DAY = 24 * 60 * 60;
const message = (key: string, expires?: number): Notification => ({
  key,
  source: "Home",
  time: now,
  title: key,
  message: "",
  priority: 3,
  ...(expires === undefined ? {} : { expires }),
});

describe("withHidden", () => {
  it("keeps a message's key until it expires, or for 30 days when that is not known", () => {
    expect(withHidden({ a: now + 1 }, [message("b", now + 2), message("c")], now)).toEqual({
      a: now + 1,
      b: now + 2,
      c: now + 30 * DAY,
    });
  });
});

describe("stillHidden", () => {
  it.each([
    { name: "keeps a key until then", until: now + 1, messages: [], want: { a: now + 1 } },
    { name: "drops it then", until: now, messages: [], want: {} },
    {
      name: "keeps it as long as an update of the message lasts",
      until: now + 1,
      messages: [message("a", now + DAY)],
      want: { a: now + DAY },
    },
    {
      name: "and not less than before",
      until: now + 30 * DAY,
      messages: [message("a")],
      want: { a: now + 30 * DAY },
    },
    {
      name: "keeps it past its expiry while the page still lists the message",
      until: now - 1,
      messages: [message("a", now - 1)],
      want: { a: now - 1 },
    },
    {
      name: "also when the message never says when it expires",
      until: now - 1,
      messages: [message("a")],
      want: { a: now - 1 },
    },
    {
      name: "and drops it once the page no longer lists it",
      until: now - 1,
      messages: [message("b", now + DAY)],
      want: {},
    },
    {
      name: "does not hide a message sent after the key was dropped",
      until: now - 1,
      messages: [message("a", now + DAY)],
      want: {},
    },
    {
      name: "keeps nothing of the messages shown",
      until: now + 1,
      messages: [message("b")],
      want: { a: now + 1 },
    },
  ])("$name", ({ until, messages, want }) => {
    expect(stillHidden({ a: until }, messages, now)).toEqual(want);
  });

  it("drops what is not a time, whoever wrote it", () => {
    const stored = JSON.parse('{"a":"soon","b":null,"c":{}}');
    expect(stillHidden(stored, [], now)).toEqual({});
  });
});
