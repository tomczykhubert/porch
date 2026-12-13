// The `test` every spec imports instead of Playwright's own: after each test it waits for the
// Service Worker of every page the test opened, so no install outlives its test.
//
// A page installs its worker after its load event. WebKit finishes an install even after the test
// closes the page, so the install's fetches (the page's icons, #136) would land in the next test's
// request log, after that test reset it. A fixture, not an `afterEach` in each spec: it applies to
// every test of every spec without a line to remember, and it sees the pages a test opens with
// `context.newPage()` as well as the `page` fixture.

import { test as base, type Page } from "@playwright/test";

export { expect } from "@playwright/test";

export const test = base.extend<{ workersSettled: undefined }>({
  workersSettled: [
    async ({ context }, use) => {
      await use(undefined);
      for (const page of context.pages()) await waitForWorker(page);
    },
    { auto: true },
  ],
});

// Waits until the page's worker, if it has a registration, is active. Nothing to wait for where the
// test blocked workers, the kill switch retired the registration, or the page is not Porch's (the
// login page, about:blank): there is no registration, so `ready` (which would never settle) is not
// awaited. A page that is mid-navigation or already gone has no install of its own to wait for.
async function waitForWorker(page: Page): Promise<void> {
  try {
    await page.evaluate(async () => {
      const worker = navigator.serviceWorker;
      if (worker && (await worker.getRegistration())) await worker.ready;
    });
  } catch {
    // The page was closed or navigated away while we looked.
  }
}
