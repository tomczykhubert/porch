import { CACHE_PREFIX, pageKey, routeOf, staleCaches, storable } from "./worker-rules";

// The Service Worker (docs/design.md §5.2). It keeps the page and every file it needs in its own
// cache, so a new tab is shown at once instead of after a round trip through the auth proxy, and
// refreshes the page in the background. The server writes PORCH_WORKER as the script's first line
// (internal/server/worker.go). It sends no messages to the page: the page checks the session
// itself.

declare const self: ServiceWorkerGlobalScope;
declare const PORCH_WORKER: { version: string; precache: string[]; enabled: boolean };

// One cache per version: a cached page always goes with the files it links.
const CACHE = CACHE_PREFIX + PORCH_WORKER.version;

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
    const refresh = fetchAndKeep(event.request, pageKey(event.request.url));
    event.waitUntil(refresh.then(ignore, ignore)); // offline or logged out: the cached page stays
    event.respondWith(cached(pageKey(event.request.url)).then((page) => page ?? refresh));
  } else if (route === "cached-file") {
    event.respondWith(cached(event.request).then((file) => file ?? fetchAndKeep(event.request)));
  }
  // "network": no respondWith, so the browser fetches as if there were no worker.
});

/**
 * Stores everything the page needs to run. Fails the install (the browser tries again later) rather
 * than keep a login page in place of a file.
 */
async function precache(): Promise<void> {
  const cache = await caches.open(CACHE);
  await Promise.all(
    PORCH_WORKER.precache.map(async (url) => {
      const response = await fetch(url);
      if (!storable(response)) throw new Error(`porch: precache ${url}: ${response.status}`);
      await cache.put(url, response);
    }),
  );
}

/** Drops the caches of other versions and controls the open pages. */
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

/** Fetches, and keeps the answer only if it is a plain success (see storable). */
async function fetchAndKeep(request: Request, key: RequestInfo = request): Promise<Response> {
  const response = await fetch(request);
  if (storable(response)) await (await caches.open(CACHE)).put(key, response.clone());
  return response;
}

function ignore(): void {}
