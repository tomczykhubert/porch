import { expect, type Page, test } from "@playwright/test";

// The search field and palette (#22) and what they find (#24, #23), as a viewer uses them.

test.beforeEach(async ({ context, page }) => {
  // The apps in e2e/porch.yaml do not exist; answer for them so opening one stays offline.
  await context.route(/^https:\/\/\w+\.example\.com\//, (route) =>
    route.fulfill({ contentType: "text/plain", body: "an app" }),
  );
  await page.goto("/");
});

const palette = (page: Page) => page.locator("dialog.palette");
const input = (page: Page) => palette(page).locator("input");
const chosen = (page: Page) =>
  palette(page).locator('.palette-row[aria-selected="true"] .palette-name');

test("a keystroke on a fresh page opens the palette with that character", async ({ page }) => {
  await page.keyboard.press("p");
  await expect(palette(page)).toBeVisible();
  await expect(input(page)).toBeFocused();
  await expect(input(page)).toHaveValue("p");
});

test("typing goes on in the palette and chooses the best match", async ({ page }) => {
  await page.keyboard.type("phot");
  await expect(input(page)).toHaveValue("phot");
  await expect(chosen(page)).toHaveText("Photos");
});

test("a click on the field opens the palette empty, with no list", async ({ page }) => {
  await page.locator(".search-field").click();
  await expect(palette(page)).toBeVisible();
  await expect(input(page)).toBeFocused();
  await expect(input(page)).toHaveValue("");
  await expect(palette(page).locator(".palette-results")).toBeHidden();
});

test("↓ and ↑ choose a row, Enter opens it in this tab", async ({ page }) => {
  await page.keyboard.type("fil");
  await expect(chosen(page)).toHaveText("Films"); // name before description
  await page.keyboard.press("ArrowDown");
  await expect(chosen(page)).toHaveText("Photos");
  await page.keyboard.press("ArrowUp");
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL("https://photos.example.com/");
});

test("⌘/Ctrl+Enter opens the row in a new tab and keeps the page", async ({ context, page }) => {
  await page.keyboard.type("music");
  const opened = context.waitForEvent("page");
  await page.keyboard.press("ControlOrMeta+Enter");
  const tab = await opened;
  await expect(tab).toHaveURL("https://music.example.com/");
  await expect(page).toHaveURL(/127\.0\.0\.1:18000/);
});

test("Esc closes the palette, and it opens empty again", async ({ page }) => {
  await page.keyboard.type("fil");
  await expect(palette(page)).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(palette(page)).toBeHidden();
  await page.locator(".search-field").click();
  await expect(input(page)).toHaveValue("");
});

test("shortcuts and the space bar do not open the palette", async ({ page }) => {
  await page.keyboard.press("ControlOrMeta+k");
  await page.keyboard.press(" ");
  await expect(palette(page)).toBeHidden();
});

test("on a focused tile, Enter opens the tile and typing still searches", async ({ page }) => {
  const tile = page.locator('a.tile[href="https://music.example.com"]');
  await tile.focus();
  await page.keyboard.type("wi");
  await expect(input(page)).toHaveValue("wi");
  await expect(chosen(page)).toHaveText("Wiki");
  await page.keyboard.press("Escape");
  await tile.focus();
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL("https://music.example.com/");
});

test("a hidden site is not on the page but is found, under Sites", async ({ page }) => {
  await expect(page.locator('a[href="https://shop.example.com"]')).toHaveCount(0);
  await page.keyboard.type("market");
  await expect(chosen(page)).toHaveText("Shop");
  await expect(palette(page).getByRole("group", { name: "Sites" })).toBeVisible();
});

test("typing without diacritics finds the name and marks its own letters", async ({ page }) => {
  await page.keyboard.type("ksieg");
  await expect(chosen(page)).toHaveText("Księgarnia");
  await expect(chosen(page).locator("mark")).toHaveText("Księg");
  await expect(input(page)).toHaveValue("ksieg"); // the typed text is never rewritten
});
