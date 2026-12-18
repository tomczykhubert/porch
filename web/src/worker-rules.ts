// The Service Worker's decisions (sw.ts): which requests it answers from its cache and what it may
// store there. Kept apart from the worker so they can be tested without one
// (docs/development/decisions/session-and-instant-load.md).

/** Every cache Porch's worker makes starts with this; no other cache is ever touched. */
export const CACHE_PREFIX = "porch-";

/**
 * How the worker handles a request: `page` is answered from the cache at once and refreshed in the
 * background, `cached-file` from the cache (fetched and kept on a miss), `network` not at all.
 */
export type Route = "page" | "cached-file" | "network";

/** The request fields the routing depends on (a subset of Request, so tests need no Request). */
type RequestFields = { url: string; method: string; mode: RequestMode };

/**
 * Decides how the worker handles a request. Only addresses that name one exact file are kept: a
 * versioned one, or one the server listed for precaching (fonts, named by their content). Data,
 * other origins and anything unversioned go to the network as if there were no worker.
 */
export function routeOf(
  request: RequestFields,
  origin: string,
  precache: readonly string[],
): Route {
  const url = new URL(request.url);
  if (request.method !== "GET" || url.origin !== origin) return "network";
  if (request.mode === "navigate") return url.pathname === "/" ? "page" : "network";
  const versioned =
    url.searchParams.has("v") &&
    (url.pathname.startsWith("/assets/") || url.pathname.startsWith("/icons/"));
  if (versioned || precache.includes(url.pathname + url.search)) return "cached-file";
  return "network";
}

/** The cache entry for a page: its address without query or fragment. */
export function pageKey(url: string): string {
  const u = new URL(url);
  return u.origin + u.pathname;
}

/**
 * Whether a response may be kept: only a plain success from this origin. A login redirect, a 401
 * or a page reached through a redirect must never become what a new tab shows; this is what keeps
 * a logged-out browser from being served a page it should not see, and a reload from looping.
 */
export function storable(response: {
  status: number;
  type: ResponseType;
  redirected: boolean;
}): boolean {
  return response.status === 200 && response.type === "basic" && !response.redirected;
}

/**
 * Whether a page may be kept: a plain success (see storable) of the worker's own version. The
 * server stamps each page with the version of the build it links (header Porch-Version); a page
 * of another build, or without a stamp (a proxy's own page), links files this cache does not have.
 */
export function storablePage(
  response: Parameters<typeof storable>[0] & { headers: { get(name: string): string | null } },
  version: string,
): boolean {
  return storable(response) && response.headers.get("Porch-Version") === version;
}

/**
 * The caches a newly active worker deletes: Porch's caches of other versions. A cached page goes
 * with its version's files, so no page is ever served with files the cache lacks.
 */
export function staleCaches(names: readonly string[], current: string): string[] {
  return names.filter((name) => name.startsWith(CACHE_PREFIX) && name !== current);
}

/**
 * The versioned icon addresses a page links, each once: its images and its boot data (the palette's
 * icons), read from the page's text, since a Service Worker has no DOMParser. The shape is the
 * server's: file names as the config allows them (iconFile in internal/config/validate.go) and a
 * hex version (icons.Dir.URL). Only a whole quoted value counts (src="…", "iconUrl":"…"): an
 * address in a description is text, never preceded by a bare quote (the page escapes it as &#34;,
 * the boot data as \").
 */
export function iconURLs(html: string): string[] {
  const quoted = /(?:^|[^\\])"(\/icons\/[A-Za-z0-9][A-Za-z0-9._-]*\?v=[0-9a-f]+)"/g;
  return [...new Set(Array.from(html.matchAll(quoted), (match) => match[1] as string))];
}
