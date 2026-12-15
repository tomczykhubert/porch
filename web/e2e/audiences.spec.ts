import type { APIRequestContext, Page } from "@playwright/test";
import { E2E } from "./ports";
import { expect, test } from "./test";
import { warm } from "./worker";

// Audiences of single users (docs/configuration.md#audiences): in e2e/porch.yaml, "Ledger" is for
// alice alone and "Sketchbook" for bob alone, each by the user name the stand-in sends. A person's
// tile reaches no one else: not their page, not their search, not the worker's copy of the page.

const CONTROL = `http://127.0.0.1:${E2E.loginPage}/_control`;

const PEOPLE = [
  { user: "alice", groups: ["admins"], own: "Ledger", other: "Sketchbook" },
  { user: "bob", groups: ["users"], own: "Sketchbook", other: "Ledger" },
];

test.beforeEach(async ({ request }) => as(request, "alice", ["admins"]));
test.afterEach(async ({ request }) => as(request, "alice", ["admins"]));

async function as(request: APIRequestContext, user: string, groups: string[]): Promise<void> {
  await request.post(`${CONTROL}/state`, {
    data: { logged_in: true, user, groups, denial: "redirect", delay_ms: 200, refused_paths: [] },
  });
}

const tileNamed = (page: Page, name: string) => page.locator(".tile-name", { hasText: name });
const paletteNames = (page: Page) => page.locator("dialog.palette .palette-name");

for (const { user, groups, own, other } of PEOPLE) {
  test(`${user} sees ${own} and finds it, and nothing of ${other}, in the page or its search`, async ({
    page,
    request,
  }) => {
    await as(request, user, groups);
    // The page's HTML holds the tiles and the search index: the other's tile is in neither.
    const html = await (await request.get("/")).text();
    expect(html).toContain(own);
    expect(html).not.toContain(other);

    await page.goto("/");
    await expect(tileNamed(page, own)).toBeVisible();
    await expect(tileNamed(page, other)).toHaveCount(0);

    await page.keyboard.type(own.toLowerCase());
    await expect(paletteNames(page).first()).toHaveText(own);
    await page.keyboard.press("Escape");
    // Only the web search row is left, holding the typed text.
    await page.keyboard.type(other.toLowerCase());
    await expect(paletteNames(page)).toHaveText([other.toLowerCase()]);
  });
}

test("after alice, bob in the same browser gets his own tile and not hers", async ({
  context,
  request,
}) => {
  const first = await warm(context);
  await expect(tileNamed(first, "Ledger")).toBeVisible();
  await as(request, "bob", ["users"]);

  const tab = await context.newPage();
  await tab.goto("/");
  await expect(tileNamed(tab, "Sketchbook")).toBeVisible();
  await expect(tileNamed(tab, "Ledger")).toHaveCount(0);
});
