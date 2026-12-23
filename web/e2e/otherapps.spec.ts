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

const palette = (page: Page) => page.locator("dialog.palette");
const chips = (page: Page) =>
  palette(page).getByRole("group", { name: "Group" }).getByRole("button");
const pressed = (page: Page) => chips(page).and(page.locator('[aria-pressed="true"]'));
const rowNames = (page: Page) => palette(page).locator(".palette-row .palette-name");

test("+N opens the palette on Other apps, listing them alone, in page order, and says so", async ({
  page,
}) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.goto(PAGE);
  // A row chosen at an earlier opening is not what the pane shows on this one.
  await page.keyboard.press("/");
  await page.keyboard.press("ArrowDown");
  await expect(palette(page).locator(".preview-name")).toHaveText("Films");
  await page.keyboard.press("Escape");
  await more(page).click();
  await expect(pressed(page)).toHaveText("Other apps");
  // Read with the input's focus: a live region that appears holding its text is not.
  await expect(page.getByRole("combobox")).toHaveAccessibleDescription(/^Group: Other apps/);
  await expect(palette(page).locator("[aria-live=polite]")).toHaveText("");
  const hidden = await apps(page).locator(".other-app-name").allTextContents();
  expect(hidden).toHaveLength(HIDDEN);
  await expect(rowNames(page)).toHaveText(hidden);
  await expect(palette(page).locator(".preview-name")).toHaveText("Audiobooks");
  // Other apps is the last chip: Tab goes round to All.
  await page.keyboard.press("Tab");
  await expect(pressed(page)).toHaveText("All");
  await expect(rowNames(page).first()).toHaveText("Photos");
  await expect(page.getByRole("combobox")).not.toHaveAccessibleDescription(/Group/);
  await page.keyboard.press("Shift+Tab");
  await expect(pressed(page)).toHaveText("Other apps");
  await expect(palette(page).locator("[aria-live=polite]")).toHaveText("Group: Other apps");
  await expect(rowNames(page)).toHaveCount(HIDDEN);
});

test("a click on the search field opens the palette on All, and so does an opening after +N", async ({
  page,
}) => {
  await page.goto(PAGE);
  await page.locator(".search-field").click();
  await expect(pressed(page)).toHaveText("All");
  await expect(rowNames(page).first()).toHaveText("Photos");
  await page.keyboard.press("Escape");
  await more(page).click();
  await expect(pressed(page)).toHaveText("Other apps");
  await page.keyboard.press("Escape");
  await expect(palette(page)).toBeHidden();
  await page.keyboard.press("/");
  await expect(pressed(page)).toHaveText("All");
  await expect(rowNames(page).first()).toHaveText("Photos");
  await expect(palette(page).locator("[aria-live=polite]")).toHaveText("");
  await expect(page.getByRole("combobox")).not.toHaveAccessibleDescription(/Group/);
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

for (const width of [2200, 2600]) {
  test(`every row of the group with the entry is full but the last, ${width} px wide`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height: 900 });
    await page.goto(PAGE);
    await expect(more(page)).toBeVisible();
    const grid = page.locator(".bento", { has: entry(page) });
    const gridBox = await grid.boundingBox();
    const cells = await grid.locator(":scope > *").evaluateAll((els) =>
      els.map((el) => {
        const box = el.getBoundingClientRect();
        return { top: Math.round(box.top), right: box.right };
      }),
    );
    const lastTop = Math.max(...cells.map((c) => c.top));
    for (const top of new Set(cells.map((c) => c.top))) {
      if (top === lastTop) continue;
      const right = Math.max(...cells.filter((c) => c.top === top).map((c) => c.right));
      expect(right).toBeCloseTo((gridBox?.x ?? 0) + (gridBox?.width ?? 0), 0);
    }
  });
}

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
