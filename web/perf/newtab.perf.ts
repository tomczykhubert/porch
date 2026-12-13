import { appendFileSync } from "node:fs";
import {
  type APIRequestContext,
  type Browser,
  type BrowserContext,
  type CDPSession,
  devices,
  expect,
  type Page,
  test,
} from "@playwright/test";
import { PERF, PERF_BASE_SIDE } from "../e2e/ports";
import { budget, slowerThanBase } from "./budget";
import {
  formatComparison,
  formatTable,
  formatVerdict,
  type Metric,
  median,
  pairedDifference,
  upperMedian,
  verdict,
} from "./report";

// How fast a new tab becomes usable on a warm browser behind a forward-auth proxy that costs
// 200 ms per request (docs/design.md §9): two warm-up visits, then new tabs, each probed with a
// key press every 10 ms from its first moment. Prints the medians; fails above the budgets. When
// the widgets' figures are on screen is printed too: they come after the page, by design.
// With a base commit (`make perf PERF_BASE=…`, playwright.config.ts) both are measured in one
// browser, tab by tab, and it fails too when this checkout is slower than the base by more than
// allowed.

const TABS = 10;
// Fewer pairs leave too much noise: in a Linux container with one CPU, identical builds measured up
// to 54 ms apart with 20 pairs and 18 ms with 30; on CI, with 30, up to 20 ms (docs/design.md §9).
const PAIRS = 30;
const PROBE_EVERY_MS = 10;
const PROBE_GIVE_UP_MS = 5000;
// Longer than a whole round of asking for the widgets' figures (10 s).
const FIGURES_GIVE_UP_MS = 12_000;
// Longer than the stand-in's 200 ms delay: no answer can still be on its way after this much quiet.
const QUIET_MS = 400;
// What the table calls the base commit; set by the Makefile only when there is one.
const BASE_NAME = process.env.PERF_BASE_NAME || undefined;
// On main, the time budgets hold even when the base is over them too (report.ts, verdict).
const STRICT_BUDGETS = process.env.PERF_STRICT_BUDGETS === "1";

/** What one new tab measured; times count from the start of its navigation. */
type Tab = { typing: number; tiles: number; load: number; requests: number; figures: number };

/** A build being measured, in its own browser context: no cache or worker shared with another. */
type Side = {
  name: string;
  /** The stand-in in front of its Porch: the address the tabs open. */
  url: string;
  /** The stand-in's control API, on the login server: not proxied, so not in the request log. */
  control: string;
  context: BrowserContext;
  seen: { paletteOpenedAt: Map<Page, number>; figuresAt: Map<Page, number> };
  tabs: Tab[];
};

/** What one side measured: its tabs, in the order they were opened, and the size of its main.js. */
type Measured = { tabs: Tab[]; mainJsGzip: number };

test("a new tab behind a 200 ms proxy: typing, tiles, load, requests, figures", async ({
  browser,
  request,
}) => {
  const pr = await openSide(browser, "PR", PERF);
  const base = BASE_NAME ? await openSide(browser, BASE_NAME, PERF_BASE_SIDE) : undefined;
  const sides = base ? [base, pr] : [pr];
  for (const side of sides) await warmUp(side, request);
  // Tab by tab, not a round of each: the machine's speed drifts within a run, and two tabs opened
  // a few seconds apart see the same drift. Which side goes first alternates, so being the second
  // tab of a pair weighs on both alike.
  for (let n = 1; n <= (base ? PAIRS : TABS); n++) {
    const order = n % 2 === 1 ? sides : [...sides].reverse();
    for (const side of order) side.tabs.push(await measureTabSayingWhich(side, request, n));
  }

  const metrics = toMetrics(await measured(pr, request), base && (await measured(base, request)));
  const table = base ? formatComparison(metrics, base.name) : formatTable(metrics);
  const result = verdict(metrics, base?.name ?? "", STRICT_BUDGETS);
  const report = `${table}${formatVerdict(result)}`;
  console.log(`\n${report}\n`);
  writeJobSummary(report);
  expect(result.failures, "over budget or slower than allowed").toEqual([]);
});

/** Measures one tab; when it fails, the job summary says which side and tab before the run ends. */
async function measureTabSayingWhich(
  side: Side,
  request: APIRequestContext,
  n: number,
): Promise<Tab> {
  try {
    return await measureTab(side, request, n);
  } catch (error) {
    const tab = `${side.name}, tab ${n}`;
    const firstLine = (error instanceof Error ? error.message : String(error)).split("\n")[0] ?? "";
    // The tab's own checks already name it.
    writeJobSummary(`Failed: ${firstLine.startsWith(tab) ? firstLine : `${tab}: ${firstLine}`}`);
    throw error;
  }
}

/**
 * One side, in a fresh browser context with the config project's device, watching when the
 * palette opens and the figures show on its pages.
 */
async function openSide(
  browser: Browser,
  name: string,
  ports: { standIn: number; loginPage: number },
): Promise<Side> {
  const context = await browser.newContext({ ...devices["Desktop Chrome"] });
  return {
    name,
    url: `http://127.0.0.1:${ports.standIn}/`,
    control: `http://127.0.0.1:${ports.loginPage}/_control`,
    context,
    seen: {
      paletteOpenedAt: await watchPaletteOpening(context),
      figuresAt: await watchFigures(context),
    },
    tabs: [],
  };
}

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

/**
 * Two visits, so the browser is warm: what it caches between tabs is cached. The log is reset
 * after them, as after a tab (measureTab).
 */
async function warmUp(side: Side, request: APIRequestContext): Promise<void> {
  for (let i = 0; i < 2; i++) {
    const page = await side.context.newPage();
    await page.goto(side.url);
    await page.waitForLoadState("networkidle");
    await page.close();
  }
  await request.post(`${side.control}/requests/reset`);
}

/**
 * Opens one new tab and measures it. Requests are counted once the page is quiet, before waiting
 * for the figures: a retry while an app is slow is in the figures' time, not in the request budget,
 * so the log is reset once the tab is closed. What comes after that is counted with the side's next
 * tab: a request that comes late, such as the browser's check for a new worker about a second after
 * a tab's own requests, lands there whether the next tab follows at once (one side) or after the
 * other side's tab (side by side), and nothing is dropped unseen in between.
 */
async function measureTab(side: Side, request: APIRequestContext, n: number): Promise<Tab> {
  const tab = `${side.name}, tab ${n}`;
  const sincePreviousTab = await quietRequestTotal(request, side.control);
  await request.post(`${side.control}/requests/reset`);
  const page = await side.context.newPage();
  const cdp = await side.context.newCDPSession(page);
  const navigation = page.goto(side.url);
  const typing = await probeTyping(cdp, () => side.seen.paletteOpenedAt.get(page), tab);
  await navigation;
  await page.waitForLoadState("networkidle");
  const { tiles, load } = await readTimings(page);
  expect(tiles, `${tab} painted`).toBeDefined();
  // Without the icons directory beside the config, tiles show initials: a lighter page measured.
  expect(await drawnIcons(page), `${tab}: tile icons drawn`).toBeGreaterThan(0);
  const requests = sincePreviousTab + (await quietRequestTotal(request, side.control));
  await expect
    .poll(() => side.seen.figuresAt.has(page), {
      message: `figures on screen in ${tab}`,
      timeout: FIGURES_GIVE_UP_MS,
    })
    .toBe(true);
  // Widgets that all say why they have no figures settle too: that time measures no figures.
  expect(
    await page.locator('[data-widget-state="ok"]').count(),
    `${tab}: widgets with figures`,
  ).toBeGreaterThan(0);
  await page.close();
  await request.post(`${side.control}/requests/reset`);
  return {
    typing,
    tiles: tiles as number,
    load,
    requests,
    figures: side.seen.figuresAt.get(page) as number,
  };
}

/**
 * The stand-in's request count once it has stopped changing. Playwright's "networkidle" sees only
 * the page's own requests, not those the Service Worker makes (the page refreshed in the
 * background), and the stand-in logs a request only once it has answered (after its 200 ms delay),
 * so the count must hold still for longer than that.
 */
async function quietRequestTotal(request: APIRequestContext, control: string): Promise<number> {
  const read = async () =>
    ((await (await request.get(`${control}/requests`)).json()) as { total: number }).total;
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
  tab: string,
): Promise<number> {
  const start = Date.now();
  for (let due = start; due - start < PROBE_GIVE_UP_MS; due += PROBE_EVERY_MS) {
    await sleep(due - Date.now());
    await pressKey(cdp, "p");
    const t = openedAt();
    if (t !== undefined) return t;
  }
  throw new Error(`palette did not open within ${PROBE_GIVE_UP_MS / 1000} s in ${tab}`);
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

/** The side's tabs, with the gzip size of the main.js it serves. */
async function measured(side: Side, request: APIRequestContext): Promise<Measured> {
  const mainJs = await (await request.get(`${side.url}assets/main.js`)).body();
  return { tabs: side.tabs, mainJsGzip: await gzipSize(mainJs) };
}

/** The size of the given bytes gzipped, as a compressing proxy in front of Porch would send them. */
async function gzipSize(bytes: Uint8Array): Promise<number> {
  // Copied: a Blob takes only a view of a plain ArrayBuffer, and Playwright's body may be shared.
  const compressed = new Blob([new Uint8Array(bytes)])
    .stream()
    .pipeThrough(new CompressionStream("gzip"));
  return (await new Response(compressed).arrayBuffer()).byteLength;
}

function toMetrics(pr: Measured, base: Measured | undefined): Metric[] {
  const time = (pick: (t: Tab) => number, allowed?: number) =>
    compareTimes(pr.tabs.map(pick), base?.tabs.map(pick), allowed);
  const requests = (m: Measured) => upperMedian(m.tabs.map((t) => t.requests));
  return [
    {
      name: "typing opens the palette",
      unit: "ms",
      ...time((t) => t.typing, slowerThanBase.typingMs),
      budget: budget.typingMs,
      target: 50,
    },
    {
      name: "tiles on screen",
      unit: "ms",
      ...time((t) => t.tiles, slowerThanBase.tilesMs),
      budget: budget.tilesMs,
      target: 100,
    },
    { name: "load event", unit: "ms", ...time((t) => t.load) },
    {
      name: "requests to the server",
      unit: "requests",
      ...compareValues(requests(pr), base && requests(base)),
      budget: budget.requests,
    },
    {
      name: "main.js (gzip)",
      unit: "bytes",
      ...compareValues(pr.mainJsGzip, base?.mainJsGzip),
      budget: budget.mainJsGzipBytes,
    },
    // Printed, not held to a budget: the figures come after the page by design (§7).
    { name: "figures on screen", unit: "ms", ...time((t) => t.figures) },
  ];
}

/** A time's median and, beside a base, the base's median and the paired difference. */
function compareTimes(
  values: number[],
  baseValues: number[] | undefined,
  allowed?: number,
): Pick<Metric, "median" | "base"> {
  if (!baseValues) return { median: median(values) };
  const difference = pairedDifference(values, baseValues);
  return { median: median(values), base: { median: median(baseValues), difference, allowed } };
}

/**
 * A count or a size and, beside a base, the base's and the plain difference: they do not vary from
 * tab to tab, so there is nothing to pair.
 */
function compareValues(
  value: number,
  baseValue: number | undefined,
): Pick<Metric, "median" | "base"> {
  if (baseValue === undefined) return { median: value };
  return { median: value, base: { median: baseValue, difference: value - baseValue } };
}

/** In CI, adds the text to the job's summary, so it shows on the run's page without the log. */
function writeJobSummary(text: string): void {
  const summary = process.env.GITHUB_STEP_SUMMARY;
  if (summary) appendFileSync(summary, `## New-tab speed\n\n${text}\n`);
}
