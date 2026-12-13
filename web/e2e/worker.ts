import type { BrowserContext, Page } from "@playwright/test";
import { expect } from "./test";

// What the Service Worker, session and font specs share: a visit that installs the worker, and
// what a test reads back from the worker's caches and the page it serves.

/** One visit: it installs the worker, which stores the page and its files before it is ready. */
export async function warm(context: BrowserContext): Promise<Page> {
  const page = await context.newPage();
  await page.goto("/");
  await page.evaluate(() => navigator.serviceWorker.ready.then(() => undefined));
  return page;
}

/** Whether a worker cache holds the marker its precache writes last (all files stored). */
export async function hasCompleteCache(page: Page): Promise<boolean> {
  return page.evaluate(async () => {
    for (const name of await caches.keys()) {
      if (await (await caches.open(name)).match("/porch-cache-complete")) return true;
    }
    return false;
  });
}

/** The icon paths the worker's caches hold, sorted. */
export async function cachedIcons(page: Page): Promise<string[]> {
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

/** Records, as the page loads, whether page.css and main.js came from the worker. */
export function servedFiles(page: Page): Record<string, boolean> {
  const files: Record<string, boolean> = {};
  page.on("response", (response) => {
    const name = new URL(response.url()).pathname.replace("/assets/", "");
    if (name === "page.css" || name === "main.js") files[name] = response.fromServiceWorker();
  });
  return files;
}

/** Styled (page.css applied) and running (main.js opens the palette on a key). */
export async function expectWorking(page: Page, timeout?: number): Promise<void> {
  // main.js, a module script, has run by the load event; a key pressed before it would be lost.
  await page.waitForLoadState("load", { timeout });
  await expect(page.locator(".tile-name").first()).toHaveCSS("font-family", /Inter Variable/, {
    timeout,
  });
  await page.keyboard.press("p");
  await expect(page.locator("dialog.palette")).toBeVisible({ timeout });
}
