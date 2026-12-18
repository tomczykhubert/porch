import { type Answer, checkDelay, leaveReason, mayLeave, verdict } from "./session";
import { CACHE_PREFIX } from "./worker-rules";

// The session check on the page (docs/development/decisions/session-and-instant-load.md): the page may come
// from the Service Worker's cache, so it asks /api/session on load and whenever the viewer returns
// to the tab. When the session is gone, or belongs to someone else, it purges the caches, then
// leaves through one navigation, which finds nothing cached and reaches the proxy's login or the
// other account's page. The decisions are in session.ts.

/** Starts checking the session of the user this page was rendered for. */
export function mountSessionCheck(pageUser: string): void {
  let lastStart: number | undefined;
  let busy = false; // a check in flight or scheduled: asking again changes nothing
  let leaving = false; // the page is on its way out: no check may start, never navigate twice

  const run = async () => {
    busy = true;
    lastStart = Date.now();
    const answer = await askSession();
    busy = false;
    if (verdict(answer, pageUser) === "stay") {
      forgetLeaving(); // the session holds: a later logout may leave again at once
      return;
    }
    if (!mayLeave(lastLeft(), Date.now())) {
      console.warn("porch: the proxy refuses /api/session but serves the page; not leaving again");
      return;
    }
    leaving = true;
    console.info(`porch: the session check answered ${leaveReason(answer)}; leaving`);
    rememberLeaving(Date.now());
    await purgeCaches(globalThis.caches);
    // Without the fragment: replacing the URL with itself including #tab-… would only scroll.
    location.replace(location.pathname + location.search);
  };
  const request = () => {
    if (busy || leaving) return;
    const delay = checkDelay(Date.now(), lastStart);
    if (delay === 0) {
      void run();
      return;
    }
    busy = true;
    setTimeout(() => void run(), delay);
  };

  request();
  window.addEventListener("focus", request);
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible") request();
  });
  // Back to the page with the back button: a page restored from the browser's back-forward cache
  // is not loaded again, and Safari may send neither focus nor visibilitychange.
  window.addEventListener("pageshow", (event) => {
    if (event.persisted) request();
  });
}

/**
 * Deletes Porch's caches, so the navigation that follows cannot be served the old page. It never
 * fails: Cache Storage can refuse (a private window), and the page must leave anyway. If the old
 * page is then served again, the guard against leaving twice in a row stops there.
 */
export async function purgeCaches(storage: CacheStorage | undefined): Promise<void> {
  if (!storage) return; // an insecure context has no Cache Storage, and so nothing cached
  try {
    const names = await storage.keys();
    await Promise.all(
      names.filter((n) => n.startsWith(CACHE_PREFIX)).map((n) => storage.delete(n)),
    );
  } catch {}
}

// When this tab last left, kept per tab across its navigations (sessionStorage). Storage can be
// unavailable (blocked, private modes): then the guard is simply off.
const LEFT_AT = "porch-left-at";

function lastLeft(): number | undefined {
  try {
    const value = Number(sessionStorage.getItem(LEFT_AT));
    return value > 0 ? value : undefined;
  } catch {
    return undefined;
  }
}

function rememberLeaving(now: number): void {
  try {
    sessionStorage.setItem(LEFT_AT, String(now));
  } catch {}
}

function forgetLeaving(): void {
  try {
    sessionStorage.removeItem(LEFT_AT);
  } catch {}
}

// After this long without an answer the check counts as offline. A connection left half-open by a
// sleeping laptop can hang for minutes, and no later check may wait for it.
const SESSION_TIMEOUT_MS = 10_000;

/** Asks /api/session without following redirects: a redirect is the proxy saying "gone". */
export async function askSession(): Promise<Answer> {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), SESSION_TIMEOUT_MS);
  let response: Response;
  try {
    response = await fetch("/api/session", {
      redirect: "manual",
      cache: "no-store",
      signal: controller.signal,
    });
  } catch {
    return { kind: "network-error" };
  } finally {
    clearTimeout(timer);
  }
  return {
    kind: "response",
    type: response.type,
    status: response.status,
    user: await userOf(response),
  };
}

/** The user in Porch's answer, or undefined when the body is something else (a proxy's page). */
async function userOf(response: Response): Promise<string | undefined> {
  if (response.status !== 200) return undefined;
  try {
    const body: unknown = await response.json();
    const user = (body as { user?: unknown } | null)?.user;
    return typeof user === "string" ? user : undefined;
  } catch {
    return undefined;
  }
}
