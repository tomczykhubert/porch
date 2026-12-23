import type { Page } from "@playwright/test";
import { E2E } from "./ports";
import { expect, test } from "./test";

// Qualifiers in the palette (docs/development/decisions/search.md): is:, group: and tab: typed in
// the field keep only some apps, and the rows of the Filters section complete them.

test.beforeEach(async ({ context, page }) => {
  await context.route(/^https:\/\/\w+\.example\.com\//, (route) =>
    route.fulfill({ contentType: "text/plain", body: "an app" }),
  );
  await page.goto("/");
});

const palette = (page: Page) => page.locator("dialog.palette");
const input = (page: Page) => palette(page).locator("input");
const filters = (page: Page) =>
  palette(page).getByRole("group", { name: "Filters" }).locator(".palette-name");
const headings = (page: Page) => palette(page).locator(".palette-group:not([hidden]) h2");
const chosen = (page: Page) =>
  palette(page).locator('.palette-row[aria-selected="true"] .palette-name');
const groupNames = (page: Page, group: string) =>
  palette(page).getByRole("group", { name: group }).locator(".palette-name");
const noMatch = (page: Page) => palette(page).getByRole("status");

test("two letters of a keyword suggest it, and the best app stays chosen", async ({ page }) => {
  await page.keyboard.press("/");
  await page.keyboard.type("gr");
  await expect(filters(page)).toHaveText(["group:"]);
  await input(page).fill("is");
  await expect(filters(page).first()).toHaveText("is:hidden");
  await expect(chosen(page)).toHaveText("Hypervisor cluster");
});

test("Tab accepts a keyword, and the first value is chosen so Enter completes it", async ({
  page,
}) => {
  await page.keyboard.press("/");
  await page.keyboard.type("gr");
  await page.keyboard.press("Tab");
  await expect(input(page)).toHaveValue("group:");
  await expect(input(page)).toBeFocused();
  await expect(filters(page)).toHaveText([
    "group:Media",
    "group:Apps",
    'group:"Own apps"',
    "group:Cellar",
    "group:Storage",
  ]);
  await expect(chosen(page)).toHaveText("group:Media");
  await page.keyboard.type("c");
  await expect(filters(page)).toHaveText(["group:Cellar"]);
  await page.keyboard.press("Enter");
  await expect(input(page)).toHaveValue("group:Cellar ");
  await expect(headings(page)).toHaveText(["Cellar"]);
  await expect(groupNames(page, "Cellar")).toHaveText([
    "Wine",
    "Gallery",
    "Inbox",
    "Attic",
    "Wishlist",
  ]);
  // The value is whole: Enter opens the best app again.
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL("https://wine.example.com/");
});

test("a click accepts a suggestion and keeps the focus in the input", async ({ page }) => {
  await page.keyboard.press("/");
  await page.keyboard.type("group:");
  await palette(page)
    .getByRole("option", { name: /^group:Storage/ })
    .click();
  await expect(input(page)).toHaveValue("group:Storage ");
  await expect(input(page)).toBeFocused();
  await expect(headings(page)).toHaveText(["Storage"]);
  await expect(groupNames(page, "Storage")).toHaveText(["Boxes"]);
});

test("qualifiers keep apps alone, with each other and with the text", async ({ page }) => {
  await page.keyboard.press("/");
  await page.keyboard.type("films group:media");
  await expect(headings(page)).toHaveText(["Media"]);
  await expect(groupNames(page, "Media")).toHaveText(["Films", "Photos"]);
  await input(page).fill("group:media is:hidden");
  await expect(groupNames(page, "Media")).toHaveText(["Vault"]);
});

test("a query with a qualifier offers no typed address and no web search", async ({ page }) => {
  await page.keyboard.press("/");
  await page.keyboard.type("group: shop.example.com");
  await expect(palette(page).locator(".palette-results")).toBeHidden();
  await input(page).fill("group:");
  await expect(headings(page)).toHaveText([
    "Filters",
    "Media",
    "Apps",
    "Own apps",
    "Cellar",
    "Storage",
  ]);
});

test("a value that matches nothing says so, once, outside the list", async ({ page }) => {
  await page.keyboard.press("/");
  await expect(noMatch(page)).toHaveText("");
  await page.keyboard.type("group:nothing");
  await expect(noMatch(page)).toHaveText("No apps match");
  await expect(noMatch(page)).toBeVisible();
  await expect(palette(page).locator(".palette-results")).toBeHidden();
  await expect(input(page)).toHaveAttribute("aria-expanded", "false");
  await input(page).fill("group:");
  await expect(noMatch(page)).toHaveText("");
  await input(page).fill("group:nothing");
  await page.keyboard.press("Escape");
  await page.keyboard.press("/");
  await expect(noMatch(page)).toHaveText("");
});

// Gallery's monitor reports it down (e2e/porch.yaml). The list is drawn as the field changes, so
// the field is filled again until the palette knows that.
test("is:down lists the apps whose monitor reports them down", async ({ page }) => {
  await page.keyboard.press("/");
  await expect
    .poll(
      async () => {
        await input(page).fill("is");
        return filters(page).allTextContents();
      },
      { timeout: 10_000 },
    )
    .toEqual(["is:hidden", "is:down"]);
  await input(page).fill("is:down");
  await expect(groupNames(page, "Cellar")).toHaveText(["Gallery"]);
});

test("tab: is suggested with a tab bar, and its values are the tabs", async ({ page }) => {
  await page.goto(`http://127.0.0.1:${E2E.backgroundPages.plain}/`); // one tab, Home
  await page.keyboard.press("/");
  await page.keyboard.type("ta");
  await expect(chosen(page)).toHaveText("ta"); // the list is drawn: the web search
  await expect(palette(page).getByRole("group", { name: "Filters" })).toBeHidden();
  await page.goto(`http://127.0.0.1:${E2E.tabPages[3]}/`);
  await page.keyboard.press("/");
  await page.keyboard.type("ta");
  await page.keyboard.press("Tab");
  await expect(filters(page)).toHaveText(["tab:Home", "tab:Media", "tab:Server"]);
  await page.keyboard.type("se");
  await page.keyboard.press("Tab");
  await expect(input(page)).toHaveValue("tab:Server ");
  await expect(palette(page).locator(".palette-row .palette-name")).toHaveText(["Link"]);
});

test("Tab on a value typed whole accepts it, not a longer name", async ({ page }) => {
  await page.keyboard.press("/");
  await page.keyboard.type("group:apps");
  await expect(filters(page)).toHaveText(['group:"Own apps"']);
  await expect(chosen(page)).not.toHaveText(/^group:/);
  await page.keyboard.press("Tab");
  await expect(input(page)).toHaveValue("group:Apps ");
  await expect(input(page)).toBeFocused();
});

test("with no app found, Enter takes the first row after the suggestions", async ({ page }) => {
  await page.keyboard.press("/");
  await page.keyboard.type("tab");
  await expect(chosen(page)).toHaveText("tab"); // the web search
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL("https://search.example.com/?q=tab");
});

test("the suggestions follow the caret", async ({ page }) => {
  await page.keyboard.press("/");
  await page.keyboard.type("gr films");
  await expect(palette(page).getByRole("group", { name: "Filters" })).toBeHidden();
  for (let i = 0; i < "films".length + 1; i++) await page.keyboard.press("ArrowLeft");
  await expect(filters(page)).toHaveText(["group:"]);
  await page.keyboard.press("Tab");
  await expect(input(page)).toHaveValue("group: films");
});

/** Whether the palette took the key from the browser, sent to the input itself. */
const taken = (page: Page, key: string) =>
  input(page).evaluate((el, key) => {
    const e = new KeyboardEvent("keydown", { key, bubbles: true, cancelable: true });
    el.dispatchEvent(e);
    return e.defaultPrevented;
  }, key);

test("with no suggestion, Tab is the browser's", async ({ page }) => {
  await page.keyboard.press("/");
  await page.keyboard.type("films ");
  await expect(chosen(page)).toHaveText("Films");
  expect(await taken(page, "Tab")).toBe(false);
});

// Safari leaves the focus in the closed palette's input after Esc, so its keys still arrive there.
// Playwright's WebKit does not, so the key is sent to the input itself.
test("after Esc, Tab and Enter are the browser's", async ({ page }) => {
  await page.keyboard.press("/");
  await page.keyboard.type("gr");
  await expect(filters(page)).toHaveText(["group:"]);
  await page.keyboard.press("Escape");
  await expect(palette(page)).toBeHidden();
  expect(await taken(page, "Tab")).toBe(false);
  expect(await taken(page, "Enter")).toBe(false);
  await expect(page).toHaveURL("/");
  await expect(input(page)).toHaveValue("gr");
});
