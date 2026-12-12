// The session check's decisions (docs/design.md §5.2): when the page asks /api/session, and what
// the answer means. Kept apart from the page code (sessioncheck.ts) so they can be tested alone.

/** At most one check per this interval, so switching tabs back and forth sends few requests. */
export const CHECK_INTERVAL_MS = 5000;

/**
 * How long to wait before checking: 0 for now, or the time left in the current interval. A check
 * asked for too early is deferred, never dropped: a return to the tab right after the previous
 * check must still notice a logout that happened in between.
 */
export function checkDelay(
  now: number,
  lastStart: number | undefined,
  interval = CHECK_INTERVAL_MS,
): number {
  if (lastStart === undefined) return 0;
  return Math.max(0, lastStart + interval - now);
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
