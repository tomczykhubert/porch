import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { round } from "./rounds";
import { barWidth } from "./widgets";
import { type Answer, figuresPending } from "./widgetstate";

describe("barWidth", () => {
  it.each([
    { bar: 0.1205, width: "12.05%" },
    { bar: 0.961, width: "96.10%" },
    { bar: 0, width: "0.00%" },
    { bar: 1, width: "100.00%" },
  ])("$bar fills $width of the bar, as the server writes it", ({ bar, width }) => {
    expect(barWidth(bar)).toBe(width);
  });
});

describe("round", () => {
  const pending: Answer = { kind: "answer", body: { k1: { state: "pending" } } };
  const fresh: Answer = {
    kind: "answer",
    body: { k1: { state: "ok", fields: [{ label: "photos", value: "3527", unit: "" }] } },
  };

  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it("asks again 2 s after pending, and stops at the figures", async () => {
    const answers = [pending, fresh];
    const asked: number[] = [];
    const ask = async () => {
      asked.push(Date.now());
      return answers.shift() ?? fresh;
    };
    const applied: Answer[] = [];
    const start = Date.now();
    const done = round(ask, figuresPending, (a) => applied.push(a));
    await vi.runAllTimersAsync();
    await done;
    expect(asked.map((t) => t - start)).toEqual([0, 2_000]);
    expect(applied).toEqual([pending, fresh]);
  });

  it("asks at most four times again, then says the round got no figures", async () => {
    const ask = vi.fn(async () => pending);
    const applied: Answer[] = [];
    const done = round(ask, figuresPending, (a) => applied.push(a));
    await vi.runAllTimersAsync();
    await done;
    expect(ask).toHaveBeenCalledTimes(5);
    expect(applied.at(-1)).toEqual({ kind: "timeout" });
  });

  it("aborts a request still open after 10 s", async () => {
    const ask = (signal: AbortSignal) =>
      new Promise<Answer>((resolve) => {
        signal.addEventListener("abort", () => resolve({ kind: "timeout" }));
      });
    const applied: Answer[] = [];
    const start = Date.now();
    const done = round(ask, figuresPending, (a) => applied.push(a));
    await vi.runAllTimersAsync();
    await done;
    expect(Date.now() - start).toBe(10_000);
    expect(applied).toEqual([{ kind: "timeout" }]);
  });
});
