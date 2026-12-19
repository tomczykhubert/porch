// The `test` every spec imports instead of Playwright's own, with two auto fixtures.
//
// `workersSettled` waits after each test for the Service Worker of every page the test opened:
// WebKit finishes an install even after the page closes, and its fetches would land in the next
// test's request log. A fixture, not an `afterEach`, so it also sees `context.newPage()` pages.
//
// `violations` fails a test on any Content-Security-Policy violation on a page it opened. A test
// that injects on purpose sets `policyViolations: "allow"`. Contexts a test makes with
// `browser.newContext()` get no listener.

import { test as base, expect, type Page } from "@playwright/test";

export { expect };

export type Violation = { directive: string; blocked: string; sample: string };

export const test = base.extend<{
  workersSettled: undefined;
  policyViolations: "fail" | "allow";
  violations: Violation[];
}>({
  workersSettled: [
    async ({ context }, use) => {
      await use(undefined);
      for (const page of context.pages()) await waitForWorker(page);
    },
    { auto: true },
  ],
  policyViolations: ["fail", { option: true }],
  violations: [
    async ({ context, policyViolations }, use) => {
      const seen: Violation[] = [];
      await context.exposeBinding("porchPolicyViolation", (_source, violation: Violation) => {
        seen.push(violation);
      });
      // Injected by the protocol, so the page's own policy does not block it.
      await context.addInitScript(() => {
        document.addEventListener("securitypolicyviolation", (event) => {
          const report = {
            directive: event.effectiveDirective,
            blocked: event.blockedURI,
            sample: event.sample,
          };
          (window as unknown as { porchPolicyViolation(v: unknown): void }).porchPolicyViolation(
            report,
          );
        });
      });
      await use(seen);
      if (policyViolations === "fail") {
        expect(seen, "Content-Security-Policy violations").toEqual([]);
      }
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
