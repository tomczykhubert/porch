import type { Page } from "@playwright/test";
import { E2E } from "./ports";
import { expect, test } from "./test";

// The group filter (docs/development/decisions/search.md): chips under the palette's input, stepped
// with Tab while the focus stays in the input, and a group's apps found by typing its name.

test.beforeEach(async ({ context, page }) => {
  await context.route(/^https:\/\/\w+\.example\.com\//, (route) =>
    route.fulfill({ contentType: "text/plain", body: "an app" }),
  );
  await page.goto("/");
});

const palette = (page: Page) => page.locator("dialog.palette");
const input = (page: Page) => palette(page).locator("input");
const chips = (page: Page) =>
  palette(page).getByRole("group", { name: "Group" }).getByRole("button");
const pressed = (page: Page) => chips(page).and(page.locator('[aria-pressed="true"]'));
const headings = (page: Page) => palette(page).locator(".palette-group:not([hidden]) h2");
const hint = (page: Page) => palette(page).locator(".palette-hint");
const announced = (page: Page) => palette(page).locator("[aria-live=polite]");
const groupNames = (page: Page, group: string) =>
  palette(page).getByRole("group", { name: group }).locator(".palette-name");

test("the chips are All, each group in page order, and Other apps, with All pressed", async ({
  page,
}) => {
  await page.keyboard.press("/");
  await expect(chips(page)).toHaveText([
    "All",
    "Media",
    "Apps",
    "Own apps",
    "Cellar",
    "Storage",
    "Other apps",
  ]);
  await expect(pressed(page)).toHaveText("All");
});

test("Tab and Shift+Tab step through the chips, and the focus stays in the input", async ({
  page,
}) => {
  await page.keyboard.press("/");
  await page.keyboard.press("Tab");
  await expect(pressed(page)).toHaveText("Media");
  await expect(input(page)).toBeFocused();
  await page.keyboard.press("Shift+Tab");
  await page.keyboard.press("Shift+Tab");
  await expect(pressed(page)).toHaveText("Other apps");
  await expect(input(page)).toBeFocused();
  await page.keyboard.press("Tab");
  await expect(pressed(page)).toHaveText("All");
});

test("a group's chip lists its apps alone, and the arrows and Enter still work", async ({
  page,
}) => {
  await page.keyboard.press("/");
  await page.keyboard.press("Tab");
  await expect(headings(page)).toHaveText(["Media"]);
  await expect(groupNames(page, "Media")).toHaveText([
    "Films",
    "Photos",
    "Music",
    "Vault",
    "Wiki",
    "Code",
    "Repo",
  ]);
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL("https://photos.example.com/");
});

test("while typing, a group's chip hides tabs and sites but keeps the address and the web", async ({
  page,
}) => {
  await page.keyboard.press("/");
  await page.keyboard.press("Tab");
  await page.keyboard.type("shop.example.com");
  await expect(headings(page)).toHaveText(["Web"]);
  await expect(palette(page).getByRole("group", { name: "Visit URL" })).toBeVisible();
  await page.keyboard.press("Shift+Tab");
  await expect(headings(page)).toHaveText(["Sites", "Web"]);
});

test("a click presses a chip and keeps the focus in the input", async ({ page }) => {
  await page.keyboard.press("/");
  await chips(page).filter({ hasText: "Own apps" }).click();
  await expect(pressed(page)).toHaveText("Own apps");
  await expect(headings(page)).toHaveText(["Own apps"]);
  await expect(input(page)).toBeFocused();
});

test("each opening shows every group again", async ({ page }) => {
  await page.keyboard.press("/");
  await page.keyboard.press("Tab");
  await page.keyboard.press("Escape");
  await expect(palette(page)).toBeHidden();
  await page.keyboard.press("/");
  await expect(pressed(page)).toHaveText("All");
  await expect(headings(page)).toHaveText([
    "Media",
    "Apps",
    "Own apps",
    "Cellar",
    "Storage",
    "Sites",
  ]);
  await expect(announced(page)).toHaveText("");
});

test("a chosen group is announced politely, once per choice", async ({ page }) => {
  await page.keyboard.press("/");
  await expect(announced(page)).toHaveText("");
  await page.keyboard.press("Tab");
  await expect(announced(page)).toHaveText("Group: Media");
  await chips(page).filter({ hasText: "All" }).click();
  await expect(announced(page)).toHaveText("All groups");
});

// Safari leaves the focus in the closed palette's input after Esc, so its keys still arrive there.
// Playwright's WebKit does not, so the key is sent to the input itself. It returns whether the
// palette took the key from the browser.
const keyOnClosedInput = async (page: Page, key: string) => {
  await page.keyboard.press("/");
  await page.keyboard.press("Escape");
  await expect(palette(page)).toBeHidden();
  return input(page).evaluate((el, key) => {
    const e = new KeyboardEvent("keydown", { key, bubbles: true, cancelable: true });
    el.dispatchEvent(e);
    return e.defaultPrevented;
  }, key);
};

test("after Esc, Tab is the browser's: it presses no chip and announces nothing", async ({
  page,
}) => {
  expect(await keyOnClosedInput(page, "Tab")).toBe(false);
  // By class: the closed dialog's chips are not in the accessibility tree.
  await expect(palette(page).locator('.palette-chip[aria-pressed="true"]')).toHaveText("All");
  await expect(announced(page)).toHaveText("");
});

test("after Esc, Enter opens nothing", async ({ page }) => {
  expect(await keyOnClosedInput(page, "Enter")).toBe(false);
  await expect(page).toHaveURL("/");
  await expect(palette(page)).toBeHidden();
});

test("typing a group's name lists its apps", async ({ page }) => {
  await page.keyboard.type("media");
  await expect(headings(page)).toHaveText(["Media", "Web"]);
  await expect(groupNames(page, "Media")).toHaveText([
    "Films",
    "Photos",
    "Music",
    "Vault",
    "Wiki",
    "Code",
    "Repo",
  ]);
  await expect(groupNames(page, "Media").locator("mark")).toHaveCount(0);
});

test("the hint shows while typing too and describes the input", async ({ page }) => {
  await page.keyboard.press("/");
  await expect(hint(page)).toHaveText("Tab changes group");
  await expect(hint(page)).toBeVisible();
  await expect(input(page)).toHaveAccessibleDescription("Tab changes group");
  await page.keyboard.type("f");
  await expect(hint(page)).toBeVisible();
  await page.keyboard.press("Escape");
  await page.keyboard.type("f"); // typing on the page opens the palette with a query
  await expect(hint(page)).toBeVisible();
});

// The background test's plain page has a single group.
test("with one group there are no chips and no hint", async ({ page }) => {
  await page.goto(`http://127.0.0.1:${E2E.backgroundPages.plain}/`);
  await page.keyboard.press("/");
  await expect(palette(page).locator(".palette-row")).not.toHaveCount(0);
  await expect(palette(page).locator(".palette-filter")).toBeHidden();
  await expect(input(page)).not.toHaveAttribute("aria-describedby");
});

test("on a phone the chips scroll sideways inside the palette", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 800 });
  await page.keyboard.press("/");
  const scroller = palette(page).locator(".palette-chips");
  await expect(scroller).toHaveCSS("overflow-x", "auto");
  await page.keyboard.press("Shift+Tab");
  await expect(pressed(page)).toHaveText("Other apps");
  // Clear of the fade over the row's last 2rem.
  const inside = async () => {
    const box = await scroller.boundingBox();
    const chip = await pressed(page).boundingBox();
    const clear = box && box.x + box.width - 32;
    return !!box && !!chip && !!clear && chip.x >= box.x - 1 && chip.x + chip.width <= clear + 1;
  };
  await expect.poll(inside).toBe(true);
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390);
});
