import type { Locator, Page } from "@playwright/test";
import { E2E } from "./ports";
import { expect, test } from "./test";

// The tab bar when the tabs do not fit (docs/design.md §8): web/e2e/tabs/porch-many.yaml has more
// tabs than fit at any of these widths, two-word names and one long name among them. The checks are
// invariants, not counts: how many tabs fit differs between browsers.
const MANY_TABS = `http://127.0.0.1:${E2E.manyTabs}/`;
const WIDTHS = [320, 390, 1024, 1280];
const LAST_TAB = "tab-family-photos-and-videos-archive";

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

/** How many lines the link's text takes (a link's own box is as tall as the bar either way). */
function textLines(link: Locator): Promise<number> {
  return link.evaluate((a) => {
    const range = document.createRange();
    range.selectNodeContents(a);
    return new Set([...range.getClientRects()].map((r) => Math.round(r.top))).size;
  });
}

for (const width of WIDTHS) {
  test.describe(`at ${width} px`, () => {
    test.use({ viewport: { width, height: 800 } });

    test("the page does not scroll sideways and the bar fits the top bar", async ({ page }) => {
      await page.goto(MANY_TABS);
      const sizes = await page.evaluate(() => {
        const bar = document.querySelector(".tab-links") as HTMLElement;
        const topBar = (document.querySelector(".top-bar") as HTMLElement).getBoundingClientRect();
        const root = document.documentElement;
        const box = bar.getBoundingClientRect();
        return {
          page: root.scrollWidth,
          window: root.clientWidth,
          barLeft: box.left - topBar.left,
          barRight: topBar.right - box.right,
          barOverflows: bar.scrollWidth > bar.clientWidth,
        };
      });
      expect(sizes.page).toBeLessThanOrEqual(sizes.window);
      // Inside the top bar on both sides: the bar once ran off the left edge, where the page
      // cannot scroll. A pixel of tolerance for rounding.
      expect(sizes.barLeft).toBeGreaterThanOrEqual(-1);
      expect(sizes.barRight).toBeGreaterThanOrEqual(-1);
      expect(sizes.barOverflows).toBe(true);
    });

    test("every tab is one line, can be scrolled to and opens its panel", async ({ page }) => {
      await page.goto(MANY_TABS);
      const links = tabLinks(page);
      const count = await links.count();
      expect(count).toBeGreaterThanOrEqual(12);
      for (let i = 0; i < count; i++) {
        const link = links.nth(i);
        expect(await textLines(link)).toBe(1);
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

    // Focus is moved by script: Safari's Tab key skips links unless the user changed a setting,
    // and what the page reacts to is the focus, not the key.
    test("a tab that gets focus is fully inside the bar", async ({ page }) => {
      await page.goto(MANY_TABS);
      const links = tabLinks(page);
      for (let i = 0; i < (await links.count()); i++) {
        await links.nth(i).focus();
        await expect.poll(() => insideBar(links.nth(i))).toBe(true);
      }
    });

    test("a vertical mouse wheel over the bar scrolls it sideways", async ({ page }) => {
      await page.goto(MANY_TABS);
      const bar = page.locator(".tab-links");
      const box = await bar.boundingBox();
      if (!box) throw new Error("no bar box");
      await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
      await page.mouse.wheel(0, 200);
      await expect.poll(() => bar.evaluate((e) => e.scrollLeft)).toBeGreaterThan(0);
    });

    // The page is opened once, directly on the tab's address: the tab is placed while the page
    // loads, not by a change of fragment afterwards.
    test("opening the page on the last tab shows that tab fully in the bar", async ({ page }) => {
      await page.goto(`${MANY_TABS}#${LAST_TAB}`);
      await page.evaluate(() => document.fonts.ready);
      const last = tabLinks(page).last();
      await expect(last).toHaveAttribute("aria-current", "page");
      await expect.poll(() => insideBar(last)).toBe(true);
    });
  });
}
