import type { Locator, Page } from "@playwright/test";
import { E2E } from "./ports";
import { expect, test } from "./test";

// A tab's Other apps button (e2e/otherapps/porch.yaml): six apps off the page on Home, three on
// Shelf (a tab of nothing but its button), one on Work, which has no button, and one on Desk, a tab
// with rows enough to scroll. The Polish page has a hundred.

const PAGE = `http://127.0.0.1:${E2E.otherAppsPage}/`;
const PL_PAGE = `http://127.0.0.1:${E2E.otherAppsPlPage}/`;
const HIDDEN = 6;

const button = (page: Page, tab = "home") => page.locator(`#tab-${tab} .other-apps`);
const tile = (page: Page, name: string) => page.locator(".tile", { hasText: name });

type Box = { x: number; y: number; width: number; height: number };

async function boxOf(el: Locator): Promise<Box> {
  const box = await el.boundingBox();
  if (!box) throw new Error("no box: the element is not shown");
  return box;
}

const overlaps = (a: Box, b: Box) =>
  a.x < b.x + b.width && b.x < a.x + a.width && a.y < b.y + b.height && b.y < a.y + a.height;

async function scrollToEnd(page: Page) {
  await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));
  await expect
    .poll(() =>
      page.evaluate(
        () =>
          Math.ceil(window.scrollY + window.innerHeight) >= document.documentElement.scrollHeight,
      ),
    )
    .toBe(true);
}

test("the button shows four icons, Other apps and the number of the tab's apps", async ({
  page,
}) => {
  await page.goto(PAGE);
  await expect(button(page)).toBeVisible();
  // Its name is its visible words.
  await expect(button(page)).toHaveAccessibleName(`Other apps ${HIDDEN}`);
  await expect(button(page).locator(".other-apps-text")).toHaveText("Other apps");
  await expect(button(page).locator(".other-apps-count")).toHaveText(`${HIDDEN}`);
  await expect(button(page).locator(".other-apps-icon")).toHaveCount(4);
  await expect(button(page)).toHaveAttribute("aria-haspopup", "dialog");
  await expect(button(page)).toHaveAttribute("aria-controls", "search");
  const box = await boxOf(button(page));
  expect(box.width).toBeGreaterThanOrEqual(48);
  expect(box.height).toBeGreaterThanOrEqual(48);
  // Overlapping icons: each starts left of the end of the one before.
  const icons = await button(page)
    .locator(".other-apps-icon")
    .evaluateAll((els) => els.map((el) => el.getBoundingClientRect().toJSON()));
  for (let i = 1; i < icons.length; i++) {
    expect(icons[i].left).toBeLessThan(icons[i - 1].right);
    expect(icons[i].width).toBeCloseTo(28, 0);
  }
});

test("on a computer it stays in the window's bottom right corner, even as the page scrolls", async ({
  page,
}) => {
  await page.setViewportSize({ width: 1440, height: 400 });
  await page.goto(PAGE);
  await expect(button(page)).toBeVisible();
  expect(await button(page).evaluate((el) => getComputedStyle(el).position)).toBe("fixed");
  // The window's size without a scroll bar's; the gutter is 4vw up to 56 px, and 1.5rem is 24 px.
  const at = async () => {
    const box = await boxOf(button(page));
    const size = await page.evaluate(() => ({
      width: document.documentElement.clientWidth,
      height: window.innerHeight,
    }));
    return { right: size.width - (box.x + box.width), bottom: size.height - (box.y + box.height) };
  };
  const expectCorner = async () => {
    const corner = await at();
    expect(corner.right).toBeCloseTo(56, 0);
    expect(corner.bottom).toBeCloseTo(24, 0);
  };
  await expectCorner();
  await scrollToEnd(page);
  await expectCorner();
});

test("at the end of the page the button covers none of the last row", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 400 });
  await page.goto(PAGE);
  await expect(button(page)).toBeVisible();
  await scrollToEnd(page);
  const last = tile(page, "Books");
  expect(overlaps(await boxOf(last), await boxOf(button(page)))).toBe(false);
  expect((await boxOf(last)).y + (await boxOf(last)).height).toBeLessThanOrEqual(
    (await boxOf(button(page))).y,
  );
});

test("the page leaves room for the button only on a tab that has one", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  const padding = () =>
    page.evaluate(() => Number.parseFloat(getComputedStyle(document.body).paddingBottom));
  await page.goto(`${PAGE}#tab-work`);
  const without = await padding();
  // The first tab by default, by its own address, by an address that names no tab, and another tab.
  for (const hash of ["", "#tab-home", "#nope", "#tab-shelf", "#tab-desk"]) {
    await page.goto(`${PAGE}${hash}`);
    await page.reload(); // a change of the fragment alone is not a new page
    expect(await padding(), `with ${hash || "no fragment"}`).toBeGreaterThan(without);
  }
});

test("at the end of a tab that is not the first the button covers none of the last row", async ({
  page,
}) => {
  await page.setViewportSize({ width: 1440, height: 400 });
  await page.goto(`${PAGE}#tab-desk`);
  await expect(button(page, "desk")).toBeVisible();
  await scrollToEnd(page);
  const last = await boxOf(tile(page, "Desk9"));
  const box = await boxOf(button(page, "desk"));
  expect(overlaps(last, box)).toBe(false);
  expect(last.y + last.height).toBeLessThanOrEqual(box.y);
});

test("a focused link is never left under the button", async ({ page, browserName }) => {
  await page.setViewportSize({ width: 1440, height: 500 });
  await page.goto(`${PAGE}#tab-desk`);
  await expect(button(page, "desk")).toBeVisible();
  // A small link at the foot of the page, at the right, where the button stands in the corner.
  await page.evaluate(() => {
    const a = document.createElement("a");
    a.id = "corner-link";
    a.href = "#";
    a.textContent = "x";
    a.style.cssText = `position: absolute; right: 56px; width: 64px; height: 64px;
      top: ${document.documentElement.scrollHeight - 160}px`;
    // Before the button in the page, so the button is drawn over it.
    document.querySelector("#tab-desk .other-apps")?.before(a);
    // Scrolled until the link's top just shows at the window's foot, so focusing it scrolls only a
    // little, to the nearest edge, where the button's band is.
    window.scrollTo(0, a.getBoundingClientRect().top + window.scrollY - innerHeight + 20);
  });
  // The link comes just before the button in the tab order.
  await button(page, "desk").evaluate((el) => (el as HTMLElement).focus({ preventScroll: true }));
  // Safari moves to links with Option-Tab unless its setting says otherwise.
  await page.keyboard.press(browserName === "webkit" ? "Alt+Shift+Tab" : "Shift+Tab");
  await expect(page.locator("#corner-link")).toBeFocused();
  const covered = await page.evaluate(() => {
    const link = document.getElementById("corner-link") as HTMLElement;
    const box = link.getBoundingClientRect();
    const hit = document.elementFromPoint(box.x + box.width / 2, box.y + box.height / 2);
    return { onTop: hit === link, bottom: box.bottom, height: innerHeight };
  });
  expect(covered.bottom).toBeLessThanOrEqual(covered.height);
  expect(covered.onTop).toBe(true);
});

for (const width of [390, 320]) {
  test(`on a phone (${width} px) it stands at the end of the tab, clear of the search field`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height: 700 });
    await page.goto(PAGE);
    await expect(button(page)).toBeVisible();
    expect(await button(page).evaluate((el) => getComputedStyle(el).position)).not.toBe("fixed");
    await scrollToEnd(page);
    const box = await boxOf(button(page));
    const books = await boxOf(tile(page, "Books"));
    const search = await boxOf(page.locator(".search-field"));
    expect(box.y).toBeGreaterThanOrEqual(books.y + books.height);
    expect(overlaps(box, search)).toBe(false);
    expect(box.y + box.height).toBeLessThanOrEqual(search.y);
    expect(box.x).toBeGreaterThanOrEqual(0);
    expect(box.x + box.width).toBeLessThanOrEqual(width);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(
      width,
    );
  });
}

for (const width of [320, 390]) {
  test(`in Polish, with a large count and large text, it wraps on a phone (${width} px) and the page does not scroll sideways`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height: 700 });
    await page.goto(PL_PAGE);
    const pl = page.locator(".other-apps");
    await expect(pl).toBeVisible();
    await expect(pl).toHaveAccessibleName("Pozostałe aplikacje 100");
    const fits = async () => {
      const box = await boxOf(pl);
      expect(box.x).toBeGreaterThanOrEqual(0);
      expect(box.x + box.width).toBeLessThanOrEqual(width);
      expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(
        width,
      );
    };
    await fits();
    // Text at twice the size, as a reader may set it.
    await page.evaluate(() => {
      document.documentElement.style.fontSize = "200%";
    });
    await fits();
  });
}

test("only the current tab's button shows", async ({ page }) => {
  await page.goto(PAGE);
  await expect(button(page, "home")).toBeVisible();
  await expect(button(page, "shelf")).toBeHidden();
  await page.goto(`${PAGE}#tab-shelf`);
  await expect(button(page, "shelf")).toBeVisible();
  await expect(button(page, "shelf")).toHaveAccessibleName("Other apps 3");
  await expect(button(page, "home")).toBeHidden();
  await page.goto(`${PAGE}#tab-work`);
  await expect(page.locator("#tab-work")).toBeVisible();
  await expect(page.locator(".other-apps:visible")).toHaveCount(0);
});

test("a tab of nothing but its button stays on the tab bar, and the button names the tab", async ({
  page,
}) => {
  await page.goto(`${PAGE}#tab-shelf`);
  await expect(page.locator(".tab-links a", { hasText: "Shelf" })).toBeVisible();
  await expect(page.locator("#tab-shelf .bento")).toHaveCount(0);
  await button(page, "shelf").click();
  await expect(page.getByRole("combobox")).toHaveValue("is:hidden tab:Shelf ");
  await expect(page.locator("dialog.palette .palette-row .palette-name")).toHaveText([
    "Boxes",
    "Crates",
    "Drawers",
  ]);
});

test("a click opens the palette on the tab's apps off the page, and Esc goes back to the button", async ({
  page,
  browserName,
}) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.goto(PAGE);
  const palette = page.locator("dialog.palette");
  const input = page.getByRole("combobox");
  // A row chosen at an earlier opening is not what the pane shows on this one.
  await page.keyboard.press("/");
  await page.keyboard.press("ArrowDown");
  await expect(palette.locator(".preview-name")).toHaveText("Films");
  await page.keyboard.press("Escape");
  await button(page).click();
  await expect(palette).toBeVisible();
  await expect(input).toBeFocused();
  await expect(input).toHaveValue("is:hidden tab:Home ");
  await expect(palette.locator(".palette-row .palette-name")).toHaveCount(HIDDEN);
  await expect(palette.locator(".palette-row .palette-name").first()).toHaveText("Audiobooks");
  await expect(palette.locator(".preview-name")).toHaveText("Audiobooks");
  await page.keyboard.press("Escape");
  await expect(palette).toBeHidden();
  // Safari does not focus a button on a click, so there the keyboard opens it below.
  if (browserName !== "webkit") await expect(button(page)).toBeFocused();
  await button(page).focus();
  await page.keyboard.press("Enter");
  await expect(palette).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(button(page)).toBeFocused();
  // The qualifiers are plain text: removing them lists every app again.
  await button(page).click();
  await input.fill("");
  await expect(palette.locator(".palette-row .palette-name").first()).toHaveText("Photos");
});

test("a click on the search field opens the palette empty, after the button too", async ({
  page,
}) => {
  await page.goto(PAGE);
  const input = page.getByRole("combobox");
  await button(page).click();
  await expect(input).toHaveValue("is:hidden tab:Home ");
  await page.keyboard.press("Escape");
  await page.locator(".search-field").click();
  await expect(input).toHaveValue("");
});

test("Tab reaches the button after the tab's content, and then leaves the tab", async ({
  page,
  browserName,
}) => {
  // Safari moves to links with Option-Tab unless its setting says otherwise.
  const tab = browserName === "webkit" ? "Alt+Tab" : "Tab";
  await page.goto(PAGE);
  await expect(button(page)).toBeVisible();
  await tile(page, "Books").focus();
  await page.keyboard.press(tab);
  await expect(button(page)).toBeFocused();
  await page.keyboard.press(tab);
  expect(await page.evaluate(() => document.activeElement?.closest(".tab") ?? null)).toBeNull();
});

test("the preview pane shows the figures of an app the button lists", async ({ page }) => {
  // Gallery (e2e/porch.yaml) is off the page, on Home, and has a widget.
  await page.goto("/");
  await button(page).click();
  const input = page.getByRole("combobox");
  await expect(input).toHaveValue("is:hidden tab:Home ");
  await page.keyboard.type("gallery");
  const pane = page.locator("dialog.palette .preview-body");
  await expect(pane.locator(".widget")).toHaveAttribute("data-widget-state", "ok", {
    timeout: 10_000,
  });
  await expect(pane.locator(".widget-figure").first()).toBeVisible();
});

test("without the script the button is not shown", async ({ browser }) => {
  const context = await browser.newContext({ javaScriptEnabled: false });
  const page = await context.newPage();
  await page.goto(PAGE);
  await expect(page.locator(".other-apps")).toHaveCount(3); // in the page, for the script
  await expect(button(page)).toBeHidden();
  expect(await button(page).evaluate((el) => getComputedStyle(el).display)).toBe("none");
  // No room is kept for what never shows.
  await page.setViewportSize({ width: 1440, height: 900 });
  expect(
    await page.evaluate(() => Number.parseFloat(getComputedStyle(document.body).paddingBottom)),
  ).toBe(40);
  await context.close();
});
