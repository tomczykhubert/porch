// The `test` every spec imports instead of Playwright's own. Two fixtures run around every test.
//
// After each test, one waits for the Service Worker of every page the test opened, so no install
// outlives its test. WebKit finishes an install even after the test closes the page, so the
// install's fetches would land in the next test's request log. A fixture, not an `afterEach`: it
// also sees the pages a test opens with `context.newPage()`.
//
// The other fails a test when the browser reports a Content-Security-Policy violation on any page
// the test opens, so nothing the page loads or does slips past the policy. A test that injects on
// purpose sets `policyViolations: "allow"` and reads `violations`. A test that logs out sets
// `"loginRedirects"`: the proxy then answers the page's own requests with a redirect to its login,
// another origin, which `connect-src` refuses, and the request would fail there anyway.

import { test as base, expect, type Page } from "@playwright/test";

export { expect };

export type Violation = { directive: string; blocked: string; sample: string };

export const test = base.extend<{
  workersSettled: undefined;
  policyViolations: "fail" | "allow" | "loginRedirects";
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
      if (policyViolations === "allow") return;
      const unexpected = seen.filter(
        (v) => !(policyViolations === "loginRedirects" && isRedirectedApiRequest(v)),
      );
      expect(unexpected, "Content-Security-Policy violations").toEqual([]);
    },
    { auto: true },
  ],
});

function isRedirectedApiRequest(v: Violation): boolean {
  return v.directive === "connect-src" && new URL(v.blocked).pathname.startsWith("/api/");
}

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
