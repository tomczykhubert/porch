// What the new-tab measurement (newtab.perf.ts) must stay within; CI fails above any of these.
// CI compares each change with main first (slowerThanBase below); these absolute budgets are the
// backstop against slow creep that each change's allowance lets through. On a PR a time over its
// budget is put down to the runner when main, measured beside it, is over too; on main the budgets
// hold regardless (report.ts, verdict).
// Set from the CI runner's own numbers (docs/design.md §9): times at its median + 100 ms rounded up
// to 10 ms, requests at its median, the gzip size of main.js at 1.25× rounded up to 1 KB. A change
// that makes things faster lowers them in the same PR.
// Baseline 2026-12-12, before the Service Worker: typing 470 ms, tiles 472 ms, 3 requests, 3.9 KB.
// With the Service Worker (#28): typing 71 ms, tiles 82 ms, 2 requests (the page refreshed in the
// background and the browser's check for a new worker), 4.0 KB.
// With the session check (#29): typing 88 ms, tiles 84 ms, 3 requests (one more: /api/session), 4.5 KB.
// With widgets (#34) and the session check's leave reason (#92): 5138 B of main.js, past the 5 KB
// budget, which the rule then sets to 7 KB.
// Figures never in the cached page (#99): 4 requests (one more: /api/widgets at load), 5.6 KB; the
// measured page now has the e2e widgets with their figures, and "figures on screen" is printed.
// Icons on the measured page (#131): 4 requests, unchanged. They move typing by about one frame
// (~15 ms locally): the probe's own key presses (every 10 ms from the start) make Chromium draw a
// frame before it handles the remaining loaded files, so main.js runs a frame later in about half
// the tabs. Without key presses SVG and PNG icons are the same (script ready ~16-17 ms). On CI the
// spread between runs (61-142 ms without icons) hides it; the budgets stay (#135, docs/design.md
// §9; a steadier check is #145).
// Icons per theme (#128): a pair on the measured page, 4 requests, unchanged; a pair costs about
// what a plain icon does.
export const budget = {
  typingMs: 180,
  tilesMs: 190,
  requests: 4,
  mainJsGzipBytes: 7168,
};

// How much slower than the base commit (main, in CI) a change may make a new tab: the median of the
// differences between paired tabs, over 30 pairs measured side by side (docs/design.md §9). At
// least the largest difference measured between identical builds over 10 or more CI runs plus half
// of it, rounded up to 5 ms.
// #145: 40 ms. Identical builds in a Linux container with one CPU: largest +18 over 6 runs (a
// bootstrap's 99.9th percentile +37 typing, +38 tiles). On CI, 12 runs: typing −9…+20, tiles
// −6…+16, so the rule asks for at least 30; 30 would have needed them under about 15.
export const slowerThanBase = {
  typingMs: 40,
  tilesMs: 40,
};
