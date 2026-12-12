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
 * The metrics whose median is above their budget. A metric with no sample fails its budget: a
 * measurement that did not happen must not pass as fast.
 */
export function overBudget(metrics: Metric[]): Metric[] {
  return metrics.filter(
    (m) => m.budget !== undefined && (Number.isNaN(m.median) || m.median > m.budget),
  );
}

/** The metrics as a Markdown table, readable both in a terminal and in a PR. */
export function formatTable(metrics: Metric[]): string {
  const rows = metrics.map((m) => [
    m.name,
    formatValue(m.median, m.unit),
    formatValue(m.budget, m.unit),
    formatValue(m.target, m.unit),
  ]);
  return [["metric", "median", "budget", "target"], ["---", "---:", "---:", "---:"], ...rows]
    .map((cells) => `| ${cells.join(" | ")} |`)
    .join("\n");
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
