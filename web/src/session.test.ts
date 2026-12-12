import { describe, expect, it } from "vitest";
import { type Answer, checkDelay, verdict } from "./session";

describe("checkDelay", () => {
  it.each([
    { name: "never checked: now", now: 10_000, lastStart: undefined, delay: 0 },
    { name: "6 s since the last check: now", now: 10_000, lastStart: 4_000, delay: 0 },
    { name: "exactly the interval: now", now: 10_000, lastStart: 5_000, delay: 0 },
    {
      name: "2 s since the last check: at the end of the window, not dropped",
      now: 10_000,
      lastStart: 8_000,
      delay: 3_000,
    },
    {
      name: "at the same moment: a whole interval later",
      now: 10_000,
      lastStart: 10_000,
      delay: 5_000,
    },
  ])("$name", ({ now, lastStart, delay }) => {
    expect(checkDelay(now, lastStart)).toBe(delay);
  });
});

describe("verdict", () => {
  const response = (status: number, user?: string, type: ResponseType = "basic"): Answer => ({
    kind: "response",
    type,
    status,
    user,
  });

  it.each<{ name: string; answer: Answer; result: "stay" | "leave" }>([
    { name: "the same user", answer: response(200, "aaaa"), result: "stay" },
    { name: "another account in this browser", answer: response(200, "bbbb"), result: "leave" },
    {
      name: "a 200 that is not Porch's (a proxy's login page)",
      answer: response(200),
      result: "leave",
    },
    { name: "a login redirect", answer: response(0, undefined, "opaqueredirect"), result: "leave" },
    { name: "a 401", answer: response(401), result: "leave" },
    { name: "a 403", answer: response(403), result: "leave" },
    { name: "a server error, not a logout", answer: response(500), result: "stay" },
    { name: "a proxy error, not a logout", answer: response(502), result: "stay" },
    { name: "offline, not a logout", answer: { kind: "network-error" }, result: "stay" },
  ])("$name: $result", ({ answer, result }) => {
    expect(verdict(answer, "aaaa")).toBe(result);
  });
});
