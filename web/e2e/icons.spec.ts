import {
  type APIRequestContext,
  type Browser,
  expect,
  type Locator,
  type Page,
  test,
} from "@playwright/test";
import { E2E } from "./ports";

// How an app's icon is drawn (docs/design.md §8): a logo whole and on its own on the tinted tile,
// the initial on a square of the tile's colour. "Photos" (a plain tile) and "Library" (a widget
// tile) have a logo, icons/logo.svg, which fills its canvas so a clipped corner would show;
// "Films" has none.

const TRANSPARENT = "rgba(0, 0, 0, 0)";

const tileIcon = (page: Page, name: string) =>
  page
    .locator(".tile")
    .filter({ has: page.locator(".tile-name", { hasText: name }) })
    .locator(".tile-icon");

/** What the test checks of an icon, as the browser draws it. */
async function look(icon: Locator) {
  return icon.evaluate((el) => {
    const style = getComputedStyle(el);
    const box = el.getBoundingClientRect();
    return {
      background: style.backgroundColor,
      radius: style.borderRadius,
      fit: style.objectFit,
      padding: style.padding,
      size: `${box.width}×${box.height}`,
    };
  });
}

/** The tile's colour (--tile-color) as the browser computes a background in it. */
async function tileColor(icon: Locator): Promise<string> {
  return icon.evaluate((el) => {
    const probe = document.createElement("span");
    probe.style.background = getComputedStyle(el).getPropertyValue("--tile-color");
    document.body.append(probe);
    const color = getComputedStyle(probe).backgroundColor;
    probe.remove();
    return color;
  });
}

// A widget tile on a phone is the case to watch: its icon has its own phone rule.
for (const { name, width } of [
  { name: "Photos", width: 1280 },
  { name: "Library", width: 390 },
]) {
  test(`${name}'s logo is drawn whole with no square behind it, ${width} px wide`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height: 900 });
    await page.goto("/");
    expect(await look(tileIcon(page, name))).toEqual({
      background: TRANSPARENT,
      radius: "0px",
      fit: "contain",
      padding: "2px",
      size: "48×48",
    });
  });
}

for (const { width, radius } of [
  { width: 1280, radius: "14px" },
  { width: 390, radius: "12px" },
]) {
  test(`an app without a logo shows its initial on a square of its colour, ${width} px wide`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height: 900 });
    await page.goto("/");
    const films = tileIcon(page, "Films");
    await expect(films).toHaveText("F");
    const { background, radius: drawn } = await look(films);
    expect(background).toBe(await tileColor(films));
    expect(drawn).toBe(radius);
  });
}

test("in the palette, a logo has no rounded clip and an initial keeps its colour", async ({
  page,
}) => {
  await page.goto("/");
  await page.keyboard.type("fil"); // Films, and Photos by its description
  const row = (name: string) =>
    page
      .locator("dialog.palette .palette-row")
      .filter({ has: page.locator(".palette-name", { hasText: name }) })
      .locator(".palette-icon");
  const logo = await look(row("Photos"));
  expect(logo).toMatchObject({
    background: TRANSPARENT,
    radius: "0px",
    fit: "contain",
    padding: "2px",
  });
  expect((await look(row("Films"))).background).not.toBe(TRANSPARENT);
});

// Icons with a file per theme (docs/configuration.md#icons): the page shows the file of its theme,
// from the first paint and after every switch, with no request beyond the first visit. In
// e2e/porch.yaml the tile Music, the group link Wiki and the icon-only header link Repo have a pair;
// the header link Code has a plain icon.

// The stand-in's control API, on its login server.
const CONTROL = `http://127.0.0.1:${E2E.loginPage}/_control`;

type Theme = "light" | "dark";
// dest is the request's Sec-Fetch-Dest: "image" for the page's <img>, "empty" for the worker's fetch().
type LoggedRequest = { path: string; status: number; dest: string };

test.beforeEach(async ({ request }) => logIn(request));
// A test's page installs the worker after its load event. WebKit finishes an install even after the
// test closes the page, so the install's icon requests would land in the next test's request log:
// each test waits for its worker first.
test.afterEach(async ({ page }) => {
  await page.evaluate(async () => {
    const worker = navigator.serviceWorker;
    if (worker && (await worker.getRegistration())) await worker.ready;
  });
});

const music = (page: Page) => page.locator("a.tile", { hasText: "Music" });
const wiki = (page: Page) => page.locator(".links a", { hasText: "Wiki" });
// An icon-only link sets its image's display (a.icon-link img), which must not undo the hiding.
const repo = (page: Page) => page.locator('.header-links a[aria-label="Repo"]');
const musicRow = (page: Page) => page.locator("dialog.palette .palette-row", { hasText: "Music" });

/** In each place with a pair, the image of theme shows and the other is hidden. */
async function expectFileOf(theme: Theme, places: Locator[]): Promise<void> {
  const other: Theme = theme === "light" ? "dark" : "light";
  for (const place of places) {
    await expect(place.locator(`img.${theme}-only`)).toBeVisible();
    await expect(place.locator(`img.${other}-only`)).toBeHidden();
  }
}

// The page's own CSS decides, before any script of Porch's runs: main.js never loads here, so
// what shows is what the first paint shows. The head script restores a saved choice.
const firstPaint: { name: string; saved?: string; system: Theme; shows: Theme }[] = [
  { name: "system, device light", system: "light", shows: "light" },
  { name: "system, device dark", system: "dark", shows: "dark" },
  { name: "light chosen on a dark device", saved: "light", system: "dark", shows: "light" },
  { name: "dark chosen on a light device", saved: "dark", system: "light", shows: "dark" },
];
for (const c of firstPaint) {
  test(`the first paint shows the file of the theme: ${c.name}`, async ({ browser }) => {
    const page = await pageWithoutScript(browser, c.system, c.saved);
    await page.goto("/");
    await expectFileOf(c.shows, [music(page), wiki(page), repo(page)]);
    // Both files load with the page, so a later switch has the other one at hand.
    for (const img of await music(page).locator("img").all()) {
      await expect
        .poll(() => img.evaluate((i: HTMLImageElement) => i.naturalWidth))
        .toBeGreaterThan(0);
    }
    await page.context().close();
  });
}

test("the switch shows the other file at once, a reload keeps it, and system follows the device", async ({
  page,
}) => {
  await page.emulateMedia({ colorScheme: "light" });
  await page.goto("/");
  const places = [music(page), wiki(page), repo(page)];
  await expectFileOf("light", places); // system on a light device

  const toggle = page.locator(".theme-switch");
  await toggle.click(); // light
  await expectFileOf("light", places);
  await toggle.click(); // dark
  await expectFileOf("dark", places);
  await page.keyboard.type("music");
  await expectFileOf("dark", [musicRow(page)]);
  await page.keyboard.press("Escape");

  await page.reload();
  await expectFileOf("dark", places);

  await toggle.click(); // system
  await expectFileOf("light", places);
  await page.emulateMedia({ colorScheme: "dark" });
  await expectFileOf("dark", places);
  await page.keyboard.type("music");
  await expectFileOf("dark", [musicRow(page)]);
  await page.emulateMedia({ colorScheme: "light" });
  await expectFileOf("light", [musicRow(page)]);
});

test("a plain icon is one image in both themes", async ({ page }) => {
  await page.goto("/");
  const code = page.locator(".header-links a", { hasText: "Code" }).locator("img");
  await expect(code).toHaveCount(1);
  expect(await code.getAttribute("class")).toBeNull();
  for (const theme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme: theme });
    await expect(code).toBeVisible();
  }
});

test("both files load on the first visit; later tabs and theme changes fetch none", async ({
  context,
  page,
  request,
  browserName,
}) => {
  await request.post(`${CONTROL}/requests/reset`);
  await page.goto("/");
  await page.waitForLoadState("load");
  await page.evaluate(() => navigator.serviceWorker.ready.then(() => undefined));
  const log = await requests(request);
  const fetched = (file: string, dest: string) =>
    log.filter((r) => r.path.startsWith(`/icons/${file}?v=`) && r.dest === dest).length;
  for (const file of ["for-light.svg", "for-dark.svg"]) {
    // The page asks for each file once, the hidden one too: neither is lazy.
    expect(fetched(file, "image"), `${file} from the page`).toBe(1);
    // The worker's install asks for it again to store it with the page (#136), at most once: none
    // when its fetch is answered from the browser's HTTP cache (Chromium), one when not (WebKit).
    expect(fetched(file, "empty"), `${file} from the worker`).toBeLessThanOrEqual(1);
  }
  // Browsers evict their HTTP cache (design §5.1): Chromium's would answer what the worker lacks.
  if (browserName === "chromium") {
    await (await context.newCDPSession(page)).send("Network.clearBrowserCache");
  }

  await request.post(`${CONTROL}/requests/reset`);
  const tab = await context.newPage();
  await tab.emulateMedia({ colorScheme: "light" });
  await tab.goto("/");
  await tab.waitForLoadState("load");
  const toggle = tab.locator(".theme-switch");
  for (const theme of ["light", "dark", "light"] as const) {
    await toggle.click(); // light, dark, then system on a light device
    await expectFileOf(theme, [music(tab)]);
  }
  await tab.emulateMedia({ colorScheme: "dark" });
  await expectFileOf("dark", [music(tab)]);
  await tab.keyboard.type("music");
  await expectFileOf("dark", [musicRow(tab)]);
  expect(iconPaths(await requests(request))).toEqual([]);
});

/** A tab in its own context whose main.js never loads and whose saved theme, if any, is set. */
async function pageWithoutScript(browser: Browser, system: Theme, saved?: string): Promise<Page> {
  // Without a worker, so that every request passes the route below.
  const context = await browser.newContext({ serviceWorkers: "block", colorScheme: system });
  await context.route(/\/assets\/main\.js/, (route) => route.abort());
  if (saved) {
    await context.addInitScript((theme) => localStorage.setItem("porch-theme", theme), saved);
  }
  return context.newPage();
}

function iconPaths(log: LoggedRequest[]): string[] {
  return log.map((r) => r.path).filter((p) => p.startsWith("/icons/"));
}

async function logIn(request: APIRequestContext): Promise<void> {
  await request.post(`${CONTROL}/state`, {
    data: { logged_in: true, user: "alice", groups: ["admins"], denial: "redirect", delay_ms: 200 },
  });
}

async function requests(request: APIRequestContext): Promise<LoggedRequest[]> {
  const log: { requests: LoggedRequest[] | null } = await (
    await request.get(`${CONTROL}/requests`)
  ).json();
  return log.requests ?? [];
}
