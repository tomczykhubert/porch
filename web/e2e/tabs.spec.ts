import type { Page } from "@playwright/test";
import { E2E } from "./ports";
import { expect, test } from "./test";

// The tab bar (docs/design.md §8), on a page per tab count (e2e/tabs/porch-<count>.yaml): 3 tabs, 8
// (the first with a 53-character name, one a 43-letter word) and 50. The checks are invariants, not
// counts: how many tabs fit differs between browsers and fonts. Exact counts are unit tests
// (src/tabs.test.ts).
const COUNTS = [3, 8, 50] as const;
const WIDTHS = [320, 390, 768, 1024, 1280, 1920];
const PHONE_MAX = 640; // 40em, the phone layout's breakpoint in page.css

const pageOf = (count: (typeof COUNTS)[number]) => `http://127.0.0.1:${E2E.tabPages[count]}/`;

for (const count of COUNTS) {
  for (const width of WIDTHS) {
    test(`${count} tabs at ${width} px: one row, nothing cut off, every tab on the bar or in the menu`, async ({
      page,
    }) => {
      await page.setViewportSize({ width, height: 800 });
      await open(page, pageOf(count));
      await expect.poll(() => layoutProblems(page)).toEqual([]);
      const panels = await tabPanels(page);
      expect(panels).toHaveLength(count);
      expect(await reachableTabs(page)).toEqual(panels);
    });
  }
}

test("with tabs that fit there is no More button", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await open(page, pageOf(3));
  await expect.poll(() => layoutProblems(page)).toEqual([]);
  await expect(page.locator(".tab-more")).toBeHidden();
  expect(await reachableTabs(page)).toEqual(await tabPanels(page));
});

test("More says how many tabs are in the menu", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await open(page, pageOf(50));
  await expect.poll(() => layoutProblems(page)).toEqual([]);
  const more = page.locator(".tab-more");
  await more.click();
  const inMenu = await shownHrefs(page, ".tab-menu a");
  expect(inMenu.length).toBeGreaterThan(0);
  await expect(more).toHaveAccessibleName(`More ${inMenu.length}`);
  await expect(more).toHaveAttribute("aria-expanded", "true");
});

// The page is opened once, directly on the tab's address: the bar is fitted while the page loads,
// not after a change of fragment. A name wider than the number can leave room for fewer tabs; the
// ones that stay keep their places.
test("with the current tab in the menu, More takes its name and the tabs do not move", async ({
  page,
}) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await open(page, pageOf(50));
  await expect.poll(() => layoutProblems(page)).toEqual([]);
  const plain = await barPlaces(page);
  const currentLook = await colours(page, ".tab-links a[aria-current='page']");
  expect(plain.map((p) => p.href)).not.toContain("#tab-monitoring");

  await open(page, `${pageOf(50)}#tab-monitoring`);
  await expect.poll(() => layoutProblems(page)).toEqual([]);
  const labelled = await barPlaces(page);
  expect(labelled.length).toBeGreaterThan(0);
  expect(labelled).toEqual(plain.slice(0, labelled.length));
  const more = page.locator(".tab-more");
  await expect(more).toHaveAccessibleName("Monitoring More");
  // Measured at its own width, not squeezed beside the tabs that are about to go into the menu.
  expect(
    await more.locator(".tab-more-current").evaluate((e) => e.scrollWidth > e.clientWidth),
  ).toBe(false);
  await expect(more).not.toHaveAttribute("title");
  expect(await colours(page, ".tab-more")).toEqual(currentLook);
  await more.click();
  await expect(page.locator(".tab-menu a[href='#tab-monitoring']")).toHaveAttribute(
    "aria-current",
    "page",
  );
});

test("a name cut short on the bar has the whole name as its tooltip", async ({ page }) => {
  const long = "Monitoring and alerting for each machine in the house";
  await page.setViewportSize({ width: 1920, height: 800 });
  await open(page, pageOf(8));
  await expect.poll(() => layoutProblems(page)).toEqual([]);
  const first = page.locator(".tab-links > a").first();
  await expect(first).toBeVisible();
  await expect(first).toHaveAttribute("title", long);
  expect((await first.boundingBox())?.width).toBeLessThanOrEqual(12 * 16 + 1);
  await expect(page.locator(".tab-links > a[href='#tab-home']")).not.toHaveAttribute("title");

  // On a phone only More fits, with the current (first) tab's name cut short.
  await page.setViewportSize({ width: 320, height: 800 });
  await expect.poll(() => layoutProblems(page)).toEqual([]);
  await expect(page.locator(".tab-more")).toHaveAttribute("title", long);
});

// Focus is moved by script where the Tab key would go to a link: WebKit's Tab key skips links
// unless the user changed a setting, and what the menu reacts to is the focus, not the key.
test("the menu works with the keyboard", async ({ page, browserName }) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await open(page, pageOf(50));
  const more = page.locator(".tab-more");
  const menu = page.locator(".tab-menu");
  const firstInMenu = menu.locator("li:not([hidden]) a").first();
  const tabToFirstInMenu = async () => {
    if (browserName === "webkit") await firstInMenu.focus();
    else await page.keyboard.press("Tab");
    await expect(firstInMenu).toBeFocused();
  };

  await more.focus();
  await page.keyboard.press("Enter");
  await expect(menu).toBeVisible();
  await tabToFirstInMenu();
  const href = (await firstInMenu.getAttribute("href")) ?? "";
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(new RegExp(`${href}$`));
  await expect(page.locator(href)).toBeVisible();
  await expect(menu).toBeHidden();
  await expect(more).toBeFocused();
  await expect(more).toHaveAttribute("aria-expanded", "false");

  await page.keyboard.press("Enter");
  await expect(menu).toBeVisible();
  await tabToFirstInMenu();
  await page.keyboard.press("Escape");
  await expect(menu).toBeHidden();
  await expect(more).toBeFocused();
});

test("a click outside or typing a search closes the menu", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await open(page, pageOf(50));
  const more = page.locator(".tab-more");
  const menu = page.locator(".tab-menu");
  await more.click();
  await expect(menu).toBeVisible();
  await page.mouse.click(5, 600);
  await expect(menu).toBeHidden();

  await more.click();
  await expect(menu).toBeVisible();
  await page.keyboard.type("m");
  await expect(page.locator("dialog.palette")).toBeVisible();
  await expect(menu).toBeHidden();
});

test("after a resize from 1920 to 1024 px the rules hold again", async ({ page }) => {
  for (const count of [8, 50] as const) {
    await page.setViewportSize({ width: 1920, height: 800 });
    await open(page, pageOf(count));
    await expect.poll(() => layoutProblems(page)).toEqual([]);
    await page.setViewportSize({ width: 1024, height: 800 });
    await expect.poll(() => layoutProblems(page)).toEqual([]);
    expect(await reachableTabs(page)).toEqual(await tabPanels(page));
  }
});

// Before the script fits the bar, the tabs that do not fit are clipped at its edge: the top bar is
// one row either way, so putting them into the menu moves nothing below it.
test("nothing below the top bar moves when the tabs go into the menu", async ({
  page,
  browser,
}) => {
  const viewport = { width: 1024, height: 800 };
  await page.setViewportSize(viewport);
  await open(page, pageOf(8));
  await expect(page.locator(".tab-more")).toBeVisible();
  const withScript = await clockTop(page);

  const context = await browser.newContext({ serviceWorkers: "block", viewport });
  await context.route(/\/assets\/main\.js/, (route) => route.abort());
  const bare = await context.newPage();
  await open(bare, pageOf(8));
  expect(await clockTop(bare)).toBe(withScript);
  await context.close();
});

test.describe("without JavaScript", () => {
  test.use({ javaScriptEnabled: false });

  for (const width of [390, 1024]) {
    test(`at ${width} px the top bar is one row and every tab can be scrolled to in the bar`, async ({
      page,
    }) => {
      await page.setViewportSize({ width, height: 800 });
      await page.goto(pageOf(8));
      await expect(page.locator(".tab-more")).toBeHidden();
      expect((await page.locator(".top-bar").boundingBox())?.height).toBeCloseTo(48, 0);
      const pill = await page.locator(".tab-links").boundingBox();
      if (!pill) throw new Error("no tab bar");
      const links = page.locator(".tab-links > a");
      for (let i = 0; i < (await links.count()); i++) {
        await links.nth(i).scrollIntoViewIfNeeded();
        const box = await links.nth(i).boundingBox();
        expect(box?.x).toBeGreaterThanOrEqual(pill.x - 1);
        expect((box?.x ?? 0) + (box?.width ?? 0)).toBeLessThanOrEqual(pill.x + pill.width + 1);
      }
    });
  }
});

/** Opens the page in one navigation and waits for its fonts, which change the tabs' widths. */
async function open(page: Page, url: string): Promise<void> {
  await page.goto(url);
  await page.evaluate(() => document.fonts.ready.then(() => undefined));
}

/** The tab panels' addresses in page order: the config's tabs. */
function tabPanels(page: Page): Promise<string[]> {
  return page.locator("main > section.tab").evaluateAll((all) => all.map((s) => `#${s.id}`));
}

/** The fragments of the shown links matching the selector, decoded as the panels' ids are. */
function shownHrefs(page: Page, selector: string): Promise<string[]> {
  return page
    .locator(selector)
    .evaluateAll((all) =>
      all
        .filter((a) => a.getClientRects().length > 0)
        .map((a) => decodeURIComponent((a as HTMLAnchorElement).hash)),
    );
}

/**
 * What breaks the tab bar's rules at the page's current width, as messages; none when it keeps
 * them. It can be polled until the bar is fitted.
 */
async function layoutProblems(page: Page): Promise<string[]> {
  return [...(await topBarProblems(page)), ...(await tabProblems(page))];
}

/** The page and the top bar: no sideways scroll, one row, and where its parts are. */
function topBarProblems(page: Page): Promise<string[]> {
  return page.evaluate((phoneMax) => {
    const problems: string[] = [];
    const rect = (selector: string) =>
      (document.querySelector(selector) as Element).getBoundingClientRect();
    const root = document.documentElement;
    const width = root.clientWidth;
    if (root.scrollWidth > width) {
      problems.push(`the page scrolls sideways: ${root.scrollWidth} px in ${width}`);
    }
    const topBar = rect(".top-bar");
    const tabBar = rect(".top-bar nav");
    if (Math.abs(topBar.height - 48) > 1) {
      problems.push(`the top bar is ${topBar.height} px tall, not one row of 3rem`);
    }
    if (tabBar.left < topBar.left - 1 || tabBar.right > topBar.right + 1) {
      problems.push("the tab bar sticks out of the top bar");
    }
    if (width > phoneMax) {
      const least = Math.max(256, topBar.width / 4);
      const search = rect(".search-field").width;
      if (search < least - 1) problems.push(`the search field is ${search} px wide, not ${least}`);
    } else {
      if (Math.abs(tabBar.left - topBar.left) > 1) problems.push("the tab bar is not at the left");
      if (Math.abs(rect(".theme-switch").right - topBar.right) > 1) {
        problems.push("the theme switch is not at the right");
      }
    }
    return problems;
  }, PHONE_MAX);
}

/**
 * Each tab and More shown on the bar: inside the pill and the window, a name on one line, and a
 * clickable area of the pill's full height (3rem).
 */
function tabProblems(page: Page): Promise<string[]> {
  return page.evaluate(() => {
    const problems: string[] = [];
    const pill = document.querySelector(".tab-links") as HTMLElement;
    const edges = pill.getBoundingClientRect();
    const shown = [...pill.querySelectorAll(":scope > a, :scope > button")].filter(
      (e) => e.getClientRects().length > 0,
    );
    for (const item of shown) {
      const box = item.getBoundingClientRect();
      const name = item.getAttribute("href") ?? "More";
      const outside = box.left < edges.left - 1 || box.right > edges.right + 1;
      if (outside || box.right > document.documentElement.clientWidth + 1) {
        problems.push(`${name} is cut off`);
      }
      // A flex item's box is stretched to the bar's height either way; its text's lines are not.
      if (item instanceof HTMLAnchorElement) {
        const range = document.createRange();
        range.selectNodeContents(item);
        const lines = new Set([...range.getClientRects()].map((r) => Math.round(r.top))).size;
        if (lines > 1) problems.push(`${name} takes ${lines} lines`);
      }
      const x = Math.min(Math.max((box.left + box.right) / 2, edges.left + 1), edges.right - 1);
      for (const y of [edges.top + 1, edges.bottom - 1]) {
        if (document.elementFromPoint(x, y)?.closest("a, button") !== item) {
          problems.push(`${name} cannot be clicked at y ${Math.round(y)}`);
        }
      }
    }
    return problems;
  });
}

/**
 * The tabs a viewer can open: those wholly on the bar, then those in the More menu, which is opened
 * as a viewer opens it and checked while open.
 */
async function reachableTabs(page: Page): Promise<string[]> {
  const onBar = await page.locator(".tab-links > a").evaluateAll((all) => {
    const pill = (document.querySelector(".tab-links") as HTMLElement).getBoundingClientRect();
    return all
      .filter((a) => {
        const box = a.getBoundingClientRect();
        return (
          a.getClientRects().length > 0 && box.left >= pill.left - 1 && box.right <= pill.right + 1
        );
      })
      .map((a) => decodeURIComponent((a as HTMLAnchorElement).hash));
  });
  const more = page.locator(".tab-more");
  if (!(await more.isVisible())) return onBar;
  await more.click();
  await expect(page.locator(".tab-menu")).toBeVisible();
  expect(await openMenuProblems(page)).toEqual([]);
  const inMenu = await shownHrefs(page, ".tab-menu a");
  await page.keyboard.press("Escape");
  return [...onBar, ...inMenu];
}

/** What breaks the open menu's rules: inside the window, no sideways scroll, 3rem rows. */
function openMenuProblems(page: Page): Promise<string[]> {
  return page.evaluate(() => {
    const problems: string[] = [];
    const root = document.documentElement;
    const menu = (document.querySelector(".tab-menu") as HTMLElement).getBoundingClientRect();
    if (root.scrollWidth > root.clientWidth) problems.push("the page scrolls sideways");
    if (menu.left < -1 || menu.right > root.clientWidth + 1) problems.push("the menu is cut off");
    if (menu.bottom > root.clientHeight + 1) problems.push("the menu runs off the bottom");
    for (const a of document.querySelectorAll(".tab-menu a")) {
      const box = a.getBoundingClientRect();
      if (box.height > 0 && box.height < 47.5) {
        problems.push(`${a.getAttribute("href")} is ${box.height} px tall`);
      }
    }
    return problems;
  });
}

/** Where the tabs on the bar are: their addresses and left edges. */
function barPlaces(page: Page): Promise<{ href: string; left: number }[]> {
  return page.locator(".tab-links > a").evaluateAll((all) =>
    all
      .filter((a) => a.getClientRects().length > 0)
      .map((a) => ({
        href: a.getAttribute("href") ?? "",
        left: Math.round(a.getBoundingClientRect().left),
      })),
  );
}

function colours(page: Page, selector: string): Promise<{ color: string; background: string }> {
  return page.locator(selector).evaluate((e) => {
    const style = getComputedStyle(e);
    return { color: style.color, background: style.backgroundColor };
  });
}

function clockTop(page: Page): Promise<number> {
  return page.locator(".clock").evaluate((e) => e.getBoundingClientRect().top);
}
