import type { Page } from "@playwright/test";
import { expect, test } from "./test";

// Browse mode (docs/development/decisions/search.md): the palette with an empty field lists every
// app and site, in sections by the config's groups, and shows the first row in the pane.

test.beforeEach(async ({ context, page }) => {
  await context.route(/^https:\/\/\w+\.example\.com\//, (route) =>
    route.fulfill({ contentType: "text/plain", body: "an app" }),
  );
  await page.goto("/");
});

const palette = (page: Page) => page.locator("dialog.palette");
const input = (page: Page) => palette(page).locator("input");
const headings = (page: Page) => palette(page).locator(".palette-group:not([hidden]) h2");
const field = (page: Page) => page.locator(".search-field");

async function expectBrowsing(page: Page) {
  await expect(palette(page)).toBeVisible();
  await expect(input(page)).toBeFocused();
  await expect(input(page)).toHaveValue("");
  await expect(headings(page).first()).toHaveText("Media");
  await expect(
    palette(page).locator('.palette-row[aria-selected="true"] .palette-name'),
  ).toHaveText("Films");
}

test("a click on the search field browses", async ({ page }) => {
  await field(page).click();
  await expectBrowsing(page);
});

test("/ outside a field browses and is not typed", async ({ page }) => {
  await page.keyboard.press("/");
  await expectBrowsing(page);
});

test("the apps are in sections by group, merged by name, then the sites", async ({ page }) => {
  // Vault is kept off the page (page: false): browsing lists it all the same.
  await field(page).click();
  const names = await headings(page).allTextContents();
  expect(names.slice(0, 2)).toEqual(["Media", "Apps"]);
  expect(names.at(-1)).toBe("Sites");
  expect(new Set(names).size).toBe(names.length);
  await expect(palette(page).getByRole("group", { name: "Tabs" })).toBeHidden();
  const media = palette(page).getByRole("group", { name: "Media" });
  await expect(media.locator(".palette-name")).toHaveText([
    "Films",
    "Photos",
    "Music",
    "Vault",
    "Wiki",
    "Code",
    "Repo",
  ]);
});

test("the preview pane shows the first row", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await field(page).click();
  await expect(palette(page).locator(".preview-name")).toHaveText("Films");
  await page.keyboard.press("ArrowDown");
  await expect(palette(page).locator(".preview-name")).toHaveText("Photos");
});

test("Enter opens the first row, and Escape closes the palette", async ({ page }) => {
  await page.keyboard.press("/");
  await expect(palette(page)).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(palette(page)).toBeHidden();
  await page.keyboard.press("/");
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL("https://films.example.com/");
});

test("typing in browse mode searches, and clearing the field browses again", async ({ page }) => {
  await field(page).click();
  await page.keyboard.type("phot");
  await expect(
    palette(page).getByRole("group", { name: "Media" }).locator(".palette-name"),
  ).toHaveText(["Photos"]);
  await expect(headings(page).first()).toHaveText("Media");
  await input(page).fill("");
  await expect(palette(page).locator(".palette-row").nth(1)).toBeVisible();
  await expect(headings(page).nth(1)).toHaveText("Apps");
});

test("while typing, apps are in their group's section and Enter takes the best match", async ({
  page,
}) => {
  await page.keyboard.type("m");
  await expect(headings(page).first()).toHaveText("Tabs"); // Home matches
  await expect(headings(page)).toContainText(["Tabs", "Media", "Apps"]);
  await expect(
    palette(page).locator('.palette-row[aria-selected="true"] .palette-name'),
  ).toHaveText("Music");
});

test("the search field shows the / key where the pointer is fine", async ({ page }) => {
  await expect(field(page)).toHaveAttribute("aria-keyshortcuts", "/");
  await expect(field(page).locator(".search-key")).toBeVisible();
});

test("Ctrl or ⌘ with / is left to the browser", async ({ page }) => {
  await page.keyboard.press("ControlOrMeta+/");
  await expect(palette(page)).toBeHidden();
});

test("/ in the open palette is typed", async ({ page }) => {
  await page.keyboard.press("/");
  await page.keyboard.type("a/b");
  await expect(input(page)).toHaveValue("a/b");
});

test("Escape after opening from the search field returns the focus to it", async ({ page }) => {
  // Focused and pressed, as a keyboard does: Safari does not focus a button that is clicked.
  await field(page).focus();
  await page.keyboard.press("Enter");
  await expect(palette(page)).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(palette(page)).toBeHidden();
  await expect(field(page)).toBeFocused();
});

test.describe("without JavaScript", () => {
  test.use({ javaScriptEnabled: false });

  test("the search field shows no / key", async ({ page }) => {
    await page.goto("/");
    await expect(page.locator(".search-key")).toBeHidden();
  });
});
