import type { Page } from "@playwright/test";
import { E2E } from "./ports";
import { expect, test } from "./test";

// The search palette as a viewer uses it: what it finds, a typed address and the web search.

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

test("a click on the field opens the palette empty, listing every app", async ({ page }) => {
  await page.locator(".search-field").click();
  await expect(palette(page)).toBeVisible();
  await expect(input(page)).toBeFocused();
  await expect(input(page)).toHaveValue("");
  await expect(palette(page).locator(".palette-results")).toBeVisible();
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
  await expect(page).toHaveURL(new RegExp(`127\\.0\\.0\\.1:${E2E.standIn}`));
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

test("a page with one tab offers no tab results", async ({ page }) => {
  await page.goto(`http://127.0.0.1:${E2E.backgroundPages.plain}/`); // one tab, Home
  await page.keyboard.type("home");
  await expect(chosen(page)).toHaveText("home"); // the results are drawn: the web search
  await expect(palette(page).getByRole("group", { name: "Tabs" })).toBeHidden();
});

// The tab pages (e2e/tabs/porch-8.yaml) have a tab bar; at 390 px the last tab is in More.
for (const { device, viewport } of [
  { device: "desktop", viewport: { width: 1280, height: 800 } },
  { device: "phone", viewport: { width: 390, height: 800 } },
]) {
  test(`${device}: typing part of a tab's name and pressing Enter switches to it`, async ({
    page,
  }) => {
    await page.setViewportSize(viewport);
    await page.goto(`http://127.0.0.1:${E2E.tabPages[8]}/`);
    await page.evaluate(() => document.fonts.ready.then(() => undefined));
    await page.keyboard.type("famil");
    await expect(palette(page).getByRole("group", { name: "Tabs" })).toBeVisible();
    await expect(chosen(page)).toHaveText("Family photos");
    await page.keyboard.press("Enter");
    await expect(palette(page)).toBeHidden();
    await expect(page).toHaveURL(/#tab-family-photos$/);
    await expect(page.locator("#tab-family-photos")).toBeInViewport();
    await expect(page.locator('.tab-menu a[href="#tab-family-photos"]')).toHaveAttribute(
      "aria-current",
      "page",
    );
    if (device === "phone") await expect(page.locator(".tab-more")).toContainText("Family photos");
  });
}

test("Enter takes the best match, not the first group's: a name prefix beats a tab", async ({
  page,
}) => {
  await page.goto(`http://127.0.0.1:${E2E.tabPages[3]}/`);
  await page.keyboard.type("o");
  await expect(palette(page).getByRole("group", { name: "Tabs" })).toBeVisible();
  await expect(chosen(page)).toHaveText("One"); // the tile; the tab "Home" has it inside the name
});

test("a click on a tab result switches to the tab and closes the palette", async ({ page }) => {
  await page.goto(`http://127.0.0.1:${E2E.tabPages[8]}/`);
  await page.keyboard.type("smart");
  await palette(page).locator(".palette-row", { hasText: "Smart home" }).click();
  await expect(palette(page)).toBeHidden();
  await expect(page).toHaveURL(/#tab-smart-home$/);
});

test("the web search is the last row and opens the engine with the typed text", async ({
  page,
}) => {
  await page.keyboard.type("fil");
  const rows = palette(page).locator(".palette-row");
  await expect(rows.last()).toContainText("Search with Example Search");
  await expect(chosen(page)).toHaveText("Films"); // a match still comes first
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL("https://search.example.com/?q=fil");
});

test("with no match, Enter searches the web for the text as typed", async ({ page }) => {
  await page.keyboard.type("polka & co");
  await expect(chosen(page)).toHaveText("polka & co");
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL("https://search.example.com/?q=polka%20%26%20co");
});

test("⌘/Ctrl+Enter searches the web in a new tab", async ({ context, page }) => {
  await page.keyboard.type("zzz");
  const opened = context.waitForEvent("page");
  await page.keyboard.press("ControlOrMeta+Enter");
  await expect(await opened).toHaveURL("https://search.example.com/?q=zzz");
  await expect(page).toHaveURL(new RegExp(`127\\.0\\.0\\.1:${E2E.standIn}`));
});

test("long typed text gives way to the engine's label on a phone", async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 640 });
  await page.keyboard.type("a very long search query that someone might type into the palette");
  const row = palette(page).locator(".palette-row").last();
  const label = row.locator(".palette-detail");
  await expect(label).toHaveText("Search with Example Search");
  const [rowBox, labelBox] = [await row.boundingBox(), await label.boundingBox()];
  expect(labelBox && rowBox && labelBox.x + labelBox.width).toBeLessThanOrEqual(
    (rowBox?.x ?? 0) + (rowBox?.width ?? 0),
  );
  expect(await label.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
});

// Also after ↓ reaches the last row. A palette taller than the window showed only its border in
// Safari and lost its bottom rows in Chromium (#170).
for (const { device, viewport } of [
  { device: "desktop", viewport: { width: 1280, height: 400 } },
  { device: "phone", viewport: { width: 320, height: 400 } },
]) {
  test(`on a short ${device} window the input stays in view and the results scroll`, async ({
    page,
  }) => {
    await page.setViewportSize(viewport);
    await page.keyboard.type("a");
    const rows = palette(page).locator(".palette-row");
    await expect(rows.first()).toBeVisible();
    const [panel, field, row] = await Promise.all(
      [palette(page), input(page), rows.first()].map((l) => l.boundingBox()),
    );
    expect(panel?.height).toBeGreaterThanOrEqual((field?.height ?? 0) + (row?.height ?? 0));
    expect(await inputIsReached(page)).toBe(true);
    const results = palette(page).locator(".palette-results");
    expect(await results.evaluate((el) => el.scrollHeight > el.clientHeight)).toBe(true);

    for (let i = await rows.count(); i > 0; i--) await page.keyboard.press("ArrowDown");
    await expect(rows.last()).toHaveAttribute("aria-selected", "true");
    expect(await inputIsReached(page)).toBe(true);
  });
}

// Regression test: a long list left nothing beside the palette to tap, and a phone has no Esc.
for (const width of [320, 390]) {
  test(`on a phone (${width} px) a button closes the palette when the list fills the window`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height: 400 });
    await page.locator(".search-field").click();
    const results = palette(page).locator(".palette-results");
    expect(await results.evaluate((el) => el.scrollHeight > el.clientHeight)).toBe(true);

    await palette(page).getByRole("button", { name: "Close" }).click();
    await expect(palette(page)).toBeHidden();
  });
}

// Whether a click at the input's centre reaches it: it is not clipped away or covered.
function inputIsReached(page: Page): Promise<boolean> {
  return input(page).evaluate((el) => {
    const r = el.getBoundingClientRect();
    const hit = document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2);
    return hit !== null && el.contains(hit);
  });
}

test("typing without diacritics finds the name and marks its own letters", async ({ page }) => {
  await page.keyboard.type("ksieg");
  await expect(chosen(page)).toHaveText("Księgarnia");
  await expect(chosen(page).locator("mark")).toHaveText("Księg");
  await expect(input(page)).toHaveValue("ksieg"); // the typed text is never rewritten
});

test("a half-typed host that matches an app opens the app, not the host", async ({ page }) => {
  await page.keyboard.type("photos.exa");
  const rows = palette(page).locator(".palette-row");
  await expect(rows.first()).toContainText("https://photos.exa");
  await expect(chosen(page)).toHaveText("Photos");
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL("https://photos.example.com/");
});

test("↑ from the chosen match reaches Visit URL", async ({ page }) => {
  await page.route("https://photos.exa/", (route) => route.fulfill({ body: "visited" }));
  await page.keyboard.type("photos.exa");
  await expect(chosen(page)).toHaveText("Photos");
  await page.keyboard.press("ArrowUp");
  await expect(chosen(page)).toHaveText("https://photos.exa");
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL("https://photos.exa/");
});

test("an address that matches nothing is chosen, and Enter visits it", async ({ page }) => {
  await page.keyboard.type("news.example.com/today");
  await expect(chosen(page)).toHaveText("https://news.example.com/today");
  await expect(palette(page).locator(".palette-row").last()).toContainText("Search with");
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL("https://news.example.com/today");
});

test("an address the browser refuses offers no Visit row, and Enter searches the web", async ({
  page,
}) => {
  await page.keyboard.type("localhost:99999");
  await expect(chosen(page)).toHaveText("localhost:99999");
  await expect(palette(page).getByRole("group", { name: "Visit URL" })).toBeHidden();
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL("https://search.example.com/?q=localhost%3A99999");
});

test("typing right after Esc keeps the new text", async ({ page }) => {
  await page.keyboard.type("fil");
  await page.keyboard.press("Escape");
  await page.keyboard.type("music"); // no pause: the closing must not clear what comes next
  await expect(input(page)).toHaveValue("music");
  await expect(chosen(page)).toHaveText("Music");
});

// Pasting is a `paste` event, so it works from the context menu too and needs no clipboard
// permission; the tests send the event with the text in its data.
const paste = (page: Page, text: string) =>
  page.evaluate((data) => {
    const clipboardData = new DataTransfer();
    clipboardData.setData("text/plain", data);
    document.body.dispatchEvent(
      new ClipboardEvent("paste", { clipboardData, bubbles: true, cancelable: true }),
    );
  }, text);

test("pasting on the page opens the palette with the text and its results", async ({ page }) => {
  await paste(page, "phot");
  await expect(palette(page)).toBeVisible();
  await expect(input(page)).toBeFocused();
  await expect(input(page)).toHaveValue("phot");
  await expect(chosen(page)).toHaveText("Photos");
  await page.keyboard.type("o");
  await expect(input(page)).toHaveValue("photo"); // the cursor is at the end
});

test("a multi-line paste becomes one line", async ({ page }) => {
  await paste(page, "\n phot\r\n\tos \n");
  await expect(input(page)).toHaveValue("phot os");
});

test("a paste of only whitespace opens nothing", async ({ page }) => {
  await paste(page, " \n\t ");
  await expect(palette(page)).toBeHidden();
});

test("pasting while the palette is open is left to the browser", async ({ page }) => {
  await page.keyboard.press("p");
  await expect(input(page)).toHaveValue("p");
  await paste(page, "hoto");
  await expect(input(page)).toHaveValue("p"); // the synthetic event inserts nothing by itself
});

test("typing a group's name lists its apps", async ({ page }) => {
  const media = palette(page).getByRole("group", { name: "Media" }).locator(".palette-name");
  await page.keyboard.type("media");
  await expect(palette(page).locator(".palette-group:not([hidden]) h2")).toHaveText([
    "Media",
    "Web",
  ]);
  await expect(media).toHaveText(["Films", "Photos", "Music", "Vault", "Wiki", "Code", "Repo"]);
  await expect(media.locator("mark")).toHaveCount(0);
});
