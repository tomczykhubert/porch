// The session check's decisions (docs/development/decisions/session-and-instant-load.md): when the page asks
// /api/session, and what the answer means. Kept apart from the page code (sessioncheck.ts) so they
// can be tested alone.

/** At most one check per this interval, so switching tabs back and forth sends few requests. */
const CHECK_INTERVAL_MS = 5000;

/** A tab that left less than this long ago and is told "gone" again does not leave again. */
const LEAVE_COOLDOWN_MS = 30_000;

/**
 * How long to wait before checking: 0 for now, or the time left in the current interval. A check
 * asked for too early is deferred, never dropped: a return to the tab right after the previous
 * check must still notice a logout that happened in between.
 */
export function checkDelay(now: number, lastStart: number | undefined): number {
  if (lastStart === undefined) return 0;
  // Clamped: a clock set backwards since the last check must not put the next one off for hours.
  return Math.min(CHECK_INTERVAL_MS, Math.max(0, lastStart + CHECK_INTERVAL_MS - now));
}

/**
 * What /api/session answered: a response (user undefined when its body is not Porch's JSON), or no
 * response at all.
 */
export type Answer =
  | { kind: "response"; type: ResponseType; status: number; user: string | undefined }
  | { kind: "network-error" };

/**
 * Whether the page may stay. It leaves when the proxy says the session is gone (a redirect to its
 * login, 401 or 403), when another account answers, or when something other than Porch answers
 * with a 200 (a proxy's own login page). Being offline or a server error is not a logout: the
 * cached page stays.
 */
export function verdict(answer: Answer, pageUser: string): "stay" | "leave" {
  if (answer.kind === "network-error") return "stay";
  if (answer.type === "opaqueredirect") return "leave";
  if (answer.status === 401 || answer.status === 403) return "leave";
  if (answer.status === 200) return answer.user === pageUser ? "stay" : "leave";
  return "stay";
}

/**
 * Says why an answer the verdict calls "leave" makes the page leave, for the one line the page
 * logs when it does: whoever sets up a proxy sees which of its answers sent the browser away.
 */
export function leaveReason(answer: Answer): string {
  if (answer.kind === "network-error") return "no answer"; // never a reason to leave; named for completeness of the type
  if (answer.type === "opaqueredirect") return "a redirect";
  if (answer.status !== 200) return String(answer.status);
  return answer.user === undefined ? "a 200 that is not Porch's answer" : "another user";
}

/**
 * Whether the page may leave, given when this tab last left. Leaving once sends the browser to the
 * network: after a real logout that is the proxy's login, not the page. If the page comes back and
 * hears "gone" again, the proxy lets the page through but refuses /api/session (a stricter rule
 * for /api/, a WAF), and leaving again would reload forever; the page stays, which shows no more
 * than the proxy itself allows. A clock that went backwards allows leaving.
 */
export function mayLeave(lastLeft: number | undefined, now: number): boolean {
  return lastLeft === undefined || now < lastLeft || now - lastLeft >= LEAVE_COOLDOWN_MS;
}
