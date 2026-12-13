import type { Page } from "@playwright/test";
import { expect, test } from "./test";

// App statuses when the page comes back with the browser's Back button (the back-forward cache).
//
// Chromium only. Playwright's Chromium starts without its back-forward cache and its headless
// shell never restores a page; the full Chromium (`channel: "chromium"`) with that flag removed
// does. Playwright's WebKit never restores a page from its page cache (a plain page loses its
// state on Back), so there is no restore to test there.
test.use({
  launchOptions: { channel: "chromium", ignoreDefaultArgs: ["--disable-back-forward-cache"] },
});
test.skip(({ browserName }) => browserName !== "chromium", "WebKit has no back-forward cache here");

// Answers /api/status with the state the test sets: the fake apps cannot change theirs.
async function serveStatuses(page: Page, keys: string[]): Promise<(state: string) => void> {
  let state = "up";
  await page.route("**/api/status", (route) =>
    route.fulfill({
      json: Object.fromEntries(keys.map((key) => [key, state])),
      headers: { "Cache-Control": "no-store" },
    }),
  );
  return (next) => {
    state = next;
  };
}

// Regression test for #156: a status shows its new state when the page is restored from the
// back-forward cache.
test("a status shows its new state when the page is restored from the back-forward cache", async ({
  page,
  request,
}) => {
  const html = await (await request.get("/")).text();
  const keys = [...html.matchAll(/data-status-key="([^"]+)"/g)].map((m) => m[1] ?? "");
  expect(keys.length).toBeGreaterThan(0);
  const setState = await serveStatuses(page, keys);
  // Safari may send no visibilitychange when a page is restored (src/sessioncheck.ts), where
  // Chromium does: the page must not hear it, or its own refresh on visibility would hide a
  // missing refresh on pageshow.
  await page.addInitScript(() => {
    document.addEventListener(
      "visibilitychange",
      (event) => event.stopImmediatePropagation(),
      true,
    );
  });

  const label = page.locator("[data-status-key]").first();
  // The page's first refresh comes 2 s after load; leaving before it would only postpone it.
  const firstRefresh = page.waitForResponse("**/api/status");
  await page.goto("/");
  await firstRefresh;
  await expect(label).toHaveAttribute("data-status", "up");
  // A restored page keeps its own state: the flag below survives only a real restore.
  await page.evaluate(() => {
    const win = window as unknown as { restored?: boolean };
    window.addEventListener("pageshow", (event) => {
      win.restored = event.persisted;
    });
  });

  await page.goto("/healthz");
  setState("down");
  // "commit": a restored page fires no load event, which the default wait would never see.
  await page.goBack({ waitUntil: "commit" });

  await expect
    .poll(() => page.evaluate(() => (window as unknown as { restored?: boolean }).restored))
    .toBe(true);
  await expect(label).toHaveAttribute("data-status", "down", { timeout: 1500 });
});
