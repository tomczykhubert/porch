// The session check's decisions (docs/development/decisions/session-and-instant-load.md): when the
// page asks /api/session, and what the answer means. Pure functions; sessioncheck.ts runs them.

/** At most one check per this interval, so switching tabs back and forth sends few requests. */
const CHECK_INTERVAL_MS = 5000;

/** A tab that left less than this long ago and is told "gone" again does not leave again. */
const LEAVE_COOLDOWN_MS = 30_000;

/**
 * A check asked for too early is deferred, never dropped: a return to the tab right after a check
 * must still notice a logout that happened in between.
 */
export function checkDelay(now: number, lastStart: number | undefined): number {
  if (lastStart === undefined) return 0;
  // Clamped: a clock set backwards since the last check must not put the next one off for hours.
  return Math.min(CHECK_INTERVAL_MS, Math.max(0, lastStart + CHECK_INTERVAL_MS - now));
}

/** What /api/session answered. user is undefined when the body is not Porch's JSON. */
export type Answer =
  | { kind: "response"; type: ResponseType; status: number; user: string | undefined }
  | { kind: "network-error" };

/**
 * The page leaves when the proxy says the session is gone (a redirect to its login, 401 or 403),
 * when another account answers, or when something other than Porch answers with a 200 (a proxy's
 * own login page). Being offline or a server error is not a logout: the cached page stays.
 */
export function verdict(answer: Answer, pageUser: string): "stay" | "leave" {
  if (answer.kind === "network-error") return "stay";
  if (answer.type === "opaqueredirect") return "leave";
  if (answer.status === 401 || answer.status === 403) return "leave";
  if (answer.status === 200) return answer.user === pageUser ? "stay" : "leave";
  return "stay";
}

/**
 * For the one line the page logs when it leaves: whoever sets up a proxy sees which of its answers
 * sent the browser away.
 */
export function leaveReason(answer: Answer): string {
  if (answer.kind === "network-error") return "no answer"; // never a reason to leave; named for completeness of the type
  if (answer.type === "opaqueredirect") return "a redirect";
  if (answer.status !== 200) return String(answer.status);
  return answer.user === undefined ? "a 200 that is not Porch's answer" : "another user";
}

/**
 * A tab that comes back from leaving and hears "gone" again is behind a proxy that serves the page
 * but refuses /api/session (a stricter rule for /api/, a WAF): leaving again would reload forever.
 * A clock that went backwards allows leaving.
 */
export function mayLeave(lastLeft: number | undefined, now: number): boolean {
  return lastLeft === undefined || now < lastLeft || now - lastLeft >= LEAVE_COOLDOWN_MS;
}
