// The arithmetic and the printout of the new-tab speed measurement (newtab.perf.ts), kept apart
// from the browser code so they can be tested on their own.

/** One measured quantity: the median over the new tabs, and what it is held to. */
export type Metric = {
  name: string;
  unit: "ms" | "requests" | "bytes";
  /** NaN when there was no sample. */
  median: number;
  /** CI fails when the median is above it. */
  budget?: number;
  /** The goal from docs/design.md, printed only. */
  target?: number;
  /** When a base commit was measured beside this checkout (`make perf PERF_BASE=…`). */
  base?: Comparison;
};

/** The same quantity measured on the base commit, and how far this checkout is from it. */
export type Comparison = {
  median: number;
  /**
   * This checkout minus the base: for times, the median of the differences between paired tabs
   * (pairedDifference); for the rest, the difference of the two values. NaN when not measured.
   */
  difference: number;
  /** CI fails when the difference is above it. */
  allowed?: number;
};

/** The median of the values: the middle one, or the mean of the middle two; NaN for none. */
export function median(values: number[]): number {
  if (values.length === 0) return Number.NaN;
  const sorted = [...values].sort((a, b) => a - b);
  const mid = Math.floor(sorted.length / 2);
  if (sorted.length % 2 === 1) return sorted[mid] as number;
  return ((sorted[mid - 1] as number) + (sorted[mid] as number)) / 2;
}

/**
 * The middle value, or the higher of the middle two; NaN for none. For counts held to an exact
 * budget: tabs that alternate below and above it (3, 5, 3, 5 against 4) cannot average into it,
 * as they would with the median, while one odd tab does not fail a run on its own.
 */
export function upperMedian(values: number[]): number {
  if (values.length === 0) return Number.NaN;
  const sorted = [...values].sort((a, b) => a - b);
  return sorted[Math.floor(sorted.length / 2)] as number;
}

/**
 * The median of the differences between paired values, `values[i] − baseValues[i]`: tab i of this
 * checkout against tab i of the base, opened next to it, so the two saw the same machine. NaN when
 * the two do not pair up.
 */
export function pairedDifference(values: number[], baseValues: number[]): number {
  if (values.length !== baseValues.length) return Number.NaN;
  return median(values.map((value, i) => value - (baseValues[i] as number)));
}

/**
 * The metrics whose median is above their budget. A metric with no sample fails its budget: a
 * measurement that did not happen must not pass as fast.
 */
export function overBudget(metrics: Metric[]): Metric[] {
  return metrics.filter(
    (m) =>
      m.budget !== undefined && (Number.isNaN(m.median) || asPrinted(m.median, m.unit) > m.budget),
  );
}

/** The metrics further above the base than they are allowed to be; no difference fails too. */
export function slowerThanAllowed(metrics: Metric[]): Metric[] {
  return metrics.filter(
    (m) =>
      m.base?.allowed !== undefined && !(asPrinted(m.base.difference, m.unit) <= m.base.allowed),
  );
}

/** What a run comes to: the lines that fail it, and the lines only printed. */
export type Verdict = { failures: string[]; notes: string[] };

/**
 * One line per metric over its budget or slower than the base by more than allowed. A time over
 * its budget while the base, measured beside it, is over the same budget is put down to a slow
 * runner: a note, not a failure. Unless `strictBudgets` (on main): there the budgets hold whatever
 * the base measured, which is what catches the slow creep each change's allowance lets through.
 */
export function verdict(metrics: Metric[], baseName: string, strictBudgets: boolean): Verdict {
  const over = overBudget(metrics);
  const runnerOver = strictBudgets ? [] : over.filter(baseOverBudgetToo);
  return {
    failures: [
      ...over.filter((m) => !runnerOver.includes(m)).map(overBudgetLine),
      ...slowerThanAllowed(metrics).map((m) => slowerLine(m, baseName)),
    ],
    notes: runnerOver.map(
      (m) =>
        `${m.name}: runner over budget on both sides (${baseName} ` +
        `${formatValue(m.base?.median, m.unit)}, PR ${formatValue(m.median, m.unit)}, ` +
        `budget ${formatValue(m.budget, m.unit)})`,
    ),
  };
}

/** The verdict, to print under the table: a Markdown list of notes, then failures; or nothing. */
export function formatVerdict({ failures, notes }: Verdict): string {
  const lines = [...notes.map((n) => `- Note: ${n}`), ...failures.map((f) => `- Failed: ${f}`)];
  return lines.length === 0 ? "" : `\n\n${lines.join("\n")}`;
}

/**
 * Whether the base is over the same budget. Only for times, which depend on the runner; counts and
 * sizes do not, so they are never put down to it.
 */
function baseOverBudgetToo(m: Metric): boolean {
  if (m.unit !== "ms" || m.base === undefined || m.budget === undefined) return false;
  return asPrinted(m.base.median, m.unit) > m.budget;
}

function overBudgetLine(m: Metric): string {
  if (Number.isNaN(m.median)) return `${m.name}: not measured`;
  return `${m.name}: ${formatValue(m.median, m.unit)}, budget ${formatValue(m.budget, m.unit)}`;
}

function slowerLine(m: Metric, baseName: string): string {
  const { difference, allowed } = m.base as Comparison;
  if (Number.isNaN(difference)) return `${m.name}: not compared with ${baseName}`;
  return (
    `${m.name}: ${formatValue(difference, m.unit)} slower than ${baseName} ` +
    `(median of the paired tabs' differences), allowed ${formatValue(allowed, m.unit)}`
  );
}

/**
 * A value as the table prints it, for the checks, so that a check and its printout never disagree:
 * times in whole milliseconds (40.4 ms is printed, and passes, as 40 ms against 40 ms).
 */
function asPrinted(value: number, unit: Metric["unit"]): number {
  return unit === "ms" ? Math.round(value) : value;
}

/** The metrics as a Markdown table, readable both in a terminal and in a PR. */
export function formatTable(metrics: Metric[]): string {
  const rows = metrics.map((m) => [
    m.name,
    formatValue(m.median, m.unit),
    formatValue(m.budget, m.unit),
    formatValue(m.target, m.unit),
  ]);
  return markdownTable(["metric", "median", "budget", "target"], rows);
}

/** The metrics beside the base's, as a Markdown table with a line saying what the difference is. */
export function formatComparison(metrics: Metric[], baseName: string): string {
  const rows = metrics.map((m) => [
    m.name,
    formatValue(m.base?.median, m.unit),
    formatValue(m.median, m.unit),
    formatDifference(m.base?.difference, m.unit),
    formatDifference(m.base?.allowed, m.unit),
    formatValue(m.budget, m.unit),
  ]);
  const table = markdownTable(
    ["metric", baseName, "PR", `PR − ${baseName}`, "allowed", "budget"],
    rows,
  );
  return (
    `${table}\n\nFor times, PR − ${baseName} is the median of the differences between paired ` +
    "tabs, not the difference of the two medians."
  );
}

function markdownTable(header: string[], rows: string[][]): string {
  const align = header.map((_, i) => (i === 0 ? "---" : "---:"));
  return [header, align, ...rows].map((cells) => `| ${cells.join(" | ")} |`).join("\n");
}

function formatValue(value: number | undefined, unit: Metric["unit"]): string {
  if (value === undefined || Number.isNaN(value)) return "—";
  switch (unit) {
    case "ms":
      return `${Math.round(value)} ms`;
    case "bytes":
      return `${(value / 1024).toFixed(1)} KB`;
    case "requests":
      return `${Math.round(value)}`;
  }
}

/** A difference with its sign: "+47 ms", "−1 ms", and no sign when it rounds to zero. */
function formatDifference(value: number | undefined, unit: Metric["unit"]): string {
  if (value === undefined || Number.isNaN(value)) return "—";
  const size = formatValue(Math.abs(value), unit);
  if (size === formatValue(0, unit)) return size;
  return `${value > 0 ? "+" : "−"}${size}`;
}
