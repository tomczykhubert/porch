import {
  CACHE_PREFIX,
  iconURLs,
  pageKey,
  routeOf,
  staleCaches,
  storable,
  storablePage,
} from "./worker-rules";

// The Service Worker (docs/development/decisions/session-and-instant-load.md). It keeps the page
// and its files in its own cache, so a new tab is shown without a round trip through the auth
// proxy, and refreshes the page in the background. The server writes PORCH_WORKER as the script's
// first line (internal/server/worker.go). It sends no messages to the page.

declare const self: ServiceWorkerGlobalScope;
declare const PORCH_WORKER: { version: string; precache: string[]; enabled: boolean };

// One cache per version: a cached page always goes with the files it links.
const CACHE = CACHE_PREFIX + PORCH_WORKER.version;
// Written last by precache: a cache without it lacks files (deleted by a purge, then re-created by
// a late background refresh), and a page served from it would be bare.
const COMPLETE = "/porch-cache-complete";

self.addEventListener("install", (event) => {
  // A new version takes over at once; pages already open keep the files they loaded.
  self.skipWaiting();
  if (PORCH_WORKER.enabled) event.waitUntil(precache());
});

self.addEventListener("activate", (event) => {
  event.waitUntil(PORCH_WORKER.enabled ? takeOver() : retire());
});

self.addEventListener("fetch", (event) => {
  if (!PORCH_WORKER.enabled) return;
  const route = routeOf(event.request, self.location.origin, PORCH_WORKER.precache);
  if (route === "page") {
    const refresh = refreshPage(event.request);
    const hit = cachedPage(pageKey(event.request.url));
    event.respondWith(hit.then((page) => page ?? refresh));
    // A navigation the cache could not answer is the one after a purge: its page brings the files
    // back. A refresh behind a cache hit must not: landing late, after a purge, it would undo it.
    // It only adds the icons the refreshed page newly links, to a cache that is still complete.
    const url = event.request.url;
    event.waitUntil(
      Promise.all([hit, refresh]).then(
        ([cachedCopy, page]) => (cachedCopy ? storeNewIcons(url) : restoreAfterPurge(page, url)),
        ignore,
      ),
    );
  } else if (route === "cached-file") {
    event.respondWith(cached(event.request).then((file) => file ?? fetchAndKeep(event.request)));
  }
  // "network": no respondWith, so the browser fetches as if there were no worker.
});

/**
 * Fails the install (the browser tries again later) rather than keep a login page in place of a
 * file. A page that cannot be stored now is stored by the next visit's background refresh.
 */
async function precache(): Promise<void> {
  // One handle for everything: a purge in between orphans the files, the page and the marker
  // together, never a marker without its files.
  const cache = await caches.open(CACHE);
  await storeFiles(cache);
  await storePage(cache).catch(ignore);
  await cache.put(COMPLETE, new Response());
}

/**
 * The worker installs only once, so after a purge the files and the page's icons are stored again
 * here; the page is already stored (refreshPage). A cache that has the marker but missed the page
 * is one whose install could not store it: only the page's icons are missing there.
 */
async function restoreAfterPurge(page: Response, url: string): Promise<void> {
  if (!storablePage(page, PORCH_WORKER.version)) return;
  const cache = await caches.open(CACHE);
  if (await cache.match(COMPLETE)) return storeIconsOfStoredPage(cache, url);
  await storeFiles(cache);
  await storeIconsOfStoredPage(cache, url);
  await cache.put(COMPLETE, new Response());
}

/**
 * Stores the icons the deployer added or replaced since the cache was filled. Only into a complete
 * cache: one without the marker is what a late refresh re-created after a purge.
 */
async function storeNewIcons(url: string): Promise<void> {
  const cache = await caches.open(CACHE);
  if (await cache.match(COMPLETE)) await storeIconsOfStoredPage(cache, url);
}

/** Reads the stored copy: the answered page's body has already gone to the tab. */
async function storeIconsOfStoredPage(cache: Cache, url: string): Promise<void> {
  const page = await cache.match(pageKey(url));
  if (page) await storeIcons(cache, await page.text());
}

async function storeFiles(cache: Cache): Promise<void> {
  await Promise.all(
    PORCH_WORKER.precache.map(async (url) => {
      const response = await fetch(url);
      if (!storable(response)) throw new Error(`porch: precache ${url}: ${response.status}`);
      await cache.put(url, response);
    }),
  );
}

async function storePage(cache: Cache): Promise<void> {
  const request = new Request("/");
  const response = await fetch(request);
  if (!storablePage(response, PORCH_WORKER.version)) return;
  await storeIcons(cache, await response.clone().text());
  await cache.put(pageKey(request.url), response);
}

/**
 * An icon that cannot be stored is skipped, and the page and the marker are still stored: the page
 * runs without an icon, which it does not without a script or a style.
 */
async function storeIcons(cache: Cache, html: string): Promise<void> {
  await Promise.all(iconURLs(html).map((url) => storeIcon(cache, url).catch(ignore)));
}

/** A versioned icon never changes, so one already stored is kept. */
async function storeIcon(cache: Cache, url: string): Promise<void> {
  if (await cache.match(url)) return;
  const response = await fetch(url);
  if (storable(response)) await cache.put(url, response);
}

async function takeOver(): Promise<void> {
  await deleteCaches(staleCaches(await caches.keys(), CACHE));
  await self.clients.claim();
}

/** The kill switch (config service_worker: false): leave nothing behind. */
async function retire(): Promise<void> {
  const names = await caches.keys();
  await deleteCaches(names.filter((name) => name.startsWith(CACHE_PREFIX)));
  await self.registration.unregister();
}

async function deleteCaches(names: string[]): Promise<void> {
  await Promise.all(names.map((name) => caches.delete(name)));
}

async function cached(key: RequestInfo): Promise<Response | undefined> {
  return (await caches.open(CACHE)).match(key);
}

/** Only from a cache that still has every file the page needs. */
async function cachedPage(key: string): Promise<Response | undefined> {
  const cache = await caches.open(CACHE);
  const [page, complete] = await Promise.all([cache.match(key), cache.match(COMPLETE)]);
  return complete ? page : undefined;
}

async function refreshPage(request: Request): Promise<Response> {
  const response = await fetch(request);
  if (storablePage(response, PORCH_WORKER.version)) {
    await (await caches.open(CACHE)).put(pageKey(request.url), response.clone());
  }
  return response;
}

async function fetchAndKeep(request: Request): Promise<Response> {
  const response = await fetch(request);
  if (storable(response)) await (await caches.open(CACHE)).put(request, response.clone());
  return response;
}

function ignore(): void {}
