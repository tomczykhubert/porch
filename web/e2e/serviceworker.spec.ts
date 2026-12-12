import {
  type APIRequestContext,
  type BrowserContext,
  expect,
  type Page,
  test,
} from "@playwright/test";

// The Service Worker (docs/design.md §5.2): from the second visit a new tab is the worker's copy of
// the page and its files, without waiting for the proxy; a login redirect never replaces that copy;
// and without a worker the page works as before.

// The stand-in's control API, on its login server (see web/playwright.config.ts).
const CONTROL = "http://127.0.0.1:18001/_control";

type LoggedRequest = { path: string; status: number };

// The stand-in's state is shared by every test (one browser session at a real identity provider),
// which is why the e2e tests run one at a time.
test.beforeEach(async ({ request }) => logIn(request));
test.afterEach(async ({ request }) => logIn(request));

test("from the second visit, a new tab is the worker's page and files, without waiting for the server", async ({
  context,
  request,
}) => {
  await warm(context);
  await request.post(`${CONTROL}/requests/reset`);
  // A proxy this slow would show: the tab must be working long before it could answer.
  await request.post(`${CONTROL}/state`, { data: { delay_ms: 3000 } });

  const page = await context.newPage();
  const files = servedFiles(page);
  const document = await page.goto("/", { timeout: 1500 });
  expect(document?.fromServiceWorker(), "the page").toBe(true);
  await expectWorking(page, 1500);
  expect(files).toEqual({ "page.css": true, "main.js": true });
  expect((await requests(request)).filter((r) => r.path.startsWith("/assets/"))).toEqual([]);
});

test("logged out, a new tab is still the styled, working page from the worker, also the next one", async ({
  context,
  request,
  browserName,
}) => {
  const warmPage = await warm(context);
  await request.post(`${CONTROL}/state`, { data: { logged_in: false } });
  if (browserName === "chromium") {
    // Nothing may come from the HTTP cache, which browsers evict (Safari overnight).
    await (await context.newCDPSession(warmPage)).send("Network.clearBrowserCache");
  }

  const first = await context.newPage();
  await first.goto("/");
  await expectWorking(first);
  // The worker refreshed the page in the background and got the login redirect; it must not keep it.
  await expect
    .poll(async () => (await requests(request)).some((r) => r.path === "/" && r.status === 302))
    .toBe(true);

  const second = await context.newPage();
  await second.goto("/");
  await expectWorking(second);
});

test("a page left in a cache that lost its files is not shown: logged out, the tab goes to the login", async ({
  context,
  request,
}) => {
  const page = await warm(context);
  // What a background refresh answered after a purge leaves behind: the cache re-created with
  // only the page in it. Served from there, the page would be bare (its files miss, the network
  // redirects them to the login, nothing runs).
  await page.evaluate(async () => {
    const name = (await caches.keys()).find((key) => key.startsWith("porch-"));
    if (!name) throw new Error("no worker cache");
    const key = new URL("/", location.href).href;
    const copy = await (await caches.open(name)).match(key);
    if (!copy) throw new Error("no cached page");
    await caches.delete(name);
    await (await caches.open(name)).put(key, copy);
  });
  await request.post(`${CONTROL}/state`, { data: { logged_in: false } });

  const tab = await context.newPage();
  await tab.goto("/");
  await expect(tab).toHaveURL(/:18001\//);
});

test.describe("without a Service Worker", () => {
  test.use({ serviceWorkers: "block" });

  test("the page works as before", async ({ page }) => {
    await page.goto("/");
    await page.goto("/");
    await expectWorking(page);
    expect(await page.evaluate(() => navigator.serviceWorker?.controller ?? null)).toBeNull();
  });
});

async function logIn(request: APIRequestContext): Promise<void> {
  await request.post(`${CONTROL}/state`, {
    data: { logged_in: true, user: "alice", groups: ["admins"], denial: "redirect", delay_ms: 200 },
  });
}

/** One visit: it installs the worker, which stores the page and its files before it is ready. */
async function warm(context: BrowserContext): Promise<Page> {
  const page = await context.newPage();
  await page.goto("/");
  await page.evaluate(() => navigator.serviceWorker.ready.then(() => undefined));
  return page;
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
  await expect(page.locator(".tile-name").first()).toHaveCSS("font-family", /Inter Variable/, {
    timeout,
  });
  await page.keyboard.press("p");
  await expect(page.locator("dialog.palette")).toBeVisible({ timeout });
}

async function requests(request: APIRequestContext): Promise<LoggedRequest[]> {
  const log: { requests: LoggedRequest[] | null } = await (
    await request.get(`${CONTROL}/requests`)
  ).json();
  return log.requests ?? [];
}
