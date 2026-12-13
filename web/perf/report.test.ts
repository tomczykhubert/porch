import { describe, expect, it } from "vitest";
import {
  formatComparison,
  formatTable,
  formatVerdict,
  type Metric,
  median,
  overBudget,
  pairedDifference,
  slowerThanAllowed,
  upperMedian,
  verdict,
} from "./report";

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

describe("upperMedian", () => {
  it.each([
    { values: [], expected: Number.NaN },
    { values: [4], expected: 4 },
    { values: [5, 3, 4], expected: 4 },
    { values: [3, 5, 3, 5], expected: 5 },
    { values: [4, 4, 5, 4], expected: 4 },
  ])("of $values is $expected (the higher of the middle two)", ({ values, expected }) => {
    expect(upperMedian(values)).toBe(expected);
  });

  it("lets no count that alternates around its budget pass: 3, 5, 3, 5 fails against 4", () => {
    const requests: Metric = {
      name: "requests to the server",
      unit: "requests",
      median: upperMedian([3, 5, 3, 5]),
      budget: 4,
    };
    expect(overBudget([requests])).toEqual([requests]);
  });
});

describe("pairedDifference", () => {
  it.each([
    {
      name: "is the median of the tab-by-tab differences",
      values: [10, 50, 30],
      base: [5, 10, 30],
      expected: 5,
    },
    {
      name: "is negative when this checkout is faster",
      values: [90, 95],
      base: [100, 100],
      expected: -7.5,
    },
    {
      name: "follows the pairs, not the two medians",
      values: [100, 20, 30],
      base: [90, 10, 60],
      expected: 10,
    },
    { name: "is NaN when the two do not pair up", values: [1, 2], base: [1], expected: Number.NaN },
    { name: "is NaN with no tabs", values: [], base: [], expected: Number.NaN },
  ])("$name", ({ values, base, expected }) => {
    expect(pairedDifference(values, base)).toBe(expected);
  });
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

describe("slowerThanAllowed", () => {
  const metric = (difference: number, allowed?: number): Metric => ({
    name: "typing opens the palette",
    unit: "ms",
    median: 100,
    base: { median: 90, difference, allowed },
  });

  it.each([
    { name: "a difference above what is allowed fails", m: metric(41, 40), fails: true },
    { name: "a difference equal to what is allowed passes", m: metric(40, 40), fails: false },
    { name: "being faster than the base passes", m: metric(-60, 40), fails: false },
    { name: "a difference that was not measured fails", m: metric(Number.NaN, 40), fails: true },
    { name: "a metric with nothing allowed never fails", m: metric(500), fails: false },
    {
      name: "a metric measured without a base never fails",
      m: { name: "tiles on screen", unit: "ms", median: 100 } as Metric,
      fails: false,
    },
  ])("$name", ({ m, fails }) => {
    expect(slowerThanAllowed([m])).toEqual(fails ? [m] : []);
  });
});

describe("verdict", () => {
  it("says, one line each, what is over its budget and what is slower than allowed", () => {
    const metrics: Metric[] = [
      {
        name: "typing opens the palette",
        unit: "ms",
        median: 141,
        budget: 180,
        base: { median: 92, difference: 47.4, allowed: 40 },
      },
      {
        name: "tiles on screen",
        unit: "ms",
        median: Number.NaN,
        budget: 190,
        base: { median: 104, difference: Number.NaN, allowed: 40 },
      },
      { name: "requests to the server", unit: "requests", median: 5, budget: 4 },
      { name: "load event", unit: "ms", median: 133, base: { median: 98, difference: 35 } },
    ];
    expect(verdict(metrics, "main", false)).toEqual({
      failures: [
        "tiles on screen: not measured",
        "requests to the server: 5, budget 4",
        "typing opens the palette: 47 ms slower than main (median of the paired tabs' differences), allowed 40 ms",
        "tiles on screen: not compared with main",
      ],
      notes: [],
    });
  });

  const typing = (prMedian: number, baseMedian: number): Metric => ({
    name: "typing opens the palette",
    unit: "ms",
    median: prMedian,
    budget: 180,
    base: { median: baseMedian, difference: prMedian - baseMedian, allowed: 40 },
  });
  const requests = (prMedian: number, baseMedian: number): Metric => ({
    name: "requests to the server",
    unit: "requests",
    median: prMedian,
    budget: 4,
    base: { median: baseMedian, difference: prMedian - baseMedian },
  });
  const overBoth =
    "typing opens the palette: runner over budget on both sides (main 186 ms, PR 190 ms, budget 180 ms)";

  it.each([
    {
      name: "a time over budget while the base is within it fails",
      m: typing(190, 170),
      strict: false,
      failures: ["typing opens the palette: 190 ms, budget 180 ms"],
      notes: [],
    },
    {
      name: "a time over budget on both sides is the runner's: a note",
      m: typing(190, 186),
      strict: false,
      failures: [],
      notes: [overBoth],
    },
    {
      name: "on main a time over budget fails even when the base is over it too",
      m: typing(190, 186),
      strict: true,
      failures: ["typing opens the palette: 190 ms, budget 180 ms"],
      notes: [],
    },
    {
      name: "a time over budget fails when the base has no sample",
      m: typing(190, Number.NaN),
      strict: false,
      failures: [
        "typing opens the palette: 190 ms, budget 180 ms",
        "typing opens the palette: not compared with main",
      ],
      notes: [],
    },
    {
      name: "requests over budget fail even when the base is over too: they do not depend on the runner",
      m: requests(5, 5),
      strict: false,
      failures: ["requests to the server: 5, budget 4"],
      notes: [],
    },
    {
      name: "a difference that prints as the allowance passes (40.4 against 40)",
      m: typing(140.4, 100),
      strict: false,
      failures: [],
      notes: [],
    },
    {
      name: "a difference that prints above the allowance fails, as printed (40.6 against 40)",
      m: typing(140.6, 100),
      strict: false,
      failures: [
        "typing opens the palette: 41 ms slower than main (median of the paired tabs' differences), allowed 40 ms",
      ],
      notes: [],
    },
    {
      name: "a time that prints as its budget passes (180.4 against 180)",
      m: typing(180.4, 170),
      strict: false,
      failures: [],
      notes: [],
    },
  ])("$name", ({ m, strict, failures, notes }) => {
    expect(verdict([m], "main", strict)).toEqual({ failures, notes });
  });

  it("is empty when everything is within its limits", () => {
    const metrics: Metric[] = [
      {
        name: "typing opens the palette",
        unit: "ms",
        median: 100,
        budget: 180,
        base: { median: 95, difference: 3, allowed: 40 },
      },
    ];
    expect(verdict(metrics, "main", true)).toEqual({ failures: [], notes: [] });
  });
});

describe("formatVerdict", () => {
  it.each([
    {
      name: "is empty when nothing failed and nothing is noted",
      failures: [],
      notes: [],
      text: "",
    },
    {
      name: "lists the notes, then the failures, under the table",
      failures: ["requests to the server: 5, budget 4"],
      notes: ["tiles on screen: runner over budget on both sides"],
      text: "\n\n- Note: tiles on screen: runner over budget on both sides\n- Failed: requests to the server: 5, budget 4",
    },
  ])("$name", ({ failures, notes, text }) => {
    expect(formatVerdict({ failures, notes })).toBe(text);
  });
});

describe("formatComparison", () => {
  it("prints both sides, the signed difference, what is allowed and the budget", () => {
    const metrics: Metric[] = [
      {
        name: "typing opens the palette",
        unit: "ms",
        median: 141,
        budget: 180,
        target: 50,
        base: { median: 92, difference: 47, allowed: 40 },
      },
      {
        name: "tiles on screen",
        unit: "ms",
        median: 103,
        budget: 190,
        base: { median: 104, difference: -1.2, allowed: 40 },
      },
      { name: "load event", unit: "ms", median: 98, base: { median: 98, difference: 0.3 } },
      {
        name: "requests to the server",
        unit: "requests",
        median: 4,
        budget: 4,
        base: { median: 4, difference: 0 },
      },
      {
        name: "main.js (gzip)",
        unit: "bytes",
        median: 5837,
        budget: 7168,
        base: { median: 5735, difference: 102 },
      },
      {
        name: "figures on screen",
        unit: "ms",
        median: Number.NaN,
        base: { median: 271, difference: Number.NaN },
      },
    ];
    expect(formatComparison(metrics, "origin/main")).toBe(
      [
        "| metric | origin/main | PR | PR − origin/main | allowed | budget |",
        "| --- | ---: | ---: | ---: | ---: | ---: |",
        "| typing opens the palette | 92 ms | 141 ms | +47 ms | +40 ms | 180 ms |",
        "| tiles on screen | 104 ms | 103 ms | −1 ms | +40 ms | 190 ms |",
        "| load event | 98 ms | 98 ms | 0 ms | — | — |",
        "| requests to the server | 4 | 4 | 0 | — | 4 |",
        "| main.js (gzip) | 5.6 KB | 5.7 KB | +0.1 KB | — | 7.0 KB |",
        "| figures on screen | 271 ms | — | — | — | — |",
        "",
        "For times, PR − origin/main is the median of the differences between paired tabs, not the difference of the two medians.",
      ].join("\n"),
    );
  });
});
