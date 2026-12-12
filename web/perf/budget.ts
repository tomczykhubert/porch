// What the new-tab measurement (newtab.perf.ts) must stay within; CI fails above any of these.
// Set from the CI runner's own numbers (docs/architecture.md §5): times at 1.5× its median rounded
// up to 10 ms, requests at its median, the gzip size of main.js at 1.25× rounded up to 1 KB. A change
// that makes things faster lowers them in the same PR.
// Baseline 2026-12-12, before the Service Worker: typing 470 ms, tiles 472 ms, 3 requests, 3.9 KB.
export const budget = {
  typingMs: 710,
  tilesMs: 710,
  requests: 3,
  mainJsGzipBytes: 5120,
};
