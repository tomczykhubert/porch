import type { Statuses } from "./generated/api";

const REFRESH_MS = 60_000;
/** The first refresh waits for the checks the page request started on the server. */
const FIRST_REFRESH_MS = 2_000;

/** Shows each state on the dot with the same key, with its label for the tooltip and readers. */
export function showStatuses(statuses: Statuses, labels: Record<string, string>): void {
  for (const dot of document.querySelectorAll<HTMLElement>("[data-status-key]")) {
    const state = statuses[dot.dataset.statusKey ?? ""];
    if (!state) continue;
    const label = labels[`status.${state}`] ?? state;
    dot.dataset.status = state;
    dot.title = label;
    const text = dot.querySelector(".visually-hidden");
    if (text) text.textContent = label;
  }
}

/**
 * Keeps the status dots current: shortly after load, every minute while the tab is visible, and
 * when it is shown again. Does nothing on a page without dots.
 */
export function mountStatus(labels: Record<string, string>): void {
  if (!document.querySelector("[data-status-key]")) return;
  const refresh = async () => {
    try {
      const res = await fetch("/api/status");
      if (res.ok) showStatuses((await res.json()) as Statuses, labels);
    } catch {
      // Offline: keep what is shown.
    }
  };
  setTimeout(refresh, FIRST_REFRESH_MS);
  setInterval(() => {
    if (!document.hidden) void refresh();
  }, REFRESH_MS);
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible") void refresh();
  });
}
