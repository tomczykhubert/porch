import { describe, expect, it } from "vitest";
import { formatTable, type Metric, median, overBudget } from "./report";

describe("median", () => {
  it.each([
    { values: [], expected: Number.NaN },
    { values: [7], expected: 7 },
    { values: [3, 1, 2], expected: 2 },
    { values: [4, 1, 3, 2], expected: 2.5 },
  ])(
    "of $values is $expected (unsorted input, even count averages the middle two)",
    ({ values, expected }) => {
      expect(median(values)).toBe(expected);
    },
  );
});

describe("overBudget", () => {
  const metric = (median: number, budget?: number): Metric => ({
    name: "typing opens the palette",
    unit: "ms",
    median,
    budget,
  });

  it.each([
    { name: "a median above its budget fails", m: metric(120, 100), fails: true },
    { name: "a median equal to its budget passes", m: metric(100, 100), fails: false },
    { name: "a metric without a budget never fails", m: metric(9999), fails: false },
    { name: "a metric with no sample fails its budget", m: metric(Number.NaN, 100), fails: true },
  ])("$name", ({ m, fails }) => {
    expect(overBudget([m])).toEqual(fails ? [m] : []);
  });
});

describe("formatTable", () => {
  it("prints a Markdown table with units, rounding and a dash for what is missing", () => {
    const metrics: Metric[] = [
      { name: "typing opens the palette", unit: "ms", median: 512.4, budget: 800, target: 50 },
      { name: "requests to the server", unit: "requests", median: 3, budget: 3 },
      { name: "main.js (gzip)", unit: "bytes", median: 3966, budget: 5120 },
      { name: "load event", unit: "ms", median: Number.NaN },
    ];
    expect(formatTable(metrics)).toBe(
      [
        "| metric | median | budget | target |",
        "| --- | ---: | ---: | ---: |",
        "| typing opens the palette | 512 ms | 800 ms | 50 ms |",
        "| requests to the server | 3 | 3 | — |",
        "| main.js (gzip) | 3.9 KB | 5.0 KB | — |",
        "| load event | — | — | — |",
      ].join("\n"),
    );
  });
});
