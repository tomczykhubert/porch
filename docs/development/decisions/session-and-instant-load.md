# Session and instant load

## Problem

Every request through forward auth costs 100–300 ms, so a page that waits for the network can't
take keystrokes within 50 ms. The page has to come from a local cache. But browsers evict their
HTTP cache (Safari overnight), and a cached page must not outlive the session, whatever proxy and
identity provider are used. No path is exempt from auth, not even icons or the Service Worker
script.

The worker is not a security boundary: the proxy checks every request, and the server never sends
one audience's data to another.

## Decision

A Service Worker serves the last page at once and checks the session in the background.

- **Cache.** The worker stores the client's files and each page with the icons it links; a
  non-Latin font is stored when a page first uses it. A navigation gets the cached page
  immediately, and the worker refreshes it in the background.
- **Session check.** The page asks `/api/session`, without following redirects, whenever the
  viewer comes to it or back to it, never on a timer. Only Porch's own JSON with the page's user
  id means the session holds. A redirect, a 401, a 403, a 200 that isn't Porch's JSON, or another
  user's id purges the caches and then navigates once, so the proxy sends the browser to its
  login. After any other answer, a network error or a 5xx among them, the page stays.
- **Versioned addresses.** Client files and icons are linked as `?v=<version>`. Only the current
  version is served `immutable`; any other gets the current file with `no-cache`.

Accepted trade-offs:

- After a logout or an account switch, a new tab shows the cached page for one round trip before
  the login or the other account's page.
- Only a check that reaches Porch can purge the cache, and Porch has no logout of its own. After a
  logout, a browser that can't reach Porch (another network, a VPN switched off, the server down)
  keeps showing the cached page, without widget figures or notifications, until a check gets
  through. Purging on every network error would turn each new tab away from home into an error page.

Rejected:

- Network-first navigations, or HTTP caching only: every tab waits for the proxy, and browsers
  evict the HTTP cache.
- The worker telling the page to reload: the message is lost in Chromium when sent too early, and
  looped in Safari.
- A periodic session timer: wastes requests and still misses the first quick return to the tab.
- Exempting static files from auth: unsafe once the host is exposed.
- Content-hashed file names, or CSS and JS inlined in the page: more moving parts or bigger pages,
  and icons would still need versions.
- Unregistering the worker on logout: a second open tab revives it.

## Outcomes

| Situation | Outcome |
| --- | --- |
| New tab, logged in | The cached page at once, with widget placeholders; the figures one round trip later |
| New tab, logged out or expired | The cached page briefly, then the login, through one navigation |
| Reload after logout | The login, with no loop |
| Tab left open, logout, back to the tab | The check on focus or visibility leads to the login |
| Logout with the HTTP cache empty | The login; the page is never bare, because its files come from the worker's cache |
| Another account logs in on the same browser | The other account's page, with no trace of the first |
| Offline | The cached page stays, and its widgets say "Offline" |
| `auth.mode: none` | The check always succeeds |

## Traps

Most of these are scenarios in `web/e2e/session.spec.ts` or `serviceworker.spec.ts`, which must
keep passing in both browsers; the rest are unit tests of `worker-rules.ts` and `internal/server`.

- **The loop guard.** A navigation happens only after a check said "gone", and only after the
  purge, so it can't be served the cached page again. A proxy that lets the page through but
  refuses the check would still loop, so a tab that left less than 30 s ago stays put on a second
  "gone". A check that says the session holds clears the guard.
- **A check is deferred, never dropped.** Checks run at most once per 5 s, and one asked for
  inside that window runs at its end. Dropping it misses a quick return to the tab after a logout.
- **One cache per version**, so a page is never served with files the cache lacks (`staleCaches`
  in `web/src/worker-rules.ts`).
- **Store only a plain success of the worker's own version** (`storablePage`), or a login page or
  a newer build's page becomes what a new tab shows.
- **Serve only from a complete cache** (`cachedPage` in `web/src/sw.ts`): a refresh that lands
  after a purge re-creates the cache without its marker.
- **Only a navigation restores the cache after a purge** (`restoreAfterPurge`), never a background
  refresh, which would bring back the old account's page.
- **The page's Content-Security-Policy is a header of the response**, and the worker stores it
  with the body, so a cached page's policy always allows its own theme script. A worker that built
  a new `Response` from the body would drop the policy.
- **Icons stored with a page**, and the deployer's background image, are read from the page's
  text, not listed in `sw.js`, which is the same for every audience and would reveal other
  audiences' icons; a list of the fonts the config's text needs would reveal their scripts. Porch's
  own wallpaper is a client file, stored when the worker installs.
- **The user id** is a hash of the name, so the name is not in the cached page. It has no secret:
  whoever can read the cache can test guesses, but they can see that user's page anyway.
- **`/api/widgets` and `/api/notifications` never decide about leaving the page.**
