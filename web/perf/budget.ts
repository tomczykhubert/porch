// What the new-tab measurement (newtab.perf.ts) must stay within; CI fails above any of these.
// Temporary values until the first CI baseline sets them.
export const budget = {
  typingMs: 3000,
  tilesMs: 3000,
  requests: 10,
  mainJsGzipBytes: 16384,
};
