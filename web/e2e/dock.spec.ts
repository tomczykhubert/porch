import type { Locator, Page } from "@playwright/test";
import { E2E } from "./ports";
import { expect, test } from "./test";

// A tab's dock (e2e/dock/porch.yaml): 30 apps off the page on Home, more than a row holds, three on
// Shelf, a tab of nothing but its dock, and one on Work, which has no dock.

const PAGE = `http://127.0.0.1:${E2E.dockPage}/`;
const HIDDEN = 30;

const dock = (page: Page, tab = "home") => page.locator(`#tab-${tab} .dock`);
const apps = (page: Page, tab = "home") => dock(page, tab).locator("a.dock-app");
const showAll = (page: Page, tab = "home") => dock(page, tab).locator(".dock-all");
const tile = (page: Page, name: string) => page.locator(".tile", { hasText: name });

/** The names of the dock's apps that show, in order. */
async function shownApps(page: Page, tab = "home"): Promise<string[]> {
  return apps(page, tab).filter({ visible: true }).locator(".dock-name").allTextContents();
}

/** The box of an element on the page. */
async function boxOf(
  el: Locator,
): Promise<{ x: number; y: number; width: number; height: number }> {
  const box = await el.boundingBox();
  if (!box) throw new Error("no box: the element is not shown");
  return box;
}

/** How many rows the elements stand in: their distinct tops. */
async function rows(items: Locator): Promise<number> {
  const tops = await items.evaluateAll((els) =>
    els.map((el) => Math.round(el.getBoundingClientRect().top)),
  );
  return new Set(tops).size;
}

test("the dock shows one row of apps, and Show all with the number of the tab's apps", async ({
  page,
}) => {
  await page.goto(PAGE);
  await expect(dock(page).getByRole("heading", { name: "Other apps" })).toBeVisible();
  await expect(showAll(page)).toBeVisible();
  // Its name is its visible words, inside the dock's region.
  await expect(showAll(page)).toHaveAccessibleName(`Show all ${HIDDEN}`);
  await expect(showAll(page)).toHaveText(`Show all ${HIDDEN}`);
  const shown = await shownApps(page);
  expect(shown[0]).toBe("Audiobooks"); // page order
  expect(shown.length).toBeLessThan(HIDDEN);
  expect(await rows(apps(page).filter({ visible: true }))).toBe(1);
  // Only the tab's own apps: Boxes is on Shelf and Slides on Work.
  expect(await apps(page).allTextContents()).not.toContain("Boxes");
  await expect(page.locator("#tab-work .dock")).toHaveCount(0);
});

test("the dock comes after the tab's groups, across its width", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.goto(PAGE);
  const last = await boxOf(tile(page, "Books"));
  const box = await boxOf(dock(page).locator(".dock-card"));
  const grid = await boxOf(page.locator("#tab-home .bento").first());
  expect(box.y).toBeGreaterThan(last.y + last.height);
  expect(box.width).toBe(grid.width);
});

test("Show all opens the palette on the tab's apps off the page, and Esc goes back to it", async ({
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
  await showAll(page).click();
  await expect(palette).toBeVisible();
  await expect(input).toBeFocused();
  await expect(input).toHaveValue("is:hidden tab:Home ");
  const names = await apps(page).locator(".dock-name").allTextContents();
  expect(names).toHaveLength(HIDDEN);
  await expect(palette.locator(".palette-row .palette-name")).toHaveText(names);
  await expect(palette.locator(".preview-name")).toHaveText("Audiobooks");
  await page.keyboard.press("Escape");
  await expect(palette).toBeHidden();
  // Safari does not focus a button on a click, so there the keyboard opens it below.
  if (browserName !== "webkit") await expect(showAll(page)).toBeFocused();
  await showAll(page).focus();
  await page.keyboard.press("Enter");
  await expect(palette).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(showAll(page)).toBeFocused();
  // The qualifiers are plain text: removing them lists every app again.
  await showAll(page).click();
  await input.fill("");
  await expect(palette.locator(".palette-row .palette-name").first()).toHaveText("Photos");
});

test("a tab of nothing but its dock stays on the tab bar, and its Show all names it", async ({
  page,
}) => {
  await page.goto(`${PAGE}#tab-shelf`);
  await expect(page.locator(".tab-links a", { hasText: "Shelf" })).toBeVisible();
  await expect(page.locator("#tab-shelf .bento")).toHaveCount(0);
  await expect.poll(() => shownApps(page, "shelf")).toEqual(["Boxes", "Crates", "Drawers"]);
  await expect(showAll(page, "shelf")).toHaveText("Show all 3");
  await showAll(page, "shelf").click();
  await expect(page.getByRole("combobox")).toHaveValue("is:hidden tab:Shelf ");
  await expect(page.locator("dialog.palette .palette-row .palette-name")).toHaveText([
    "Boxes",
    "Crates",
    "Drawers",
  ]);
});

test("a click on the search field opens the palette empty, and so does an opening after Show all", async ({
  page,
}) => {
  await page.goto(PAGE);
  const input = page.getByRole("combobox");
  await showAll(page).click();
  await expect(input).toHaveValue("is:hidden tab:Home ");
  await page.keyboard.press("Escape");
  await page.locator(".search-field").click();
  await expect(input).toHaveValue("");
  await page.keyboard.press("Escape");
  await page.keyboard.press("/");
  await expect(input).toHaveValue("");
});

test("Tab reaches the dock's apps in the order they show, then Show all, then the next tab's content", async ({
  page,
  browserName,
}) => {
  // Safari moves to links with Option-Tab unless its setting says otherwise.
  const tab = browserName === "webkit" ? "Alt+Tab" : "Tab";
  await page.goto(PAGE);
  await expect(showAll(page)).toBeVisible();
  const shown = await shownApps(page);
  await tile(page, "Books").focus();
  const reached: string[] = [];
  for (const _ of shown) {
    await page.keyboard.press(tab);
    reached.push(
      await page.evaluate(
        () => document.activeElement?.querySelector(".dock-name")?.textContent ?? "",
      ),
    );
  }
  expect(reached).toEqual(shown);
  await page.keyboard.press(tab);
  await expect(showAll(page)).toBeFocused();
  // The dock is the last thing in the tab: the next stop is outside it.
  await page.keyboard.press(tab);
  expect(await page.evaluate(() => document.activeElement?.closest(".dock") ?? null)).toBeNull();
});

test("nothing moves when the script fits the dock", async ({ page }) => {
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
  await expect(showAll(page)).toBeHidden();
  const boxes = async () => ({
    card: await dock(page).locator(".dock-card").boundingBox(),
    list: await dock(page).locator(".dock-list").boundingBox(),
    button: await showAll(page).boundingBox(), // hidden, but in its place
  });
  const before = await boxes();
  const places = await apps(page).evaluateAll((els) =>
    els.map((el) => JSON.stringify(el.getBoundingClientRect())),
  );
  release();
  await expect(showAll(page)).toBeVisible();
  expect(await boxes()).toEqual(before);
  // The apps that still show stand where they stood.
  const after = await apps(page).evaluateAll((els) =>
    els.map((el) => JSON.stringify(el.getBoundingClientRect())),
  );
  const shown = (await shownApps(page)).length;
  expect(after.slice(0, shown)).toEqual(places.slice(0, shown));
});

for (const width of [320, 360, 390]) {
  test(`on a phone (${width} px) the dock shows two rows, with Show all below them`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height: 844 });
    await page.goto(PAGE);
    await expect(showAll(page)).toBeVisible();
    expect(await rows(apps(page).filter({ visible: true }))).toBe(2);
    const card = await boxOf(dock(page).locator(".dock-card"));
    const grid = await boxOf(page.locator("#tab-home .bento").first());
    expect(card.width).toBe(grid.width);
    const list = await boxOf(dock(page).locator(".dock-list"));
    const button = await boxOf(showAll(page));
    expect(button.y).toBeGreaterThanOrEqual(list.y + list.height);
    expect(button.x + button.width).toBeLessThanOrEqual(card.x + card.width);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(
      width,
    );
  });
}

test("Show all is one line, beside the apps, at its content's width", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto(PAGE);
  await expect(showAll(page)).toBeVisible();
  const list = await boxOf(dock(page).locator(".dock-list"));
  const button = await boxOf(showAll(page));
  expect(button.height).toBeLessThan(56); // 3rem, not two lines of text
  expect(button.x).toBeGreaterThanOrEqual(list.x + list.width);
});

test("Show all and the dock's apps are at least 3rem across", async ({ page }) => {
  await page.goto(PAGE);
  await expect(showAll(page)).toBeVisible();
  for (const target of [showAll(page), apps(page).first()]) {
    const box = await boxOf(target);
    expect(box.width).toBeGreaterThanOrEqual(48);
    expect(box.height).toBeGreaterThanOrEqual(48);
  }
});

test("without the script every app off the page shows as a link, and there is no button", async ({
  browser,
}) => {
  const context = await browser.newContext({ javaScriptEnabled: false });
  const page = await context.newPage();
  await page.goto(PAGE);
  await expect(apps(page)).toHaveCount(HIDDEN);
  const list = dock(page).locator(".dock-list");
  expect(await list.evaluate((el) => el.scrollHeight - el.clientHeight)).toBe(0); // none clipped
  await expect(apps(page).last()).toBeVisible();
  await expect(apps(page).last()).toHaveAttribute("href", "https://fonts.example.com");
  await expect(showAll(page)).toBeHidden();
  expect(await showAll(page).evaluate((el) => getComputedStyle(el).display)).toBe("none");
  await context.close();
});
