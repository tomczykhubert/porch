import { mkdirSync, writeFileSync } from "node:fs";
import { type Browser, expect, type Page, test } from "@playwright/test";

// The README's screenshots: three scenes, each in the light and the dark theme, written to
// docs/screenshots/<scene>-<theme>.webp (docs/development/decisions/examples.md). Every run draws the same
// page: the clock and the weather are fixed below, the widgets read the fake apps' recorded
// answers, and the browser's font cache is warm, so Inter (font-display: optional) is drawn as a
// regular visitor sees it.

// A Tuesday morning in Berlin, the sample's weather place.
const NOW = new Date("2026-12-15T09:41:00+01:00");
const TIME_ZONE = "Europe/Berlin";
// The weather the clock card shows. The server cannot reach Open-Meteo (see playwright.config.ts),
// so the page's request for it is answered here.
const WEATHER = {
  temperature: 4.5,
  icon: "partly-cloudy-day",
  description: "Partly cloudy",
  place: "Berlin",
};

const OUT_DIR = new URL("../../docs/screenshots/", import.meta.url);
// WebP quality: about a tenth of the PNG's size, text and the glass gradients still clean at 2x.
const WEBP_QUALITY = 0.9;

type Scene = {
  name: string;
  viewport: { width: number; height: number };
  phone?: boolean;
  // A window as tall as the whole tab. Not Playwright's fullPage, which keeps the page's
  // background the height of the first screen and cuts its light off below it.
  wholeTab?: boolean;
  query?: string; // typed into the search palette
};

const DESKTOP = { width: 1280, height: 800 };
const PHONE = { width: 390, height: 844 };
const SCENES: Scene[] = [
  { name: "home-desktop", viewport: DESKTOP, wholeTab: true },
  // "ro" finds every kind of result: apps with and without a logo, a group link by its address,
  // a site and the web search.
  { name: "search-desktop", viewport: DESKTOP, query: "ro" },
  { name: "home-phone", viewport: PHONE, phone: true },
];

for (const scene of SCENES) {
  for (const theme of ["light", "dark"] as const) {
    test(`${scene.name}-${theme}`, async ({ browser }) => {
      const png = await capture(browser, scene, theme);
      mkdirSync(OUT_DIR, { recursive: true });
      writeFileSync(new URL(`${scene.name}-${theme}.webp`, OUT_DIR), await toWebP(browser, png));
    });
  }
}

/** Opens the page in a scene's window and theme once everything on it has settled. */
async function capture(browser: Browser, scene: Scene, theme: "light" | "dark"): Promise<Buffer> {
  const context = await browser.newContext({
    viewport: scene.viewport,
    deviceScaleFactor: 2,
    isMobile: scene.phone ?? false,
    hasTouch: scene.phone ?? false,
    colorScheme: theme,
    timezoneId: TIME_ZONE,
    // Every visit is the server's page, not the worker's copy, so both visits below are alike.
    serviceWorkers: "block",
  });
  const page = await context.newPage();
  await page.clock.setFixedTime(NOW);
  await answerWeather(page);
  // The first visit fills the HTTP cache with the fonts (and measures the tab); the second draws
  // in them.
  await page.goto("/");
  await settled(page);
  if (scene.wholeTab) {
    const height = await page.evaluate(() => document.documentElement.scrollHeight);
    await page.setViewportSize({ width: scene.viewport.width, height });
  }
  await page.goto("/");
  await settled(page);

  // No caret in the search field: it blinks, so two runs would differ.
  await page.addStyleTag({ content: "* { caret-color: transparent !important; }" });
  if (scene.query) {
    await page.keyboard.type(scene.query);
    await expect(page.getByRole("combobox")).toHaveValue(scene.query);
    await expect(page.locator("#search-results")).toBeVisible();
  }
  const png = await page.screenshot();
  await context.close();
  return png;
}

/**
 * Answers the page's weather request with WEATHER. A script in the page rather than page.route,
 * which would turn off the HTTP cache the fonts are read from.
 */
async function answerWeather(page: Page): Promise<void> {
  await page.addInitScript((weather) => {
    const fetchFromNetwork = window.fetch.bind(window);
    window.fetch = (input, init) =>
      String(input).endsWith("/api/weather")
        ? Promise.resolve(Response.json(weather))
        : fetchFromNetwork(input, init);
  }, WEATHER);
}

/** Waits for the weather, the widgets' figures, the Home tab's statuses and the fonts. */
async function settled(page: Page): Promise<void> {
  await expect(page.locator(".weather")).toBeVisible();
  await expect(page.locator("[aria-busy='true']")).toHaveCount(0);
  await expect(page.locator(".tab:first-child [data-status='unknown']")).toHaveCount(0);
  await page.evaluate(() => document.fonts.ready);
}

/** Re-encodes a PNG as WebP with Chromium's own encoder (libwebp), so no other tool is needed. */
async function toWebP(browser: Browser, png: Buffer): Promise<Buffer> {
  const page = await browser.newPage();
  const dataURL = await page.evaluate(
    async ({ base64, quality }) => {
      const image = new Image();
      image.src = `data:image/png;base64,${base64}`;
      await image.decode();
      const canvas = document.createElement("canvas");
      canvas.width = image.naturalWidth;
      canvas.height = image.naturalHeight;
      canvas.getContext("2d")?.drawImage(image, 0, 0);
      return canvas.toDataURL("image/webp", quality);
    },
    { base64: png.toString("base64"), quality: WEBP_QUALITY },
  );
  await page.close();
  return Buffer.from(dataURL.slice(dataURL.indexOf(",") + 1), "base64");
}
