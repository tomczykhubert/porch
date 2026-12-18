// The Service Worker's decisions (docs/development/decisions/session-and-instant-load.md): which
// requests it answers from its cache and what it may store there. Pure functions; sw.ts runs them.

/** Every cache Porch's worker makes starts with this; no other cache is ever touched. */
export const CACHE_PREFIX = "porch-";

/**
 * How the worker handles a request: `page` is answered from the cache at once and refreshed in the
 * background, `cached-file` from the cache (fetched and kept on a miss), `network` not at all.
 */
export type Route = "page" | "cached-file" | "network";

/** A subset of Request, so tests need no Request. */
type RequestFields = { url: string; method: string; mode: RequestMode };

/**
 * Only addresses that name one exact file are kept: a versioned one, or one the server listed for
 * precaching (fonts, named by their content). Everything else goes to the network.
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
 * Only a plain success from this origin may be kept. A login redirect, a 401 or a page reached
 * through a redirect must never become what a new tab shows.
 */
export function storable(response: {
  status: number;
  type: ResponseType;
  redirected: boolean;
}): boolean {
  return response.status === 200 && response.type === "basic" && !response.redirected;
}

/**
 * The server stamps each page with its build's version (header Porch-Version). A page of another
 * build, or without a stamp (a proxy's own page), links files this cache does not have.
 */
export function storablePage(
  response: Parameters<typeof storable>[0] & { headers: { get(name: string): string | null } },
  version: string,
): boolean {
  return storable(response) && response.headers.get("Porch-Version") === version;
}

/** Porch's caches of other versions, which a newly active worker deletes. */
export function staleCaches(names: readonly string[], current: string): string[] {
  return names.filter((name) => name.startsWith(CACHE_PREFIX) && name !== current);
}

/**
 * The versioned icon addresses a page links, each once, read from the page's text: a Service
 * Worker has no DOMParser. The shape is the server's: file names as iconFile allows them
 * (internal/config/validate.go) and a hex version. Only a whole quoted value counts: an address in
 * a description is never preceded by a bare quote (the page escapes it as &#34;, the boot data as
 * \").
 */
export function iconURLs(html: string): string[] {
  const quoted = /(?:^|[^\\])"(\/icons\/[A-Za-z0-9][A-Za-z0-9._-]*\?v=[0-9a-f]+)"/g;
  return [...new Set(Array.from(html.matchAll(quoted), (match) => match[1] as string))];
}
