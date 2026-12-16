import { expect, test } from "./test";

// The page's strict Content-Security-Policy (docs/design.md §4.14): it loads only its own
// resources, its inline theme script and noscript style are allowed by hash, and a script
// injected into the page does not run. The header travels with the Service Worker's cached
// page, so a reload reports no violation either.

test("the page carries the policy and reports no violation, fresh or from the cache", async ({
  page,
  request,
}) => {
  const policy = (await request.get("/")).headers()["content-security-policy"];
  expect(policy).toContain("default-src 'none'");
  expect(policy).toContain("script-src 'self' 'sha256-");
  expect(policy).not.toContain("'unsafe-eval'");

  const violations: string[] = [];
  page.on("console", (message) => {
    if (message.text().includes("Content Security Policy")) violations.push(message.text());
  });

  await page.goto("/");
  await expect(page.locator(".tile").first()).toBeVisible();
  // Typing opens the palette; the theme switch repaints. Neither may trip the policy.
  await page.keyboard.type("a");
  await expect(page.locator("dialog.palette")).toBeVisible();
  await page.keyboard.press("Escape");
  await page.locator(".theme-switch").click();

  await page.reload();
  await expect(page.locator(".tile").first()).toBeVisible();

  expect(violations).toEqual([]);
});

test("an injected inline script does not run", async ({ page }) => {
  await page.goto("/");
  await expect(page.locator(".tile").first()).toBeVisible();

  const ran = await page.evaluate(() => {
    const script = document.createElement("script");
    script.textContent = "window.__porchInjected = true";
    document.body.append(script);
    return "__porchInjected" in window;
  });
  expect(ran).toBe(false);
});
