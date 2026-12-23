import type { Page } from "@playwright/test";
import { expect, test } from "./test";

// Tiles with `page: false` (e2e/porch.yaml): off the page, still found by search. Their group
// (Cellar) and their tab (Shelf) have nothing else on the page, so neither is shown.

test.beforeEach(async ({ context, page }) => {
  await context.route(/^https:\/\/\w+\.example\.com\//, (route) =>
    route.fulfill({ contentType: "text/plain", body: "an app" }),
  );
  await page.goto("/");
});

const palette = (page: Page) => page.locator("dialog.palette");
const chosen = (page: Page) =>
  palette(page).locator('.palette-row[aria-selected="true"] .palette-name');

test("a tile with page: false is not on the page, nor are a group and a tab with nothing left", async ({
  page,
}) => {
  await expect(page.locator(".tile-name", { hasText: "Films" })).toBeVisible();
  for (const name of ["Vault", "Wine", "Boxes"]) {
    await expect(page.locator(".tile-name", { hasText: name })).toHaveCount(0);
  }
  await expect(page.getByRole("heading", { name: "Media" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Cellar" })).toHaveCount(0);
  await expect(page.getByRole("heading", { name: "Storage" })).toHaveCount(0);
  await expect(page.locator("#tab-shelf")).toHaveCount(0);
  await expect(page.locator(".tab-bar")).toHaveCount(0);
});

test("the address of a tab that is not on the page shows the first tab", async ({ page }) => {
  await page.goto("/#tab-shelf");
  await expect(page.locator("#tab-home")).toBeVisible();
  await expect(page.getByRole("heading", { name: "Media" })).toBeVisible();
});

for (const [typed, name, url] of [
  ["vault", "Vault", "https://vault.example.com/"],
  ["wine", "Wine", "https://wine.example.com/"],
  ["boxes", "Boxes", "https://boxes.example.com/"],
] as const) {
  test(`search finds ${name}, which is off the page, and opens it`, async ({ page }) => {
    await page.keyboard.type(typed);
    await expect(chosen(page)).toHaveText(name);
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL(url);
  });
}

// Columns follow the window: three, four, five, six, and no more than six.
for (const [width, columns] of [
  [1280, 3],
  [1800, 4],
  [2200, 5],
  [2600, 6],
  [3440, 6],
] as const) {
  test(`the grid has ${columns} columns, ${width} px wide`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    const count = await page
      .locator(".bento")
      .first()
      .evaluate((el) => getComputedStyle(el).gridTemplateColumns.split(" ").length);
    expect(count).toBe(columns);
  });
}

test("above six columns the grid and the top bar stop growing and stay centred", async ({
  page,
}) => {
  await page.setViewportSize({ width: 3440, height: 900 });
  // A classic scrollbar takes its width from the content, so it is the room the page has.
  const { cw, scrollbar } = await page.evaluate(() => ({
    cw: document.documentElement.clientWidth,
    scrollbar: innerWidth - document.documentElement.clientWidth,
  }));
  for (const selector of [".bento", ".top-bar"]) {
    const box = await page.locator(selector).first().boundingBox();
    const width = box?.width ?? 0;
    const left = box?.x ?? 0;
    expect(width).toBeLessThanOrEqual(2714);
    expect(width).toBeGreaterThanOrEqual(2714 - scrollbar - 1);
    expect(Math.abs(left - (cw - left - width))).toBeLessThanOrEqual(1);
  }
});
