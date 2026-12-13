import type { APIRequestContext, BrowserContext, Page } from "@playwright/test";
import { E2E } from "./ports";
import { expect, test } from "./test";

// The Service Worker (docs/design.md §5.2): from the second visit a new tab is the worker's copy of
// the page and its files, without waiting for the proxy; a cached page is never served without its
// files; and without a worker the page works as before. What happens after a logout is in
// session.spec.ts.

// The stand-in's control API, on its login server (see web/playwright.config.ts).
const CONTROL = `http://127.0.0.1:${E2E.loginPage}/_control`;

type LoggedRequest = { path: string; status: number };

// The stand-in's state is shared by every test (one browser session at a real identity provider),
// which is why the e2e tests run one at a time.
test.beforeEach(async ({ request }) => logIn(request));
test.afterEach(async ({ request }) => logIn(request));

test("from the second visit, a new tab is the worker's page and files, without waiting for the server", async ({
  context,
  request,
  browserName,
}) => {
  const warmed = await warm(context);
  // Browsers evict their HTTP cache (design §5.1): Chromium's would answer what the worker lacks.
  if (browserName === "chromium") {
    await (await context.newCDPSession(warmed)).send("Network.clearBrowserCache");
  }
  await request.post(`${CONTROL}/requests/reset`);
  // A proxy this slow would show: the tab must be working long before it could answer.
  await request.post(`${CONTROL}/state`, { data: { delay_ms: 3000 } });

  const page = await context.newPage();
  const files = servedFiles(page);
  const document = await page.goto("/", { timeout: 1500 });
  expect(document?.fromServiceWorker(), "the page").toBe(true);
  await expectWorking(page, 1500);
  expect(files).toEqual({ "page.css": true, "main.js": true });
  // Nor its icons: the worker stored the ones the page links with the page.
  expect(
    (await requests(request)).filter(
      (r) => r.path.startsWith("/assets/") || r.path.startsWith("/icons/"),
    ),
  ).toEqual([]);
});

test("an icon the page links that the cache lacks (added or replaced since) is stored behind the next tab", async ({
  context,
}) => {
  const first = await warm(context);
  // Shop is a site: its icon is only in the palette's data, so no tab asks for it on its own.
  await first.evaluate(async () => {
    for (const name of await caches.keys()) {
      const cache = await caches.open(name);
      for (const entry of await cache.keys()) {
        if (new URL(entry.url).pathname === "/icons/shop.svg") await cache.delete(entry);
      }
    }
  });
  expect(await cachedIcons(first)).not.toContain("/icons/shop.svg");

  const tab = await context.newPage();
  const document = await tab.goto("/");
  expect(document?.fromServiceWorker(), "the page").toBe(true);
  await expect.poll(() => cachedIcons(tab)).toContain("/icons/shop.svg");
});

test("the page links its icons: images the server lets browsers keep, answered by the worker from then on", async ({
  context,
  request,
}) => {
  await warm(context);
  const page = await context.newPage();
  await page.goto("/");
  const icons = [
    { link: 'link[rel="icon"][type="image/svg+xml"]', file: "favicon.svg", type: "image/svg+xml" },
    { link: 'link[rel="icon"][type="image/png"]', file: "favicon-32.png", type: "image/png" },
    { link: 'link[rel="apple-touch-icon"]', file: "apple-touch-icon.png", type: "image/png" },
  ];
  const addresses: string[] = [];
  for (const icon of icons) {
    const address = (await page.locator(icon.link).getAttribute("href")) ?? "";
    expect(address, icon.file).toContain(`/assets/${icon.file}?v=`);
    const answer = await request.get(address);
    expect(answer.headers()["content-type"], icon.file).toBe(icon.type);
    expect(answer.headers()["cache-control"], icon.file).toContain("immutable");
    addresses.push(address);
  }

  await request.post(`${CONTROL}/requests/reset`);
  // "reload" skips the browser's own cache, so only the worker can answer without the server.
  const answered = await page.evaluate(
    (urls) => Promise.all(urls.map(async (url) => (await fetch(url, { cache: "reload" })).ok)),
    addresses,
  );
  expect(answered).toEqual([true, true, true]);
  expect((await requests(request)).filter((r) => r.path.startsWith("/assets/"))).toEqual([]);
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
  await expect(tab).toHaveURL(new RegExp(`:${E2E.loginPage}/`));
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
  // main.js, a module script, has run by the load event; a key pressed before it would be lost.
  await page.waitForLoadState("load", { timeout });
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
