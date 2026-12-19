import type { APIRequestContext } from "@playwright/test";
import { E2E } from "./ports";
import { expect, test } from "./test";
import { warm } from "./worker";

// The page's Content-Security-Policy (docs/development/decisions/ui.md). That the page and the
// worker's copy of it break no rule is checked in every spec, by the fixture in test.ts.

const CONTROL = `http://127.0.0.1:${E2E.loginPage}/_control`;

test.beforeEach(async ({ request }) => logIn(request));

test.describe("a page the Service Worker serves", () => {
  test.use({ policyViolations: "allow" });

  test("keeps the policy it was sent with and refuses an injected script", async ({
    context,
    violations,
  }) => {
    await warm(context);
    const page = await context.newPage();
    const navigation = await page.goto("/");
    expect(navigation?.fromServiceWorker(), "the page").toBe(true);
    expect((await navigation?.allHeaders())?.["content-security-policy"]).toContain(
      "script-src 'self' 'sha256-",
    );

    await page.evaluate(() => {
      const script = document.createElement("script");
      script.textContent = "window.injected = true";
      document.head.append(script);
    });
    await expect.poll(() => violations.map((v) => v.directive)).toContain("script-src-elem");
    expect(await page.evaluate(() => "injected" in window)).toBe(false);
  });
});

test.describe("without JavaScript", () => {
  test.use({ javaScriptEnabled: false });

  test("a widget tile is a plain tile: its placeholders are hidden", async ({ page }) => {
    await page.goto("/");
    expect(await page.locator(".widget").count()).toBeGreaterThan(0);
    await expect(page.locator(".widget").first()).toBeHidden();
  });
});

async function logIn(request: APIRequestContext): Promise<void> {
  await request.post(`${CONTROL}/state`, {
    data: { logged_in: true, user: "alice", groups: ["admins"], denial: "redirect", delay_ms: 200 },
  });
}
