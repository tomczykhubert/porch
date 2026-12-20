import type { APIRequestContext, Page } from "@playwright/test";
import { E2E } from "./ports";
import { expect, test } from "./test";
import { warm } from "./worker";

// The page's background (docs/configuration.md#page-background): Porch's wallpaper on the main page,
// whose config has no background key, and a page per other form (e2e/backgrounds/porch-<form>.yaml).

const CONTROL = `http://127.0.0.1:${E2E.loginPage}/_control`;

type Theme = "light" | "dark";

const pageOf = (form: keyof typeof E2E.backgroundPages) =>
  `http://127.0.0.1:${E2E.backgroundPages[form]}/`;

test.beforeEach(async ({ request }) => logIn(request));

const shows: { name: string; url: string; files: Record<Theme, string> }[] = [
  {
    name: "Porch's wallpaper by default",
    url: "/",
    files: { light: "/assets/wallpaper-light.jpg", dark: "/assets/wallpaper-dark.jpg" },
  },
  {
    name: "the deployer's image",
    url: pageOf("image"),
    files: { light: "/icons/sky.jpg", dark: "/icons/sky.jpg" },
  },
  {
    name: "the deployer's image per theme",
    url: pageOf("pair"),
    files: { light: "/icons/day.jpg", dark: "/icons/night.jpg" },
  },
];
for (const c of shows) {
  for (const theme of ["light", "dark"] as const) {
    test(`${c.name}, in the ${theme} theme`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: theme });
      await page.goto(c.url);
      expect(await shownImage(page)).toBe(c.files[theme]);
      await expect(page.locator("html")).toHaveAttribute("data-background", "image");
    });
  }
}

test("plain: the theme's colour, with no layer and no image", async ({ page }) => {
  for (const [theme, color] of [
    ["light", "rgb(238, 240, 244)"],
    ["dark", "rgb(11, 12, 16)"],
  ] as const) {
    await page.emulateMedia({ colorScheme: theme });
    await page.goto(pageOf("plain"));
    await expect(page.locator(".page-background")).toHaveCount(0);
    await expect(page.locator("html")).not.toHaveAttribute("data-background", /./);
    await expect(page.locator("body")).toHaveCSS("background-color", color);
  }
});

test("the scrim is the theme's colour at the theme's dim, or the one the config sets, with its blur", async ({
  page,
}) => {
  const scrim = (p: Page) =>
    p.locator(".page-background").evaluate((el) => getComputedStyle(el, "::after").backgroundColor);
  const blur = (p: Page) =>
    p
      .locator(".page-background img")
      .first()
      .evaluate((el) => getComputedStyle(el).filter);
  for (const [theme, dim] of [
    ["light", "0.6"],
    ["dark", "0.45"],
  ] as const) {
    await page.emulateMedia({ colorScheme: theme });
    await page.goto("/");
    expect(await scrim(page)).toMatch(new RegExp(`[,/] ${dim}\\)$`));
    expect(await blur(page)).toBe("none");
    await page.goto(pageOf("image"));
    expect(await scrim(page)).toMatch(/[,/] 0\.7\)$/);
    expect(await blur(page)).toBe("blur(4px)");
  }
});

test("the switch shows the other theme's file at once, already loaded, with no request", async ({
  page,
}) => {
  await page.emulateMedia({ colorScheme: "light" });
  await page.goto("/");
  // Both files load with the page, the hidden one too.
  for (const img of await page.locator(".page-background img").all()) {
    await expect
      .poll(() => img.evaluate((i: HTMLImageElement) => i.naturalWidth))
      .toBeGreaterThan(0);
  }
  const asked: string[] = [];
  page.on("request", (r) => asked.push(new URL(r.url()).pathname));
  const toggle = page.locator(".theme-switch");
  await toggle.click(); // light
  await toggle.click(); // dark
  expect(await shownImage(page)).toBe("/assets/wallpaper-dark.jpg");
  await toggle.click(); // system, on a light device
  expect(await shownImage(page)).toBe("/assets/wallpaper-light.jpg");
  expect(asked.filter((path) => path.includes("wallpaper"))).toEqual([]);
});

test("no request leaves the page's own host", async ({ page }) => {
  const hosts = new Set<string>();
  page.on("request", (r) => hosts.add(new URL(r.url()).host));
  for (const url of ["/", pageOf("pair")]) {
    for (const theme of ["light", "dark"] as const) {
      await page.emulateMedia({ colorScheme: theme });
      await page.goto(url);
      await page.waitForLoadState("load");
    }
  }
  expect([...hosts].sort()).toEqual(
    [`127.0.0.1:${E2E.standIn}`, `127.0.0.1:${E2E.backgroundPages.pair}`].sort(),
  );
});

test("offline, a new tab shows the wallpaper of either theme from the worker's cache", async ({
  context,
}) => {
  await warm(context);
  await context.setOffline(true);
  try {
    for (const theme of ["light", "dark"] as const) {
      const tab = await context.newPage();
      await tab.emulateMedia({ colorScheme: theme });
      await tab.goto("/");
      expect(await shownImage(tab)).toBe(`/assets/wallpaper-${theme}.jpg`);
      await tab.close();
    }
  } finally {
    await context.setOffline(false);
  }
});

/**
 * The path of the one background image shown, once it has loaded, so a missing or late file fails;
 * or why there is none.
 */
async function shownImage(page: Page): Promise<string> {
  const shown = page.locator(".page-background img:visible");
  await expect(shown).toHaveCount(1);
  await expect
    .poll(() => shown.evaluate((i: HTMLImageElement) => i.naturalWidth))
    .toBeGreaterThan(0);
  return shown.evaluate((i: HTMLImageElement) => new URL(i.src).pathname);
}

async function logIn(request: APIRequestContext): Promise<void> {
  await request.post(`${CONTROL}/state`, {
    data: { logged_in: true, user: "alice", groups: ["admins"], denial: "redirect", delay_ms: 200 },
  });
}
