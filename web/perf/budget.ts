// What the new-tab measurement (newtab.perf.ts) must stay within; CI fails above any of these.
// CI also compares each change with main (slowerThanBase); these absolute budgets catch the slow
// creep that each change's allowance lets through (report.ts, verdict).
// Set from the CI runner's own numbers: times at its median + 100 ms rounded up to 10 ms, requests
// at its median, the gzip size of main.js at 1.25× rounded up to 1 KB. A change that makes things
// faster lowers them in the same PR. Why these rules: docs/design.md §9.
export const budget = {
  typingMs: 180,
  tilesMs: 190,
  requests: 4,
  mainJsGzipBytes: 7168,
};

// How much slower than the base commit (main, in CI) a change may make a new tab: the median of the
// differences between paired tabs, over 30 pairs measured side by side (docs/design.md §9). At
// least the largest difference measured between identical builds over 10 or more CI runs plus half
// of it, rounded up to 5 ms; 40 rather than 30 leaves room for the tail a dozen runs cannot show.
// Evidence: docs/design.md §9.
export const slowerThanBase = {
  typingMs: 40,
  tilesMs: 40,
};
