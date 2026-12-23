import type { SearchItem, Statuses } from "./generated/api";

const SVG_NS = "http://www.w3.org/2000/svg";

const REFRESH_MS = 60_000;
/** The first refresh waits for the checks the page request started on the server. */
const FIRST_REFRESH_MS = 2_000;

/** The last answer of /api/status, and the stand-ins of tiles off the page that it also goes to. */
let latest: Statuses = {};
const standIns: ParentNode[] = [];

/**
 * Keeps the status in a stand-in of a tile that is off the page current too: the preview pane
 * shows it (standin.ts).
 */
export function followStatuses(standIn: ParentNode, labels: Record<string, string>): void {
  standIns.push(standIn);
  showStatuses(latest, labels, standIn);
}

/**
 * An app's latest status: the last answer of /api/status, else the one the page came with, on its
 * search item for a tile off the page or on its tile.
 */
export function statusOf(item: SearchItem): string | undefined {
  const key = item.statusKey;
  if (!key) return undefined;
  return (
    latest[key] ??
    item.status ??
    document.querySelector<HTMLElement>(`[data-status-key="${key}"]`)?.dataset.status
  );
}

function showStatuses(statuses: Statuses, labels: Record<string, string>, root: ParentNode): void {
  for (const dot of root.querySelectorAll<HTMLElement>("[data-status-key]")) {
    const state = statuses[dot.dataset.statusKey ?? ""];
    if (!state) continue;
    dot.dataset.status = state;
    showGlyph(dot, state);
    showStatusWords(dot, labels);
  }
}

/**
 * The words, for the tooltip and screen readers, follow the state and tile-warn (set by
 * widgets.ts). Both scripts call this after changing their half.
 */
export function showStatusWords(dot: HTMLElement, labels: Record<string, string>): void {
  const state = dot.dataset.status ?? "unknown";
  const words = labels[statusWordsKey(state, dot.closest(".tile-warn") !== null)] ?? state;
  dot.title = words;
  const text = dot.querySelector(".tile-status-text");
  if (text) text.textContent = words;
}

/** Up with a figure past its threshold has words of its own, as its glyph is the warning. */
export function statusWordsKey(state: string, pastThreshold: boolean): string {
  return state === "up" && pastThreshold ? "status.up_attention" : `status.${state}`;
}

/**
 * Never draws the "checking" dots: once checked, a tile is never "unknown" again (the server keeps
 * the last result).
 */
export function showGlyph(dot: HTMLElement, state: string): void {
  const svg = dot.querySelector("svg:not(.status-warn)");
  if (!svg || state === "unknown") return;
  const use = document.createElementNS(SVG_NS, "use");
  use.setAttribute("href", `#status-${state}`);
  svg.removeAttribute("viewBox");
  svg.classList.remove("status-checking");
  svg.replaceChildren(use);
}

/** Every monitored tile has its search item, those off the page too, whose status the pane shows. */
export function mountStatus(labels: Record<string, string>, items: SearchItem[]): void {
  if (!items.some((item) => item.statusKey)) return;
  // One request at a time: a restore sends visibilitychange and pageshow together.
  let busy = false;
  const refresh = async () => {
    if (busy) return;
    busy = true;
    try {
      const res = await fetch("/api/status", { redirect: "manual" });
      if (res.ok) {
        latest = (await res.json()) as Statuses;
        for (const root of [document, ...standIns]) showStatuses(latest, labels, root);
      }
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
  // A page restored from the back-forward cache is not loaded again, and Safari may send no
  // visibilitychange for it.
  window.addEventListener("pageshow", (event) => {
    if (event.persisted) void refresh();
  });
}
