import { REFRESH_MS, RETRY_MS, ROUND_TIMEOUT_MS, roundStep } from "./widgetstate";

// How the page keeps what /api/* answers current: when it asks, and one round of asking for what
// the server may still be fetching.

/** How a request that brought no answer from Porch ended. */
export type Failure =
  | { kind: "network-error" }
  | { kind: "timeout" } // aborted at the end of the round
  | { kind: "refused" }; // a redirect, a status other than 200, or a body that is not JSON

/**
 * Refreshes every minute and when the page is seen again; a hidden page waits. pageshow is for the
 * back-forward cache: Safari may send neither focus nor visibilitychange then.
 */
export function keepFresh(refresh: () => Promise<void>): void {
  setInterval(() => {
    if (!document.hidden) void refresh();
  }, REFRESH_MS);
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible") void refresh();
  });
  window.addEventListener("pageshow", (event) => {
    if (event.persisted) void refresh();
  });
}

/** A refresh asked for during another is dropped, as that one is fresh. */
export function oneAtATime(refresh: () => Promise<void>): () => Promise<void> {
  let busy = false;
  return async () => {
    if (busy) return;
    busy = true;
    try {
      await refresh();
    } finally {
      busy = false;
    }
  };
}

/**
 * One round: asks again every RETRY_MS while the server is fetching, until ROUND_TIMEOUT_MS. The
 * request still open then is aborted: a connection left half-open by a sleeping laptop can hang
 * for minutes.
 */
export async function round<A>(
  ask: (signal: AbortSignal) => Promise<A | Failure>,
  isPending: (answer: A | Failure) => boolean,
  apply: (answer: A | Failure) => void,
): Promise<void> {
  const start = Date.now();
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), ROUND_TIMEOUT_MS);
  try {
    for (;;) {
      const answer = await ask(controller.signal);
      apply(answer);
      const step = roundStep(isPending(answer), start, Date.now());
      if (step === "done") return;
      if (step === "give-up") {
        apply({ kind: "timeout" });
        return;
      }
      await new Promise((resolve) => setTimeout(resolve, RETRY_MS));
    }
  } finally {
    clearTimeout(timer);
  }
}

/**
 * Does not follow redirects: a redirect is the proxy's login, and leaving for it is the session
 * check's decision alone.
 */
export async function askJSON<T>(
  url: string,
  signal: AbortSignal,
): Promise<{ kind: "answer"; body: T } | Failure> {
  let response: Response;
  try {
    response = await fetch(url, { redirect: "manual", cache: "no-store", signal });
  } catch {
    return signal.aborted ? { kind: "timeout" } : { kind: "network-error" };
  }
  if (response.status !== 200) return { kind: "refused" };
  try {
    const body: unknown = await response.json();
    if (typeof body !== "object" || body === null) return { kind: "refused" };
    return { kind: "answer", body: body as T };
  } catch {
    return signal.aborted ? { kind: "timeout" } : { kind: "refused" };
  }
}
