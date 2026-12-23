// What the new-tab measurement (newtab.perf.ts) must stay within; CI fails above any of these.
// They catch the slow creep that each change's allowance (slowerThanBase) lets through.
// Set from the CI runner's numbers: times at its median + 100 ms rounded up to 10 ms, requests at
// its median, main.js at 1.25× main's gzip size rounded up to 1 KB. A faster change lowers them.
// main.js's budget stops a sudden jump; when main has grown step by step to it, it is re-derived.
export const budget = {
  typingMs: 180,
  tilesMs: 190,
  requests: 4,
  mainJsGzipBytes: 13312,
};

// How much slower than the base commit a change may make a new tab: the median of the differences
// between paired tabs (docs/development/decisions/testing.md). At least 1.5× the largest difference
// measured between identical builds over many CI runs, rounded up to 5 ms, with room for the tail
// those runs cannot show.
export const slowerThanBase = {
  typingMs: 40,
  tilesMs: 40,
};
