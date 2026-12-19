import type { Page } from "@playwright/test";
import { E2E } from "./ports";
import { expect, test } from "./test";

// The tab bar on a page per tab count (e2e/tabs/porch-<count>.yaml). The checks are invariants, not
// counts: how many tabs fit differs between browsers and fonts (exact counts: src/tabs.test.ts).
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

// Each page is opened fresh on the tab's address, as a fragment change is a same-document
// navigation. The fonts are blocked so every page draws the same face (`font-display: optional`),
// and service workers too, as one would fetch the fonts and serve them to the next page.
test.describe("with the fonts and service workers blocked", () => {
  test.use({ serviceWorkers: "block" });

  for (const [count, width] of [
    [8, 768],
    [8, 1024],
    [50, 1280],
    [50, 1920],
  ] as const) {
    test(`${count} tabs at ${width} px: the bar keeps its tabs whichever tab in the menu is current`, async ({
      page,
      context,
    }) => {
      await context.route(/\/fonts\//, (route) => route.abort());
      await page.setViewportSize({ width, height: 800 });
      await open(page, pageOf(count));
      await expect.poll(() => layoutProblems(page)).toEqual([]);
      const plain = await shownHrefs(page, ".tab-links > a");
      const inMenu: [string, string][] = await page
        .locator(".tab-menu li:not([hidden]) a")
        .evaluateAll((all) => all.map((a) => [a.getAttribute("href") ?? "", a.textContent ?? ""]));
      // With 50 tabs: the shortest name, the longest and the last tab.
      const byLength = [...inMenu].sort(([, a], [, b]) => a.length - b.length);
      const picks = count === 8 ? inMenu : [byLength[0], byLength.at(-1), inMenu.at(-1)];
      for (const [href, name] of picks as [string, string][]) {
        const fresh = await context.newPage();
        await fresh.setViewportSize({ width, height: 800 });
        await open(fresh, `${pageOf(count)}${href}`);
        await expect.poll(() => layoutProblems(fresh)).toEqual([]);
        expect(await shownHrefs(fresh, ".tab-links > a"), href).toEqual(plain);
        await expect(fresh.locator(".tab-more")).toHaveAccessibleName(`${name} More`);
        await fresh.close();
      }
    });
  }
});

test("with the current tab in the menu, More shows its name whole, in the current tab's look", async ({
  page,
}) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await open(page, `${pageOf(50)}#tab-monitoring`);
  await expect.poll(() => layoutProblems(page)).toEqual([]);
  const more = page.locator(".tab-more");
  await expect(more).toHaveAccessibleName("Monitoring More");
  // Measured at its own width, not squeezed beside the tabs that are about to go into the menu.
  expect(
    await more.locator(".tab-more-current").evaluate((e) => e.scrollWidth > e.clientWidth),
  ).toBe(false);
  await expect(more).not.toHaveAttribute("title");
  await more.click();
  const inMenu = ".tab-menu a[href='#tab-monitoring']";
  await expect(page.locator(inMenu)).toHaveAttribute("aria-current", "page");
  expect(await colours(page, ".tab-more")).toEqual(await colours(page, inMenu));
});

// The fonts are held until the bar is fitted with the fallback face, then let through. Every fit
// rewrites More's number, so a change to it shows that the bar was fitted again.
for (const [count, width, href] of [
  [8, 390, "#tab-media"],
  [50, 1920, "#tab-garden"],
] as const) {
  test(`${count} tabs at ${width} px are fitted again once the fonts are in`, async ({ page }) => {
    const release = await holdFonts(page);
    await page.setViewportSize({ width, height: 800 });
    // Not to the load event, which waits for the held fonts.
    await page.goto(`${pageOf(count)}${href}`, { waitUntil: "domcontentloaded" });
    await expect(page.locator(".tab-more")).toBeVisible();
    await page.evaluate(() => {
      const counted = window as Window & { fits?: number };
      counted.fits = 0;
      new MutationObserver(() => {
        counted.fits = (counted.fits ?? 0) + 1;
      }).observe(document.querySelector(".tab-more-count") as Node, { childList: true });
    });
    release();
    await page.waitForFunction(() => ((window as Window & { fits?: number }).fits ?? 0) > 0);
    await expect.poll(() => layoutProblems(page)).toEqual([]);
  });
}

// More's name is cut only where the row has no room for it: room is kept for 10rem of a name when
// counting the tabs, but the name may take any room the tabs leave.
test("More shows as much of a long current name as the row has room for", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 800 });
  await open(page, pageOf(8));
  await expect.poll(() => layoutProblems(page)).toEqual([]);
  const sizes = await page.evaluate(() => {
    const box = (selector: string) =>
      (document.querySelector(selector) as Element).getBoundingClientRect();
    return {
      name: box(".tab-more-current").width,
      more: box(".tab-more").right,
      themeSwitch: box(".theme-switch").left,
    };
  });
  expect(sizes.name).toBeGreaterThan(10 * 16);
  expect(sizes.more).toBeLessThanOrEqual(sizes.themeSwitch);
  await expect(page.locator(".tab-more")).toHaveAttribute(
    "title",
    "Monitoring and alerting for each machine in the house",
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

// A click with a modifier key opens the link elsewhere: it must not leave the menu's focus rule
// waiting, to move the focus to More on the next change of tab. The change of tab is awaited by
// its mark, set in the same handler as that focus.
test("a click with a modifier key in the menu does not send the focus to More later", async ({
  page,
}) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await open(page, pageOf(50));
  const more = page.locator(".tab-more");
  await more.click();
  await page
    .locator(".tab-menu li:not([hidden]) a")
    .first()
    .click({ modifiers: ["ControlOrMeta"] });
  const second = page.locator(".tab-links > a").nth(1);
  await second.focus();
  await page.keyboard.press("Enter");
  await expect(second).toHaveAttribute("aria-current", "page");
  await expect(more).not.toBeFocused();
});

// WebKit's Tab key skips links and buttons unless the user changed a setting: there the focus is
// moved by script to the theme switch, where Tab goes.
test("Tab past the last tab in the menu closes it", async ({ page, browserName }) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await open(page, pageOf(50));
  const menu = page.locator(".tab-menu");
  const themeSwitch = page.locator(".theme-switch");
  await page.locator(".tab-more").click();
  await expect(menu).toBeVisible();
  await menu.locator("li:not([hidden]) a").last().focus();
  if (browserName === "webkit") await themeSwitch.focus();
  else await page.keyboard.press("Tab");
  await expect(themeSwitch).toBeFocused();
  await expect(menu).toBeHidden();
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
  await bare.goto(pageOf(8));
  await bare.evaluate(() => document.fonts.ready.then(() => undefined));
  expect(await clockTop(bare)).toBe(withScript);
  expect(await topBarProblems(bare)).toEqual([]);
  const themeSwitch = await bare.locator(".theme-switch").boundingBox();
  expect((themeSwitch?.x ?? 0) + (themeSwitch?.width ?? 0)).toBeLessThanOrEqual(viewport.width);
  await context.close();
});

// The page with 3 tabs has a Home and a Media taller than the window.
for (const width of [390, 1280]) {
  test(`Regression test for #234: at ${width} px the top bar stays over a long tab, and a change of tab shows the page from its top`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height: 800 });
    await open(page, pageOf(3));
    const atRest = await mainTop(page);
    await scrollToEnd(page);
    expect(await topBarProblemsScrolled(page)).toEqual([]);

    await page.locator(".tab-links > a[href='#tab-media']").click();
    await expect(page.locator("#tab-media")).toBeVisible();
    expect(await page.evaluate(() => window.scrollY)).toBe(0);
    expect(await mainTop(page)).toBe(atRest);

    await scrollToEnd(page);
    await page.goBack();
    await expect(page.locator("#tab-home")).toBeVisible();
    expect(await topBarProblemsScrolled(page)).toEqual([]);
  });
}

// At 1280 px a row holds three tiles: Shift+Tab from the first of a row goes to the row above.
test("Shift+Tab to a tile above the window scrolls it to below the top bar, not under it", async ({
  page,
  browserName,
}) => {
  test.skip(
    browserName === "webkit",
    "WebKit's Tab key skips links unless the user changed a setting",
  );
  await page.setViewportSize({ width: 1280, height: 800 });
  await open(page, pageOf(3));
  const tiles = page.locator("#tab-home .tile");
  await tiles.nth(6).focus();
  await tiles.nth(6).evaluate((e) => window.scrollBy(0, e.getBoundingClientRect().top - 80));
  await page.keyboard.press("Shift+Tab");
  await expect(tiles.nth(5)).toBeFocused();
  const bar = await page.locator(".top-bar").boundingBox();
  const box = await tiles.nth(5).boundingBox();
  expect(box?.y).toBeGreaterThanOrEqual((bar?.y ?? 0) + (bar?.height ?? 0));
});

test("Regression test for #234: a link to a long tab opens the page from its top", async ({
  page,
}) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await open(page, `${pageOf(3)}#tab-media`);
  await expect(page.locator("#tab-media")).toBeVisible();
  expect(await page.evaluate(() => window.scrollY)).toBe(0);
});

test("Regression test for #234: the top bar's strip is hidden on a page that doesn't scroll", async ({
  page,
}) => {
  await page.setViewportSize({ width: 1280, height: 3000 });
  await open(page, pageOf(8));
  expect(await page.evaluate(() => document.documentElement.scrollHeight <= innerHeight)).toBe(
    true,
  );
  await expect.poll(() => stripOpacity(page)).toBe("0");
});

test("the top bar's strip is hidden at the page's top and shows once the bar sticks", async ({
  page,
}) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await open(page, pageOf(3));
  await expect.poll(() => stripOpacity(page)).toBe("0");
  await scrollToEnd(page);
  await expect.poll(() => stripOpacity(page)).toBe("1");
});

test.describe("without JavaScript", () => {
  test.use({ javaScriptEnabled: false });

  test("a widget tile is a plain tile: its placeholders are hidden", async ({ page }) => {
    await page.goto("/"); // the main config, which has widgets
    expect(await page.locator(".widget").count()).toBeGreaterThan(0);
    await expect(page.locator(".widget").first()).toBeHidden();
  });

  test("Regression test for #234: a change of tab shows the page from its top", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1024, height: 800 });
    await page.goto(pageOf(3));
    await scrollToEnd(page);
    expect(await topBarProblemsScrolled(page)).toEqual([]);
    await page.locator(".tab-links > a[href='#tab-media']").click();
    await expect(page.locator("#tab-media")).toBeVisible();
    expect(await page.evaluate(() => window.scrollY)).toBe(0);
  });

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

/** In WebKit on Linux the load event can come before the first fit, which marks the current tab. */
async function open(page: Page, url: string): Promise<void> {
  await page.goto(url);
  await page.evaluate(() => document.fonts.ready.then(() => undefined));
  await expect(page.locator(".tab-links > a[aria-current='page']")).toHaveCount(1);
}

/** Holds the font files until the returned function lets them through. */
async function holdFonts(page: Page): Promise<() => void> {
  let release: () => void = () => {};
  const released = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route(/\/fonts\//, async (route) => {
    await released;
    await route.continue();
  });
  return release;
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
      // Only the text: WebKit adds the span's own box, whose top can round apart from the text's.
      if (item instanceof HTMLAnchorElement) {
        const range = document.createRange();
        range.selectNodeContents(item.querySelector(".tab-name") ?? item);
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

function colours(page: Page, selector: string): Promise<{ color: string; background: string }> {
  return page.locator(selector).evaluate((e) => {
    const style = getComputedStyle(e);
    return { color: style.color, background: style.backgroundColor };
  });
}

function clockTop(page: Page): Promise<number> {
  return page.locator(".clock").evaluate((e) => e.getBoundingClientRect().top);
}

/** Where the tab panels start in the window. */
async function mainTop(page: Page): Promise<number | undefined> {
  return (await page.locator("main").boundingBox())?.y;
}

/** Scrolls the page to its end and waits until it is there. */
async function scrollToEnd(page: Page): Promise<void> {
  await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));
  await expect.poll(() => page.evaluate(() => window.scrollY)).toBeGreaterThan(0);
}

/**
 * What breaks the top bar's rules while the page is scrolled under it: the bar is in view, and its
 * strip covers the window from the top edge to below the pills, side to side.
 */
function topBarProblemsScrolled(page: Page): Promise<string[]> {
  return page.evaluate(() => {
    const problems: string[] = [];
    const bar = (document.querySelector(".top-bar") as Element).getBoundingClientRect();
    if (bar.top < 0 || bar.bottom > window.innerHeight) {
      problems.push(`the top bar is out of view, from ${bar.top} to ${bar.bottom} px`);
    }
    const right = document.documentElement.clientWidth - 1;
    for (const [x, y] of [
      [0, 0],
      [right, 0],
      [0, bar.bottom + 4],
      [right, bar.bottom + 4],
    ] as const) {
      if (!document.elementFromPoint(x, y)?.closest(".top-bar")) {
        problems.push(`the top bar's strip does not cover ${x}, ${y}`);
      }
    }
    return problems;
  });
}

function stripOpacity(page: Page): Promise<string> {
  return page.evaluate(
    () => getComputedStyle(document.querySelector(".top-bar") as Element, "::before").opacity,
  );
}
