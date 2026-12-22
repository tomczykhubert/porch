import type { Locator, Page } from "@playwright/test";
import { E2E } from "./ports";
import { expect, test } from "./test";

// The Other apps entry (e2e/otherapps/porch.yaml): 30 apps off the page, more than two rows hold.

const PAGE = `http://127.0.0.1:${E2E.otherAppsPage}/`;
const HIDDEN = 30;

const entry = (page: Page) => page.locator(".other-apps");
const apps = (page: Page) => entry(page).locator("a.other-app");
const more = (page: Page) => entry(page).locator(".other-apps-more button");
const tile = (page: Page, name: string) => page.locator(".tile", { hasText: name });

/** The names of the entry's apps that show, in order. */
async function shownApps(page: Page): Promise<string[]> {
  return apps(page).filter({ visible: true }).locator(".other-app-name").allTextContents();
}

/** How many rows the elements stand in: their distinct tops. */
async function rows(items: Locator): Promise<number> {
  const tops = await items.evaluateAll((els) =>
    els.map((el) => Math.round(el.getBoundingClientRect().top)),
  );
  return new Set(tops).size;
}

test("the entry shows two rows of apps and +N for the rest", async ({ page }) => {
  await page.goto(PAGE);
  await expect(more(page)).toBeVisible();
  const shown = await shownApps(page);
  expect(shown[0]).toBe("Audiobooks"); // page order: the entry's own tab first
  await expect(more(page)).toHaveAccessibleName(
    `${HIDDEN - shown.length} more: show the other apps`,
  );
  await expect(more(page)).toContainText(`+${HIDDEN - shown.length}`);
  expect(await rows(entry(page).locator("li:visible"))).toBe(2);
});

test("+N opens the palette, by a click or by the keyboard, and Esc goes back to it", async ({
  page,
}) => {
  await page.goto(PAGE);
  const palette = page.locator("dialog.palette");
  await more(page).click();
  await expect(palette).toBeVisible();
  await expect(page.getByRole("combobox")).toBeFocused();
  await expect(page.getByRole("combobox")).toHaveValue("");
  await page.keyboard.press("Escape");
  await expect(palette).toBeHidden();
  await more(page).focus();
  await page.keyboard.press("Enter");
  await expect(palette).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(more(page)).toBeFocused();
});

test("Tab reaches the entry's apps in the order they show, then +N, then the next tile", async ({
  page,
  browserName,
}) => {
  // Safari moves to links with Option-Tab unless its setting says otherwise.
  const tab = browserName === "webkit" ? "Alt+Tab" : "Tab";
  await page.goto(PAGE);
  await expect(more(page)).toBeVisible();
  const shown = await shownApps(page);
  await tile(page, "Music").focus();
  const reached: string[] = [];
  for (const _ of shown) {
    await page.keyboard.press(tab);
    reached.push(
      await page.evaluate(
        () => document.activeElement?.querySelector(".other-app-name")?.textContent ?? "",
      ),
    );
  }
  expect(reached).toEqual(shown);
  await page.keyboard.press(tab);
  await expect(more(page)).toBeFocused();
  await page.keyboard.press(tab);
  await expect(tile(page, "Books")).toBeFocused();
});

test("nothing moves when +N takes the last place", async ({ page }) => {
  let release = () => {};
  const held = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route(/\/assets\/main\.js/, async (route) => {
    await held;
    await route.continue();
  });
  await page.goto(PAGE, { waitUntil: "commit" });
  await expect(tile(page, "Books")).toBeVisible();
  await expect(more(page)).toBeHidden();
  const boxes = async () => ({
    entry: await entry(page).boundingBox(),
    books: await tile(page, "Books").boundingBox(),
  });
  const before = await boxes();
  const places = await apps(page).evaluateAll((els) =>
    els.map((el) => JSON.stringify(el.getBoundingClientRect())),
  );
  release();
  await expect(more(page)).toBeVisible();
  expect(await boxes()).toEqual(before);
  // "+N" stands where the first app it replaced stood.
  const replaced = (await shownApps(page)).length;
  const plus = await more(page).evaluate((el) => JSON.stringify(el.getBoundingClientRect()));
  expect(plus).toBe(places[replaced]);
});

test("on a phone the entry takes the row", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(PAGE);
  await expect(more(page)).toBeVisible();
  const grid = await page.locator(".bento", { has: entry(page) }).boundingBox();
  const cell = await entry(page).boundingBox();
  expect(cell?.width).toBe(grid?.width);
  expect(await rows(entry(page).locator("li:visible"))).toBe(2);
});

test("without the script every app off the page shows as a link", async ({ browser }) => {
  const context = await browser.newContext({ javaScriptEnabled: false });
  const page = await context.newPage();
  await page.goto(PAGE);
  await expect(apps(page)).toHaveCount(HIDDEN);
  const list = entry(page).locator(".other-apps-list");
  expect(await list.evaluate((el) => el.scrollHeight - el.clientHeight)).toBe(0); // none clipped
  await expect(apps(page).last()).toBeVisible();
  await expect(apps(page).last()).toHaveAttribute("href", "https://fonts.example.com");
  await expect(more(page)).toBeHidden();
  await context.close();
});
