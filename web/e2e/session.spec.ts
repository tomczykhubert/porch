import {
  type APIRequestContext,
  type BrowserContext,
  expect,
  type Page,
  test,
} from "@playwright/test";

// The session scenarios (docs/design.md §5.2 and §5.4): a page from the Service Worker's cache
// never outlives the session, leaves through exactly one navigation (no loop), is never bare, and
// never shows one account's page to another. Each starts with the worker installed.

const CONTROL = "http://127.0.0.1:18001/_control";
const LOGIN = /:18001\/login/;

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
  await tab.goto("/#tab-home", { waitUntil: "commit" });
  await expectSettledOn(tab, LOGIN, commits, 2);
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
  await setState(request, { logged_in: false });

  await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange")));
  await expect(page).toHaveURL(LOGIN, { timeout: 6000 });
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
  await expectSettledOn(tab, /:18000\/$/, commits, 2);
  await expect(tab.locator(".tile-name")).toHaveCount(0);
});

test("another account in the same browser gets its own page, with nothing of the first", async ({
  context,
  request,
}) => {
  await warm(context);
  await setState(request, { user: "bob", groups: ["users"] });

  const tab = await context.newPage();
  const commits = countCommits(tab);
  await tab.goto("/", { waitUntil: "commit" });
  await expectSettledOn(tab, /:18000\/$/, commits, 2);
  await expect(tab.locator(".tile-name").first()).toBeVisible();
  await expect(tab.getByRole("link", { name: "Code" })).toHaveCount(0);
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
  await expect(tab).toHaveURL(/:18000\/$/);
  await expectWorking(tab);

  // The worker is ready again from this page; the next tab is its copy, not the server's: with a
  // proxy this slow, a tab that waited for the server could not be working in time.
  await tab.evaluate(() => navigator.serviceWorker.ready.then(() => undefined));
  await setState(request, { delay_ms: 3000 });
  const next = await context.newPage();
  await next.goto("/", { timeout: 1500 });
  await expectWorking(next, 1500);
});

test("offline, the cached page stays", async ({ context }) => {
  await warm(context);
  await context.setOffline(true);
  try {
    const tab = await context.newPage();
    await tab.goto("/");
    await expectWorking(tab);
    await tab.waitForTimeout(2000);
    await expect(tab).toHaveURL(/:18000\/$/);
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
  });
}

async function setState(request: APIRequestContext, state: Record<string, unknown>): Promise<void> {
  await request.post(`${CONTROL}/state`, { data: state });
}

/** One visit: it installs the worker, which stores the page and its files before it is ready. */
async function warm(context: BrowserContext): Promise<Page> {
  const page = await context.newPage();
  await page.goto("/");
  await page.evaluate(() => navigator.serviceWorker.ready.then(() => undefined));
  return page;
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
