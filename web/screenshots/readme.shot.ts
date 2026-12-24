import { mkdirSync, writeFileSync } from "node:fs";
import { type Browser, expect, type Page, test } from "@playwright/test";
import type { Notifications } from "../src/generated/api";

// The README's screenshots: each scene in the light and the dark theme, written to
// docs/screenshots/<scene>-<theme>.webp (docs/development/decisions/examples.md). Every run draws
// the same page: the clock and the weather are fixed, the notifications are always as old, the
// widgets read the fake apps' recorded answers, and the browser's font cache is warm, so Inter
// (font-display: optional) is drawn.

// A Tuesday morning in Berlin, the sample's weather place.
const NOW = new Date("2026-12-15T09:41:00+01:00");
const TIME_ZONE = "Europe/Berlin";
// The newest notification's time. The others keep their distance to it.
const NEWEST = new Date("2026-12-15T09:37:00+01:00");
// The server cannot reach Open-Meteo (playwright.config.ts), so the page's request is answered
// here.
const WEATHER = {
  temperature: 4.5,
  icon: "partly-cloudy-day",
  description: "Partly cloudy",
  place: "Berlin",
};

const OUT_DIR = new URL("../../docs/screenshots/", import.meta.url);
// Far smaller than the PNG, with text and the glass gradients still clean at 2x.
const WEBP_QUALITY = 0.9;

type Scene = {
  name: string;
  viewport: { width: number; height: number };
  phone?: boolean;
  query?: string; // typed into the search palette
  // Opened by the Home tab's Other apps button, with this app chosen to fill the preview.
  otherApps?: string;
};

// Wide enough for four columns of tiles.
const DESKTOP = { width: 1680, height: 800 };
const DESKTOP_TALL = { width: 1680, height: 1050 };
const PHONE = { width: 390, height: 844 };
const SCENES: Scene[] = [
  { name: "home-desktop", viewport: DESKTOP_TALL },
  // The button's own query lists the apps off the page; Radarr 4K's preview shows its figures.
  { name: "search-desktop", viewport: DESKTOP, otherApps: "Radarr 4K" },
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
  await answerForNow(page);
  // The first visit fills the HTTP cache with the fonts; the second draws in them.
  await page.goto("/");
  await settled(page);
  await page.goto("/");
  await settled(page);

  // No caret in the search field: it blinks, so two runs would differ.
  await page.addStyleTag({ content: "* { caret-color: transparent !important; }" });
  if (scene.query) {
    await page.keyboard.type(scene.query);
    await expect(page.getByRole("combobox")).toHaveValue(scene.query);
    await expect(page.locator("#search-results")).toBeVisible();
  }
  if (scene.otherApps) {
    await openOtherApps(page, scene.otherApps);
  }
  const png = await page.screenshot();
  await context.close();
  return png;
}

async function openOtherApps(page: Page, app: string): Promise<void> {
  await page.locator("#tab-home .other-apps").click();
  await expect(page.getByRole("combobox")).toHaveValue("is:hidden tab:Home ");
  const selected = page.locator('.palette-row[aria-selected="true"] .palette-name');
  for (let i = 0; i < 10 && (await selected.textContent()) !== app; i++) {
    await page.keyboard.press("ArrowDown");
  }
  await expect(selected).toHaveText(app);
  // The preview's figures arrive after the row is chosen.
  await expect(page.locator(".palette-preview .preview-body .widget")).toHaveAttribute(
    "data-widget-state",
    "ok",
  );
}

/**
 * Answers the weather, and moves the notifications so that the newest is from NEWEST.
 * A script in the page rather than page.route, which would turn off the HTTP cache the fonts are
 * read from.
 */
async function answerForNow(page: Page): Promise<void> {
  await page.addInitScript(
    ({ weather, newest }) => {
      const fetchFromNetwork = window.fetch.bind(window);
      window.fetch = async (input, init) => {
        const url = String(input);
        if (url.endsWith("/api/weather")) return Response.json(weather);
        const response = await fetchFromNetwork(input, init);
        if (!url.endsWith("/api/notifications")) return response;
        const answer = (await response.json()) as Notifications;
        const moved = newest / 1000 - (answer.messages[0]?.time ?? 0);
        for (const message of answer.messages) message.time += moved;
        return Response.json(answer);
      };
    },
    { weather: WEATHER, newest: NEWEST.getTime() },
  );
}

async function settled(page: Page): Promise<void> {
  await expect(page.locator(".weather")).toBeVisible();
  await expect(page.locator("[aria-busy='true']")).toHaveCount(0);
  await expect(page.locator(".tab:first-child [data-status='unknown']")).toHaveCount(0);
  await page.evaluate(() => document.fonts.ready);
}

/** Chromium's own encoder (libwebp), so no other tool is needed. */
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
