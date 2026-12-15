import type { Statuses } from "./generated/api";

const SVG_NS = "http://www.w3.org/2000/svg";

const REFRESH_MS = 60_000;
/** The first refresh waits for the checks the page request started on the server. */
const FIRST_REFRESH_MS = 2_000;

/** Sets each state, with its glyph and words, on the tile status with the same key. */
export function showStatuses(statuses: Statuses, labels: Record<string, string>): void {
  for (const dot of document.querySelectorAll<HTMLElement>("[data-status-key]")) {
    const state = statuses[dot.dataset.statusKey ?? ""];
    if (!state) continue;
    dot.dataset.status = state;
    showGlyph(dot, state);
    showStatusWords(dot, labels);
  }
}

/**
 * Writes a tile status's words, for the tooltip and screen readers, from its state and whether a
 * figure of its tile is past its threshold (tile-warn, set by widgets.ts). Both scripts call it
 * after changing their half, so the words follow whichever changes last.
 */
export function showStatusWords(dot: HTMLElement, labels: Record<string, string>): void {
  const state = dot.dataset.status ?? "unknown";
  const words = labels[statusWordsKey(state, dot.closest(".tile-warn") !== null)] ?? state;
  dot.title = words;
  const text = dot.querySelector(".tile-status-text");
  if (text) text.textContent = words;
}

/**
 * The locale key of a status's words. Up with a figure past its threshold has words of its own, as
 * its glyph is the warning; down and checking say only that, as their glyphs do.
 */
export function statusWordsKey(state: string, pastThreshold: boolean): string {
  return state === "up" && pastThreshold ? "status.up_attention" : `status.${state}`;
}

/**
 * Draws the glyph of a checked state from the page's sprite. Once checked, a tile is never
 * "unknown" again (the server keeps the last result), so the "checking" dots are only ever
 * replaced, never drawn here.
 */
function showGlyph(dot: HTMLElement, state: string): void {
  const svg = dot.querySelector("svg:not(.status-warn)");
  if (!svg || state === "unknown") return;
  const use = document.createElementNS(SVG_NS, "use");
  use.setAttribute("href", `#status-${state}`);
  svg.removeAttribute("viewBox");
  svg.classList.remove("status-checking");
  svg.replaceChildren(use);
}

/**
 * Keeps the tile statuses current: shortly after load, every minute while the tab is visible, and
 * when it is shown again, also when the browser restores it from its back-forward cache. Does
 * nothing on a page without them.
 */
export function mountStatus(labels: Record<string, string>): void {
  if (!document.querySelector("[data-status-key]")) return;
  // One request at a time: a restore sends visibilitychange and pageshow together.
  let busy = false;
  const refresh = async () => {
    if (busy) return;
    busy = true;
    try {
      const res = await fetch("/api/status");
      if (res.ok) showStatuses((await res.json()) as Statuses, labels);
    } catch {
      // Offline: keep what is shown.
    } finally {
      busy = false;
    }
  };
  setTimeout(refresh, FIRST_REFRESH_MS);
  setInterval(() => {
    if (!document.hidden) void refresh();
  }, REFRESH_MS);
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible") void refresh();
  });
  // A restored page is not loaded again, and Safari may send no visibilitychange for it.
  window.addEventListener("pageshow", (event) => {
    if (event.persisted) void refresh();
  });
}
