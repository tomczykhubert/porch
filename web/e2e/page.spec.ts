import type { Page } from "@playwright/test";
import { expect, test } from "./test";

// Tiles with `page: false` (e2e/porch.yaml): off the page, still found by search. Their group
// (Cellar) has nothing else on the page, so it is not shown; their tab (Shelf) has the Other apps
// button, so it is, with that alone.

test.beforeEach(async ({ context, page }) => {
  await context.route(/^https:\/\/\w+\.example\.com\//, (route) =>
    route.fulfill({ contentType: "text/plain", body: "an app" }),
  );
  await page.goto("/");
});

const palette = (page: Page) => page.locator("dialog.palette");
const chosen = (page: Page) =>
  palette(page).locator('.palette-row[aria-selected="true"] .palette-name');

test("a tile with page: false is not on the page, nor is a group with nothing left", async ({
  page,
}) => {
  await expect(page.locator(".tile-name", { hasText: "Films" })).toBeVisible();
  for (const name of ["Vault", "Wine", "Boxes"]) {
    await expect(page.locator(".tile-name", { hasText: name })).toHaveCount(0);
  }
  await expect(page.getByRole("heading", { name: "Media" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Cellar" })).toHaveCount(0);
  await expect(page.getByRole("heading", { name: "Storage" })).toHaveCount(0);
});

test("a tab with nothing on the page but its button stays on the tab bar", async ({ page }) => {
  await expect(page.locator(".tab-links a", { hasText: "Shelf" })).toBeVisible();
  await expect(page.locator("#tab-shelf .tile")).toHaveCount(0);
  await page.goto("/#tab-shelf");
  await expect(page.locator("#tab-shelf .other-apps")).toHaveAccessibleName("Other apps 1");
});

test("an unknown tab address shows the first tab", async ({ page }) => {
  await page.goto("/#tab-nowhere");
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

// Below 1274 px the grid has two columns; from there as many as fit up to four, each as
// wide as the tile that holds a widget's three figures (374 px) or wider. A fifth comes where all
// five are 560 px.
for (const [width, columns] of [
  [1273, 2],
  [1274, 3],
  [1280, 3],
  [1800, 4],
  [2560, 4],
  [2975, 4],
  [2976, 5],
  [3440, 5],
  [3840, 6],
] as const) {
  test(`the grid has ${columns} columns, ${width} px wide`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    const widths = await page
      .locator(".bento")
      .first()
      .evaluate((el) => getComputedStyle(el).gridTemplateColumns.split(" ").map(parseFloat));
    expect(widths).toHaveLength(columns);
    if (columns > 2) for (const w of widths) expect(w).toBeGreaterThanOrEqual(374);
  });
}
