import type { APIRequestContext, Page } from "@playwright/test";
import { E2E } from "./ports";
import { expect, test } from "./test";
import { hasCompleteCache, warm } from "./worker";

// Audiences of single users (docs/configuration.md#audiences): in e2e/porch.yaml, "Ledger" is for
// alice alone and "Sketchbook" for bob alone, each by the user name the stand-in sends. The server
// leaves a person's tile out of everyone else's page and search, and once the other person's page
// has replaced it, out of the worker's copy too.

const CONTROL = `http://127.0.0.1:${E2E.loginPage}/_control`;

const PEOPLE = [
  { user: "alice", groups: ["admins"], own: "Ledger", other: "Sketchbook" },
  { user: "bob", groups: ["users"], own: "Sketchbook", other: "Ledger" },
];

test.beforeEach(async ({ request }) => as(request, "alice", ["admins"]));
test.afterEach(async ({ request }) => as(request, "alice", ["admins"]));

/** Logs the stand-in in as user, its every answer delayed by delayMs. */
async function as(
  request: APIRequestContext,
  user: string,
  groups: string[],
  delayMs = 200,
): Promise<void> {
  await request.post(`${CONTROL}/state`, {
    data: {
      logged_in: true,
      user,
      groups,
      denial: "redirect",
      delay_ms: delayMs,
      refused_paths: [],
    },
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

// The first tab after the switch may show alice's cached page for one round trip before the check
// replaces it (docs/development/decisions/session-and-instant-load.md): this test claims where the
// page settles, and that the worker's copy is bob's from then on.
test("after alice, bob in the same browser settles on his tiles, and the worker keeps his page", async ({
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

  // The next tab is the worker's copy (a proxy this slow would show), and it is bob's.
  await expect.poll(() => hasCompleteCache(tab)).toBe(true);
  await as(request, "bob", ["users"], 3000);
  const next = await context.newPage();
  await next.goto("/", { timeout: 1500 });
  await expect(tileNamed(next, "Sketchbook")).toBeVisible({ timeout: 1500 });
  await expect(tileNamed(next, "Ledger")).toHaveCount(0);
});
