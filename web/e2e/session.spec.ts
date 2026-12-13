import type { APIRequestContext, BrowserContext, Page } from "@playwright/test";
import { E2E } from "./ports";
import { expect, test } from "./test";

// The session scenarios (docs/design.md §5.2 and §5.4): a page from the Service Worker's cache
// never outlives the session, leaves through exactly one navigation (no loop), is never bare, and
// never shows one account's page to another. Each starts with the worker installed.

const CONTROL = `http://127.0.0.1:${E2E.loginPage}/_control`;
const LOGIN = new RegExp(`:${E2E.loginPage}/login`);
const HOME = new RegExp(`:${E2E.standIn}/$`);

test.beforeEach(async ({ request }) => reset(request));
test.afterEach(async ({ request }) => reset(request));

test("logged out, a new tab ends on the login after one navigation, also from a tab link", async ({
  context,
  request,
}) => {
  await warm(context);
  await setState(request, { logged_in: false });

  const tab = await context.newPage();
  const commits = countCommits(tab);
  const logged: string[] = [];
  tab.on("console", (message) => logged.push(message.text()));
  await tab.goto("/#tab-home", { waitUntil: "commit" });
  await expectSettledOn(tab, LOGIN, commits, 2);
  // The page says why it left, for whoever sets up the proxy (and for traces of failed tests).
  expect(logged).toContain("porch: the session check answered a redirect; leaving");
});

test("logged out, a reload ends on the login after one navigation", async ({
  context,
  request,
}) => {
  const page = await warm(context);
  await setState(request, { logged_in: false });

  const commits = countCommits(page);
  await page.reload({ waitUntil: "commit" });
  await expectSettledOn(page, LOGIN, commits, 2);
});

test("an open tab checks only when the viewer returns to it, not on a timer", async ({
  context,
  request,
}) => {
  const page = await warm(context);
  await setState(request, { logged_in: false });
  const commits = countCommits(page);

  await page.waitForTimeout(6000);
  expect(commits(), "no check without a return to the tab").toBe(0);

  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await expect(page).toHaveURL(LOGIN, { timeout: 2000 });
});

test("a return to the tab right after the last check is not dropped: it checks at the end of the 5 s window", async ({
  context,
  request,
}) => {
  const page = await warm(context);
  // Start the 5 s window now: a fresh load check, answered.
  const answered = page.waitForResponse((r) => new URL(r.url()).pathname === "/api/session");
  await page.reload();
  await answered;
  await setState(request, { logged_in: false });

  await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange")));
  await page.waitForTimeout(1000);
  await expect(page, "deferred to the end of the window, not checked at once").toHaveURL(HOME);
  await expect(page).toHaveURL(LOGIN, { timeout: 6000 });
});

test("logged out, the widgets' request is refused but never follows the redirect to the login", async ({
  context,
  request,
}) => {
  const page = await warm(context);
  // Start the 5 s window with a fresh load check, and let the load's round of widgets end.
  const answered = page.waitForResponse((r) => new URL(r.url()).pathname === "/api/session");
  await page.reload();
  await answered;
  await expect(page.locator(".widget[data-widget-state='pending']")).toHaveCount(0, {
    timeout: 12_000,
  });
  await setState(request, { logged_in: false });
  await request.post(`${CONTROL}/requests/reset`);

  // A return to the tab asks for the widgets at once; the session check waits for its window.
  await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange")));
  await expect.poll(async () => (await requestLog(request)).refused).toContain("/api/widgets");
  await page.waitForTimeout(500);
  // Asked by the login server itself: Chromium reports a request for the redirect's target even
  // when the page's fetch does not follow it.
  const { logins } = await requestLog(request);
  expect(logins.filter((rd) => rd.endsWith("/api/widgets"))).toEqual([]);
});

test("logged out with the HTTP cache cleared, the page is never bare: its files come from the worker and it leaves for the login", async ({
  context,
  request,
  browserName,
}) => {
  const page = await warm(context);
  await setState(request, { logged_in: false });
  if (browserName === "chromium") {
    await (await context.newCDPSession(page)).send("Network.clearBrowserCache");
  }

  const tab = await context.newPage();
  const files = servedFiles(tab);
  const commits = countCommits(tab);
  await tab.goto("/", { waitUntil: "commit" });
  // Reaching the login proves main.js ran on the cached page: a bare page runs nothing.
  await expectSettledOn(tab, LOGIN, commits, 2);
  expect(files).toEqual({ "page.css": true, "main.js": true });
});

test("an expiry answered with 401 instead of a redirect leaves the cached page the same way", async ({
  context,
  request,
}) => {
  await warm(context);
  await setState(request, { logged_in: false, denial: "401" });

  const tab = await context.newPage();
  const commits = countCommits(tab);
  const refused = tab.waitForResponse(
    (r) => new URL(r.url()).pathname === "/" && r.status() === 401,
  );
  await tab.goto("/", { waitUntil: "commit" });
  await refused;
  await expectSettledOn(tab, HOME, commits, 2);
  await expect(tab.locator(".tile-name")).toHaveCount(0);
});

test("another account in the same browser gets its own page, with nothing of the first", async ({
  context,
  request,
}) => {
  const first = await warm(context);
  // Stored with alice's page before any tab asks for them, the admins-only link's icon among them.
  expect(await cachedIcons(first)).toEqual([
    "/icons/code.svg",
    "/icons/for-dark.svg",
    "/icons/for-light.svg",
    "/icons/logo.svg",
    "/icons/shop.svg",
  ]);
  await setState(request, { user: "bob", groups: ["users"] });

  const tab = await context.newPage();
  const commits = countCommits(tab);
  await tab.goto("/", { waitUntil: "commit" });
  await expectSettledOn(tab, HOME, commits, 2);
  await expect(tab.locator(".tile-name").first()).toBeVisible();
  await expect(tab.getByRole("link", { name: "Code" })).toHaveCount(0);

  // The next tab is the worker's copy (a proxy this slow would show), and it is bob's.
  await expect.poll(() => hasCompleteCache(tab)).toBe(true);
  await setState(request, { delay_ms: 3000 });
  const next = await context.newPage();
  await next.goto("/", { timeout: 1500 });
  await expect(next.locator(".tile-name").first()).toBeVisible({ timeout: 1500 });
  await expect(next.getByRole("link", { name: "Code" })).toHaveCount(0);
  // Only bob's icons: the admins-only link's icon left with alice's page.
  expect(await cachedIcons(next)).toEqual([
    "/icons/for-dark.svg",
    "/icons/for-light.svg",
    "/icons/logo.svg",
    "/icons/shop.svg",
  ]);
});

test("after logging in again the page works in the same tab, and the next tab is instant again", async ({
  context,
  request,
}) => {
  await warm(context);
  await setState(request, { logged_in: false });
  const tab = await context.newPage();
  await tab.goto("/", { waitUntil: "commit" });
  await expect(tab).toHaveURL(LOGIN);

  await tab.getByRole("button", { name: /alice/ }).click();
  await expect(tab).toHaveURL(HOME);
  await expectWorking(tab);

  // The worker restores its files in the background; once its cache is complete the next tab is
  // its copy, not the server's: with a proxy this slow, a tab that waited for the server could not
  // be working in time.
  await expect.poll(() => hasCompleteCache(tab)).toBe(true);
  await setState(request, { delay_ms: 3000 });
  const next = await context.newPage();
  await next.goto("/", { timeout: 1500 });
  await expectWorking(next, 1500);
});

test("a proxy that refuses only the session check does not make the page reload forever", async ({
  context,
  request,
}) => {
  await warm(context);
  // The page gets through, /api/session does not (a stricter rule for /api/, a WAF): leaving would
  // only bring the same page back from the network, and leaving again would never end.
  await setState(request, { refused_paths: ["/api/session"] });

  const tab = await context.newPage();
  const commits = countCommits(tab);
  await tab.goto("/", { waitUntil: "commit" });
  await expectSettledOn(tab, HOME, commits, 2);
});

test("a background refresh that lands after a purge does not make the cache whole again", async ({
  context,
  request,
}) => {
  await warm(context);
  await setState(request, { delay_ms: 2000 });
  const tab = await context.newPage();
  await tab.goto("/"); // the cached page; its refresh waits 2 s at the proxy

  // Meanwhile the session ends elsewhere and this browser's caches are purged; then the slow
  // refresh lands with the old page. The next tab must not be served it from a "complete" cache.
  await tab.evaluate(async () => {
    for (const name of await caches.keys())
      if (name.startsWith("porch-")) await caches.delete(name);
  });
  await tab.waitForTimeout(3000);
  expect(await hasCompleteCache(tab), "a cache marked complete after the purge").toBe(false);
});

test("offline, the cached page stays", async ({ context }) => {
  await warm(context);
  await context.setOffline(true);
  try {
    const tab = await context.newPage();
    await tab.goto("/");
    await expectWorking(tab);
    await tab.waitForTimeout(2000);
    await expect(tab).toHaveURL(HOME);
  } finally {
    await context.setOffline(false);
  }
});

async function reset(request: APIRequestContext): Promise<void> {
  await setState(request, {
    logged_in: true,
    user: "alice",
    groups: ["admins"],
    denial: "redirect",
    delay_ms: 200,
    refused_paths: [],
  });
}

async function setState(request: APIRequestContext, state: Record<string, unknown>): Promise<void> {
  await request.post(`${CONTROL}/state`, { data: state });
}

/**
 * Since the stand-in's log was reset: the paths it answered with a redirect to the login, and
 * where each visit to the login page was sent from.
 */
async function requestLog(
  request: APIRequestContext,
): Promise<{ refused: string[]; logins: string[] }> {
  const log: { requests: { path: string; status: number }[] | null; logins: string[] | null } =
    await (await request.get(`${CONTROL}/requests`)).json();
  return {
    refused: (log.requests ?? []).filter((r) => r.status === 302).map((r) => r.path),
    logins: log.logins ?? [],
  };
}

/** One visit: it installs the worker, which stores the page and its files before it is ready. */
async function warm(context: BrowserContext): Promise<Page> {
  const page = await context.newPage();
  await page.goto("/");
  await page.evaluate(() => navigator.serviceWorker.ready.then(() => undefined));
  return page;
}

/** Whether a worker cache holds the marker its precache writes last (all files stored). */
async function hasCompleteCache(page: Page): Promise<boolean> {
  return page.evaluate(async () => {
    for (const name of await caches.keys()) {
      if (await (await caches.open(name)).match("/porch-cache-complete")) return true;
    }
    return false;
  });
}

/** The icon paths the worker's caches hold, sorted. */
async function cachedIcons(page: Page): Promise<string[]> {
  return page.evaluate(async () => {
    const paths: string[] = [];
    for (const name of await caches.keys()) {
      for (const entry of await (await caches.open(name)).keys()) {
        const path = new URL(entry.url).pathname;
        if (path.startsWith("/icons/")) paths.push(path);
      }
    }
    return paths.sort();
  });
}

/** Counts the page's main-frame navigations that commit from now on. */
function countCommits(page: Page): () => number {
  let n = 0;
  page.on("framenavigated", (frame) => {
    if (frame === page.mainFrame()) n++;
  });
  return () => n;
}

/** The page reaches the address after the given number of navigations, and stays (no loop). */
async function expectSettledOn(
  page: Page,
  url: RegExp,
  commits: () => number,
  expected: number,
): Promise<void> {
  await expect(page).toHaveURL(url);
  await expect.poll(commits).toBe(expected);
  await page.waitForTimeout(1500);
  expect(commits(), "no further navigation").toBe(expected);
}

/** Records, as the page loads, whether page.css and main.js came from the worker. */
function servedFiles(page: Page): Record<string, boolean> {
  const files: Record<string, boolean> = {};
  page.on("response", (response) => {
    const name = new URL(response.url()).pathname.replace("/assets/", "");
    if (name === "page.css" || name === "main.js") files[name] = response.fromServiceWorker();
  });
  return files;
}

/** Styled (page.css applied) and running (main.js opens the palette on a key). */
async function expectWorking(page: Page, timeout?: number): Promise<void> {
  // main.js, a module script, has run by the load event; a key pressed before it would be lost.
  await page.waitForLoadState("load", { timeout });
  await expect(page.locator(".tile-name").first()).toHaveCSS("font-family", /Inter Variable/, {
    timeout,
  });
  await page.keyboard.press("p");
  await expect(page.locator("dialog.palette")).toBeVisible({ timeout });
}
