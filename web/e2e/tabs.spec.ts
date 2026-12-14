import type { Locator, Page } from "@playwright/test";
import { E2E } from "./ports";
import { expect, test } from "./test";

// The tab bar when the tabs do not fit (docs/design.md §8): web/e2e/tabs/porch-many.yaml has more
// tabs than fit at any of these widths, two-word names and one long name among them. The checks are
// invariants, not counts: how many tabs fit differs between browsers.
const MANY_TABS = `http://127.0.0.1:${E2E.manyTabs}/`;
const WIDTHS = [320, 390, 1024, 1280];

const tabLinks = (page: Page) => page.locator(".tab-links a");

/** Whether the tab is entirely inside the bar. */
function insideBar(link: Locator): Promise<boolean> {
  return link.evaluate((a) => {
    const bar = a.getBoundingClientRect();
    const box = (a.parentElement as HTMLElement).getBoundingClientRect();
    // A pixel of tolerance for rounding.
    return bar.left >= box.left - 1 && bar.right <= box.right + 1;
  });
}

for (const width of WIDTHS) {
  test.describe(`at ${width} px`, () => {
    test.use({ viewport: { width, height: 800 } });

    test("the page does not scroll sideways and the bar fits the top bar", async ({ page }) => {
      await page.goto(MANY_TABS);
      const sizes = await page.evaluate(() => {
        const bar = document.querySelector(".tab-links") as HTMLElement;
        const root = document.documentElement;
        return {
          page: root.scrollWidth,
          window: root.clientWidth,
          bar: bar.getBoundingClientRect().right,
          barOverflows: bar.scrollWidth > bar.clientWidth,
        };
      });
      expect(sizes.page).toBeLessThanOrEqual(sizes.window);
      expect(sizes.bar).toBeLessThanOrEqual(sizes.window);
      expect(sizes.barOverflows).toBe(true);
    });

    test("every tab is one line, can be scrolled to and opens its panel", async ({ page }) => {
      await page.goto(MANY_TABS);
      const links = tabLinks(page);
      const barHeight = (await page.locator(".tab-links").boundingBox())?.height ?? 0;
      const count = await links.count();
      expect(count).toBeGreaterThanOrEqual(12);
      for (let i = 0; i < count; i++) {
        const link = links.nth(i);
        expect((await link.boundingBox())?.height ?? Infinity).toBeLessThanOrEqual(barHeight);
        await link.scrollIntoViewIfNeeded();
        await link.click();
        await expect(link).toHaveAttribute("aria-current", "page");
        await expect.poll(() => insideBar(link)).toBe(true);
        const panel = page.locator((await link.getAttribute("href")) ?? "");
        await expect(panel).toBeVisible();
      }
    });

    test("a tab's clickable area is at least 3rem tall inside the bar", async ({ page }) => {
      await page.goto(MANY_TABS);
      const link = tabLinks(page).nth(2);
      const bar = (await page.locator(".tab-links").boundingBox())?.height ?? 0;
      // The tab's own box is smaller than the target; a click at the bar's top and bottom edge hits it.
      const box = await link.boundingBox();
      if (!box) throw new Error("no tab box");
      for (const y of [
        box.y + box.height / 2 - bar / 2 + 1,
        box.y + box.height / 2 + bar / 2 - 1,
      ]) {
        const hit = await page.evaluate(
          ([x, yy]) => document.elementFromPoint(x ?? 0, yy ?? 0)?.closest("a")?.href ?? "",
          [box.x + box.width / 2, y],
        );
        expect(hit).toBe(await link.evaluate((a) => (a as HTMLAnchorElement).href));
      }
    });

    test("opening the page on the last tab shows that tab fully in the bar", async ({ page }) => {
      await page.goto(MANY_TABS);
      const last = tabLinks(page).last();
      const hash = (await last.getAttribute("href")) ?? "";
      await page.goto(MANY_TABS + hash);
      await expect(last).toHaveAttribute("aria-current", "page");
      expect(await insideBar(last)).toBe(true);
      expect(await page.evaluate(() => window.scrollY)).toBe(0);
    });
  });
}
