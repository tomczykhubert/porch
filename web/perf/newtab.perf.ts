import {
  type APIRequestContext,
  type BrowserContext,
  type CDPSession,
  expect,
  type Page,
  test,
} from "@playwright/test";
import { PERF } from "../e2e/ports";
import { budget } from "./budget";
import { formatTable, type Metric, median, overBudget } from "./report";

// How fast a new tab becomes usable on a warm browser behind a forward-auth proxy that costs
// 200 ms per request (docs/design.md §9): two warm-up visits, then new tabs, each probed with a
// key press every 10 ms from its first moment. Prints the medians; fails above the budgets. When
// the widgets' figures are on screen is printed too: they come after the page, by design.

const TABS = 10;
const PROBE_EVERY_MS = 10;
const PROBE_GIVE_UP_MS = 5000;
// Longer than a whole round of asking for the widgets' figures (10 s).
const FIGURES_GIVE_UP_MS = 12_000;
// Longer than the stand-in's 200 ms delay: no answer can still be on its way after this much quiet.
const QUIET_MS = 400;
// The stand-in's control API, on the login server: not proxied, so not in the request log.
const CONTROL = `http://127.0.0.1:${PERF.loginPage}/_control`;

/** What one new tab measured; times count from the start of its navigation. */
type Tab = { typing: number; tiles: number; load: number; requests: number; figures: number };

test("a new tab behind a 200 ms proxy: typing, tiles, load, requests, figures", async ({
  context,
  request,
}) => {
  const seen = {
    paletteOpenedAt: await watchPaletteOpening(context),
    figuresAt: await watchFigures(context),
  };
  await warmUp(context);
  const tabs: Tab[] = [];
  for (let n = 1; n <= TABS; n++) {
    tabs.push(await measureTab(context, request, seen, n));
  }
  const mainJs = await (await request.get("/assets/main.js")).body();

  const metrics = toMetrics(tabs, await gzipSize(mainJs));
  console.log(`\n${formatTable(metrics)}\n`);
  expect(overBudget(metrics), "over budget").toEqual([]);
});

/**
 * Records, per page, when the search palette first opened, as the page's own clock saw it. The
 * observer is installed before any of the page's scripts run, so it never misses the opening.
 */
async function watchPaletteOpening(context: BrowserContext): Promise<Map<Page, number>> {
  const openedAt = new Map<Page, number>();
  await context.exposeBinding("porchPerfPaletteOpened", ({ page }, t: number) => {
    if (!openedAt.has(page)) openedAt.set(page, t);
  });
  await context.addInitScript(() => {
    const report = (window as unknown as { porchPerfPaletteOpened: (t: number) => void })
      .porchPerfPaletteOpened;
    new MutationObserver((_, observer) => {
      if (!document.querySelector("dialog.palette[open]")) return;
      observer.disconnect();
      report(performance.now());
    }).observe(document, { subtree: true, attributes: true, attributeFilter: ["open"] });
  });
  return openedAt;
}

/**
 * Records, per page, when every widget first showed figures or said why it has none: no widget
 * waiting for them any more, as the page's own clock saw it.
 */
async function watchFigures(context: BrowserContext): Promise<Map<Page, number>> {
  const shownAt = new Map<Page, number>();
  await context.exposeBinding("porchPerfFiguresShown", ({ page }, t: number) => {
    if (!shownAt.has(page)) shownAt.set(page, t);
  });
  await context.addInitScript(() => {
    const report = (window as unknown as { porchPerfFiguresShown: (t: number) => void })
      .porchPerfFiguresShown;
    new MutationObserver((_, observer) => {
      const widgets = document.querySelectorAll("[data-widget-state]");
      if (widgets.length === 0 || document.querySelector('[data-widget-state="pending"]')) return;
      observer.disconnect();
      report(performance.now());
    }).observe(document, {
      subtree: true,
      attributes: true,
      attributeFilter: ["data-widget-state"],
    });
  });
  return shownAt;
}

/** Two visits, so the browser is warm: what it caches between tabs is cached. */
async function warmUp(context: BrowserContext): Promise<void> {
  for (let i = 0; i < 2; i++) {
    const page = await context.newPage();
    await page.goto("/");
    await page.waitForLoadState("networkidle");
    await page.close();
  }
}

/**
 * Opens one new tab and measures it. The log is reset once the previous tab's requests are over.
 * Requests are counted once the page is quiet, before waiting for the figures: a retry while an
 * app is slow is in the figures' time, not in the request budget.
 */
async function measureTab(
  context: BrowserContext,
  request: APIRequestContext,
  seen: { paletteOpenedAt: Map<Page, number>; figuresAt: Map<Page, number> },
  n: number,
): Promise<Tab> {
  await quietRequestTotal(request);
  await request.post(`${CONTROL}/requests/reset`);
  const page = await context.newPage();
  const cdp = await context.newCDPSession(page);
  const navigation = page.goto("/");
  const typing = await probeTyping(cdp, () => seen.paletteOpenedAt.get(page), n);
  await navigation;
  await page.waitForLoadState("networkidle");
  const { tiles, load } = await readTimings(page);
  expect(tiles, `tab ${n} painted`).toBeDefined();
  // Without the icons directory beside the config, tiles show initials: a lighter page measured.
  expect(await drawnIcons(page), `tab ${n}: tile icons drawn`).toBeGreaterThan(0);
  const requests = await quietRequestTotal(request);
  await expect
    .poll(() => seen.figuresAt.has(page), {
      message: `figures on screen in tab ${n}`,
      timeout: FIGURES_GIVE_UP_MS,
    })
    .toBe(true);
  // Widgets that all say why they have no figures settle too: that time measures no figures.
  expect(
    await page.locator('[data-widget-state="ok"]').count(),
    `tab ${n}: widgets with figures`,
  ).toBeGreaterThan(0);
  await page.close();
  return {
    typing,
    tiles: tiles as number,
    load,
    requests,
    figures: seen.figuresAt.get(page) as number,
  };
}

/**
 * The stand-in's request count once it has stopped changing. Playwright's "networkidle" sees only
 * the page's own requests, not those the Service Worker makes (the page refreshed in the
 * background), and the stand-in logs a request only once it has answered (after its 200 ms delay),
 * so the count must hold still for longer than that.
 */
async function quietRequestTotal(request: APIRequestContext): Promise<number> {
  const read = async () =>
    ((await (await request.get(`${CONTROL}/requests`)).json()) as { total: number }).total;
  let total = await read();
  let stillSince = Date.now();
  while (Date.now() - stillSince < QUIET_MS) {
    await sleep(100);
    const now = await read();
    if (now !== total) [total, stillSince] = [now, Date.now()];
  }
  return total;
}

/**
 * Presses a key every 10 ms until the palette opens, as someone typing at once would, and returns
 * when it opened. Keys pressed before the page can take them are lost, as they would be for a
 * person. Key i is due at start + i × 10 ms, so the time a press takes does not stretch the interval.
 */
async function probeTyping(
  cdp: CDPSession,
  openedAt: () => number | undefined,
  n: number,
): Promise<number> {
  const start = Date.now();
  for (let due = start; due - start < PROBE_GIVE_UP_MS; due += PROBE_EVERY_MS) {
    await sleep(due - Date.now());
    await pressKey(cdp, "p");
    const t = openedAt();
    if (t !== undefined) return t;
  }
  throw new Error(`palette did not open within ${PROBE_GIVE_UP_MS / 1000} s in tab ${n}`);
}

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, Math.max(0, ms)));
}

/** A real key press through the browser's input pipeline, not a synthetic DOM event. */
async function pressKey(cdp: CDPSession, key: string): Promise<void> {
  const code = `Key${key.toUpperCase()}`;
  const keyCode = key.toUpperCase().charCodeAt(0);
  await cdp.send("Input.dispatchKeyEvent", {
    type: "keyDown",
    key,
    code,
    text: key,
    windowsVirtualKeyCode: keyCode,
  });
  await cdp.send("Input.dispatchKeyEvent", {
    type: "keyUp",
    key,
    code,
    windowsVirtualKeyCode: keyCode,
  });
}

/**
 * The first contentful paint (the tiles are in the server-rendered HTML, so they paint with the
 * page) and the load event, from the page's own clock.
 */
async function readTimings(page: Page): Promise<{ tiles: number | undefined; load: number }> {
  return page.evaluate(() => {
    const nav = performance.getEntriesByType("navigation")[0] as
      | PerformanceNavigationTiming
      | undefined;
    return {
      tiles: performance.getEntriesByName("first-contentful-paint")[0]?.startTime,
      load: nav?.loadEventStart ?? Number.NaN,
    };
  });
}

/** How many tile icons the page has drawn: an image that failed to load has no width. */
async function drawnIcons(page: Page): Promise<number> {
  return page
    .locator("img.tile-icon")
    .evaluateAll(
      (images) => images.filter((img) => (img as HTMLImageElement).naturalWidth > 0).length,
    );
}

/** The size of the given bytes gzipped, as a compressing proxy in front of Porch would send them. */
async function gzipSize(bytes: Uint8Array): Promise<number> {
  // Copied: a Blob takes only a view of a plain ArrayBuffer, and Playwright's body may be shared.
  const compressed = new Blob([new Uint8Array(bytes)])
    .stream()
    .pipeThrough(new CompressionStream("gzip"));
  return (await new Response(compressed).arrayBuffer()).byteLength;
}

function toMetrics(tabs: Tab[], mainJsGzip: number): Metric[] {
  const medianOf = (pick: (t: Tab) => number) => median(tabs.map(pick));
  return [
    {
      name: "typing opens the palette",
      unit: "ms",
      median: medianOf((t) => t.typing),
      budget: budget.typingMs,
      target: 50,
    },
    {
      name: "tiles on screen",
      unit: "ms",
      median: medianOf((t) => t.tiles),
      budget: budget.tilesMs,
      target: 100,
    },
    { name: "load event", unit: "ms", median: medianOf((t) => t.load) },
    {
      name: "requests to the server",
      unit: "requests",
      median: medianOf((t) => t.requests),
      budget: budget.requests,
    },
    { name: "main.js (gzip)", unit: "bytes", median: mainJsGzip, budget: budget.mainJsGzipBytes },
    // Printed, not held to a budget: the figures come after the page by design (§7).
    { name: "figures on screen", unit: "ms", median: medianOf((t) => t.figures) },
  ];
}
