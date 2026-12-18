// The `test` every spec imports instead of Playwright's own: after each test it waits for the
// Service Worker of every page the test opened, so no install outlives its test.
//
// WebKit finishes an install even after the test closes the page, so the install's fetches would
// land in the next test's request log. A fixture, not an `afterEach`: it also sees the pages a test
// opens with `context.newPage()`.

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

// Without a registration (workers blocked, the kill switch, a page that is not Porch's), `ready`
// would never settle, so it is not awaited.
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
