import { readdirSync, readFileSync } from "node:fs";
import type { Locator, Page } from "@playwright/test";
import type { Widget } from "../src/generated/api";
import { E2E } from "./ports";
import { expect, test } from "./test";

// The palette's preview pane (docs/development/decisions/search.md): what it shows for each kind
// of row, where it shows, and that an app's status and figures are always its tile's.

// The stand-in's state is shared by every test file: alice, an admin, sees every tile.
const CONTROL = `http://127.0.0.1:${E2E.loginPage}/_control`;

test.beforeEach(async ({ context, request }) => {
  await request.post(`${CONTROL}/state`, {
    data: { logged_in: true, user: "alice", groups: ["admins"], denial: "redirect", delay_ms: 200 },
  });
  // The apps in e2e/porch.yaml do not exist; answer for them so opening one stays offline.
  await context.route(/^https:\/\/\w+\.example\.com\//, (route) =>
    route.fulfill({ contentType: "text/plain", body: "an app" }),
  );
});

const palette = (page: Page) => page.locator("dialog.palette");
const input = (page: Page) => palette(page).locator("input");
const pane = (page: Page) => page.getByRole("region", { name: "Preview" });
const slot = (page: Page, name: string) => palette(page).locator(`.preview-${name}`);
const chosen = (page: Page) =>
  palette(page).locator('.palette-row[aria-selected="true"] .palette-name');
const tile = (page: Page, name: string) =>
  page.locator("a.tile").filter({ has: page.locator(".tile-name", { hasText: name }) });

const FIRST_STATUS_MS = 2_000;
const REFRESH_MS = 60_000;

test.describe("on the page", () => {
  test.beforeEach(async ({ page }) => {
    await page.goto("/");
  });

  test("an app with a widget shows its tile's figures and status, where it is and its address", async ({
    page,
  }) => {
    const pve = tile(page, "Hypervisor cluster");
    await expect(pve.locator(".widget")).toHaveAttribute("data-widget-state", "ok", {
      timeout: 10_000,
    });
    await page.keyboard.type("hyperv");
    await expect(pane(page)).toBeVisible();
    await expect(slot(page, "name")).toHaveText("Hypervisor cluster");
    await expect(slot(page, "place")).toHaveText("Apps"); // one tab: the group alone
    await expect(slot(page, "address")).toHaveText("pve.example.com");
    const figures = await pve.locator(".widget-figure").allTextContents();
    await expect(slot(page, "body").locator(".widget-figure")).toHaveText(figures);
    await expect(slot(page, "status")).toHaveText(
      (await pve.locator(".tile-status").getAttribute("title")) ?? "",
    );
  });

  test("an app without a widget shows its status and place, and no figures", async ({ page }) => {
    await page.keyboard.type("notes");
    await expect(slot(page, "name")).toHaveText("Notes and journal");
    await expect(slot(page, "description")).toHaveText("Notes of the family");
    await expect(slot(page, "status")).not.toBeEmpty();
    await expect(slot(page, "place")).toHaveText("Apps");
    await expect(slot(page, "body")).toBeEmpty();
  });

  for (const { what, query, name, description, place, address, body } of [
    {
      what: "a shortcut",
      query: "wiki",
      name: "Wiki",
      description: "",
      place: "Media",
      address: "wiki.example.com",
      body: "",
    },
    {
      what: "a site",
      query: "market",
      name: "Shop",
      description: "marketplace",
      place: "",
      address: "shop.example.com",
      body: "",
    },
    {
      what: "a typed address",
      query: "news.example.com/today",
      name: "news.example.com",
      description: "Visit URL",
      place: "",
      address: "",
      body: "https://news.example.com/today",
    },
    {
      what: "the web search",
      query: "polka & co",
      name: "polka & co",
      description: "Search with Example Search",
      place: "",
      address: "search.example.com",
      body: "",
    },
  ]) {
    test(`${what} shows its own slots and leaves the others empty`, async ({ page }) => {
      await page.keyboard.type(query);
      await expect(chosen(page)).toContainText(name === "news.example.com" ? query : name);
      await expect(slot(page, "name")).toHaveText(name);
      await expect(slot(page, "description")).toHaveText(description);
      await expect(slot(page, "status")).toBeEmpty();
      await expect(slot(page, "place")).toHaveText(place);
      await expect(slot(page, "address")).toHaveText(address);
      await expect(slot(page, "body")).toHaveText(body);
    });
  }

  test("nothing in the pane moves from one kind of row to another", async ({ page }) => {
    await page.keyboard.type("x");
    const boxes: string[] = [];
    for (const query of [
      "hyperv",
      "requests",
      "notes",
      "wiki",
      "market",
      "news.example.com/x",
      "polka",
    ]) {
      await input(page).fill(query);
      await expect(slot(page, "name")).not.toBeEmpty();
      boxes.push(await slotBoxes(page));
    }
    // ↓ through a typed address, an app and the web search.
    await input(page).fill("photos.exa");
    for (let i = 0; i < 3; i++) {
      boxes.push(await slotBoxes(page));
      await page.keyboard.press("ArrowDown");
    }
    expect(new Set(boxes).size, boxes.join("\n")).toBe(1);
  });

  test("the actions are links outside the Tab order that show their keys", async ({ page }) => {
    await page.keyboard.type("films");
    const actions = pane(page).getByRole("link");
    await expect(actions).toHaveText([/^Open/, /^Open in a new tab/]);
    for (const action of await actions.all()) {
      await expect(action).toHaveAttribute("tabindex", "-1");
      await expect(action).toHaveAttribute("href", "https://films.example.com/");
    }
    await expect(actions.locator("kbd")).toHaveText(["↵", /^(⌘|Ctrl )↵$/]);
    await page.keyboard.press("Tab");
    expect(await pane(page).evaluate((el) => el.contains(document.activeElement))).toBe(false);
  });

  test("a click on Open in a new tab opens the app there and keeps the palette", async ({
    context,
    page,
  }) => {
    await page.keyboard.type("films");
    const opened = context.waitForEvent("page");
    await pane(page).getByRole("link", { name: "Open in a new tab" }).click();
    await expect(await opened).toHaveURL("https://films.example.com/");
    await expect(palette(page)).toBeVisible();
    await expect(input(page)).toBeFocused();
  });

  test("an arrow key announces only the row: the pane is not live", async ({ page }) => {
    await page.keyboard.type("fil");
    await page.keyboard.press("ArrowDown");
    const row = palette(page).locator('.palette-row[aria-selected="true"]');
    await expect(input(page)).toHaveAttribute(
      "aria-activedescendant",
      (await row.getAttribute("id")) ?? "",
    );
    await expect(slot(page, "name")).toHaveText("Photos");
    const live = "[aria-live], [role=status]:not(.palette-empty), [role=alert]";
    await expect(page.locator(live)).toHaveCount(0);
    // The palette's own live region speaks only when the qualifiers keep no app.
    await expect(palette(page).locator(".palette-empty")).toHaveText("");
    await expect(row).not.toHaveAttribute("aria-describedby");
  });

  test("a suggested qualifier shows as typed, with what it keeps, and no actions", async ({
    page,
  }) => {
    await page.keyboard.press("/");
    await page.keyboard.type("group:");
    await expect(chosen(page)).toHaveText("group:Media");
    await expect(slot(page, "name")).toHaveText("group:Media");
    await expect(slot(page, "description")).toHaveText("Apps in this group");
    await expect(slot(page, "place")).toBeEmpty();
    await expect(slot(page, "address")).toBeEmpty();
    await expect(slot(page, "actions")).toBeHidden();
  });

  // Every locale's words, in the page's face and in a wide fallback, as a system without the
  // page's fonts may draw them.
  for (const font of ["", "Verdana, 'DejaVu Sans', sans-serif"]) {
    test(`the actions' words fit whole in every locale, in ${font || "the page's face"}`, async ({
      page,
    }) => {
      await page.evaluate(() => document.fonts.ready.then(() => undefined));
      await page.keyboard.type("films");
      await expect(pane(page)).toBeVisible();
      const problems: string[] = [];
      for (const [locale, words] of Object.entries(LOCALES)) {
        const cut = await page.evaluate(
          ({ font, words }) => {
            const pane = document.querySelector<HTMLElement>(".palette-preview");
            if (!pane) return ["no pane"];
            pane.style.fontFamily = font;
            const set = (selector: string, text = "") => {
              const el = pane.querySelector(selector);
              if (el) el.textContent = text;
            };
            set(".preview-open-word", words["preview.open"]);
            set(".preview-show-word", words["preview.show"]);
            set(".preview-new-tab .preview-label", words["preview.new_tab"]);
            set(".preview-new-tab kbd", `${words["preview.ctrl"]} ↵`);
            const row = pane.querySelector(".preview-actions");
            if (!row) return ["no actions"];
            return [...row.querySelectorAll(".preview-action, .preview-label")]
              .filter(
                (el) =>
                  el.scrollWidth > el.clientWidth ||
                  el.getBoundingClientRect().right > row.getBoundingClientRect().right,
              )
              .map((el) => el.textContent ?? "");
          },
          { font, words },
        );
        problems.push(...cut.map((text) => `${locale}: "${text}" is cut`));
      }
      expect(problems).toEqual([]);
    });
  }
});

// On the page's own clock, paused, so a pointer rests only when the test lets time pass.
test.describe("with the pointer", () => {
  const REST_MS = 150;
  const START = new Date("2026-01-05T10:00:00").getTime();
  test.beforeEach(async ({ page }) => {
    await page.clock.install({ time: START });
    await page.goto("/");
    await page.clock.pauseAt(START + 10_000);
    await page.keyboard.type("fil"); // Films, Photos, the web search
  });
  const rows = (page: Page) => palette(page).locator(".palette-row");
  const middle = async (row: Locator, x = 40) => {
    const b = await box(row);
    return [b.x + x, b.y + b.height / 2] as const;
  };

  test("moving towards the pane keeps the chosen row, until it rests on another", async ({
    page,
  }) => {
    await page.mouse.move(...(await middle(rows(page).nth(0))));
    await expect(chosen(page)).toHaveText("Films");
    // Rightwards and a little down, over Photos.
    const photosRight = await middle(rows(page).nth(1), (await box(rows(page).nth(1))).width - 20);
    await page.mouse.move(...photosRight, { steps: 10 });
    await expect(chosen(page)).toHaveText("Films");
    await expect(slot(page, "name")).toHaveText("Films");
    await page.clock.runFor(REST_MS);
    await expect(chosen(page)).toHaveText("Photos");
    await expect(slot(page, "name")).toHaveText("Photos");
  });

  test("a pointer that reaches the pane keeps the row it set out from", async ({ page }) => {
    await page.mouse.move(...(await middle(rows(page).nth(0))));
    const actions = await box(slot(page, "actions"));
    await page.mouse.move(actions.x + actions.width / 2, actions.y + actions.height / 2, {
      steps: 20,
    });
    await page.clock.runFor(4 * REST_MS);
    await expect(chosen(page)).toHaveText("Films");
    await expect(slot(page, "name")).toHaveText("Films");
  });

  test("new results forget where the pointer was over the old ones", async ({ page }) => {
    const [x, y] = await middle(rows(page).nth(2));
    await page.mouse.move(x, y);
    await expect(chosen(page)).toHaveText("fil"); // the web search, under the pointer
    await page.keyboard.press("Escape");
    await page.keyboard.type("fil"); // Films is chosen again, the pointer still on the third row
    await expect(chosen(page)).toHaveText("Films");
    await page.mouse.move(x + 5, y); // a nudge rightwards, with no time to rest
    await expect(chosen(page)).toHaveText("fil");
  });
});

const LOCALE_DIR = new URL("../../internal/i18n/locales/", import.meta.url);
const LOCALES: Record<string, Record<string, string>> = Object.fromEntries(
  readdirSync(LOCALE_DIR)
    .filter((file) => file.endsWith(".json"))
    .map((file) => [
      file.replace(/\.json$/, ""),
      JSON.parse(readFileSync(new URL(file, LOCALE_DIR), "utf8")),
    ]),
);

test.describe("on a page with tabs", () => {
  test.beforeEach(async ({ page }) => {
    await page.goto(`http://127.0.0.1:${E2E.tabPages[3]}/`);
  });

  test("a tab shows its groups and its apps' icons, and Show switches to it", async ({ page }) => {
    await page.keyboard.type("one");
    const appActions = await box(slot(page, "actions"));
    await input(page).fill("media");
    await expect(chosen(page)).toHaveText("Media");
    await expect(slot(page, "description")).toHaveText("Apps");
    await expect(slot(page, "body").locator(".palette-icon")).toHaveCount(16);
    await expect(slot(page, "body").locator(".preview-more")).toHaveCount(0);
    expect(await box(slot(page, "actions"))).toEqual(appActions);
    const show = pane(page).getByRole("link", { name: "Show" });
    await expect(show).toHaveAttribute("href", /#tab-media$/);
    await show.click();
    await expect(palette(page)).toBeHidden();
    await expect(page).toHaveURL(/#tab-media$/);
  });

  test("an app names its tab and group", async ({ page }) => {
    await page.keyboard.type("one");
    await expect(slot(page, "place")).toHaveText("Home › Apps");
  });
});

// The pane shows from the two-column breakpoint (53.125em) and 34em of height, where it fits under
// the input whole.
for (const { width, height, shown } of [
  { width: 850, height: 544, shown: true },
  { width: 849, height: 544, shown: false },
  { width: 850, height: 543, shown: false },
  { width: 390, height: 800, shown: false },
]) {
  test(`at ${width} × ${height} px the pane is ${shown ? "shown" : "neither shown nor filled"}`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height });
    await page.goto("/");
    await page.keyboard.type("fil");
    await expect(chosen(page)).toHaveText("Films");
    if (shown) {
      await expect(pane(page)).toBeVisible();
      await expect(slot(page, "name")).toHaveText("Films");
      await expectWhole(page);
    } else {
      await expect(pane(page)).toBeHidden();
      await expect(slot(page, "name")).toBeEmpty();
    }
  });
}

test("a window widened past the breakpoint shows the pane for the chosen row", async ({ page }) => {
  await page.setViewportSize({ width: 800, height: 720 });
  await page.goto("/");
  await page.keyboard.type("fil");
  await expect(pane(page)).toBeHidden();
  await page.setViewportSize({ width: 1280, height: 720 });
  await expect(slot(page, "name")).toHaveText("Films");
});

// The figures and the statuses are the test's, written by widgets.ts and status.ts on the page's
// own clock (as in widgets.spec.ts).
test.describe("with the statuses and figures given by the test", () => {
  test.use({ serviceWorkers: "block" });

  test("a widget's placeholder, then its figures, as on its tile", async ({ page }) => {
    let release = () => {};
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    await page.route("**/api/widgets", async (route) => {
      await held;
      await route.continue().catch(() => {});
    });
    await page.goto("/");
    await page.keyboard.type("library");
    const widget = slot(page, "body").locator(".widget");
    await expect(widget).toHaveAttribute("aria-busy", "true");
    release(); // the figures arrive while the pane is open
    await expect(widget).toHaveAttribute("data-widget-state", "ok");
    await expect(widget.locator(".widget-figure")).toHaveText(
      await tile(page, "Library").locator(".widget-figure").allTextContents(),
    );
  });

  test("a widget without data says so, as on its tile", async ({ page }) => {
    await page.route("**/api/widgets", (route) => route.fulfill({ status: 500 }));
    await page.goto("/");
    await expect(tile(page, "Library").locator(".widget-message")).toHaveText("No data");
    await page.keyboard.type("library");
    await expect(slot(page, "body").locator(".widget-message")).toHaveText("No data");
  });

  // A copy taken when the row is chosen would keep saying "Up" beside a warning glyph that came
  // later, while its tile says the app needs attention.
  test("the status follows its tile when the warning comes after the status", async ({ page }) => {
    await page.clock.install();
    await serveStatuses(page, () => "up");
    let release = () => {};
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    await serveFigures(page, () => answerWith(true), held);
    await page.goto("/");
    await page.clock.runFor(FIRST_STATUS_MS);
    await page.keyboard.type("hyperv");
    await expectPaneLikeTile(page, "Hypervisor cluster", "Up", "up");

    release();
    await expectPaneLikeTile(page, "Hypervisor cluster", "Up, needs attention", "warning");
  });

  test("the status follows its tile when the status comes after the warning", async ({ page }) => {
    await page.clock.install();
    let state = "down";
    await serveStatuses(page, () => state);
    let warn = true;
    await serveFigures(page, () => answerWith(warn));
    await page.goto("/");
    await expect(tile(page, "Hypervisor cluster").locator(".widget-warn")).toHaveCount(1);
    await page.keyboard.type("hyperv");

    await page.clock.runFor(FIRST_STATUS_MS);
    await expectPaneLikeTile(page, "Hypervisor cluster", "Down", "down");
    state = "up";
    await page.clock.runFor(REFRESH_MS);
    await expectPaneLikeTile(page, "Hypervisor cluster", "Up, needs attention", "warning");
    warn = false;
    await page.clock.runFor(REFRESH_MS);
    await expectPaneLikeTile(page, "Hypervisor cluster", "Up", "up");
  });

  test("a widget tile without a status shows its warning words only while it warns", async ({
    page,
  }) => {
    await page.clock.install();
    let warn = true;
    await serveFigures(page, () => answerWith(warn));
    await page.goto("/");
    await expect(tile(page, "Archive").locator(".widget")).toHaveAttribute(
      "data-widget-state",
      "ok",
    );
    await page.keyboard.type("archive");
    await expect(slot(page, "status")).toHaveText("Needs attention");
    await expect(slot(page, "status").locator(".status-warn")).toBeVisible();
    warn = false;
    await page.clock.runFor(REFRESH_MS);
    await expect(slot(page, "status")).toBeEmpty();
  });
});

// Gallery (e2e/porch.yaml) is off the page: its widget reads the same Immich as Library, and its
// app is down.
test.describe("an app off the page", () => {
  test("shows its own figures and status, asked for only when the pane comes to it", async ({
    page,
    request,
  }) => {
    const asked: string[] = [];
    page.on("request", (r) => {
      const url = new URL(r.url());
      if (url.pathname === "/api/widgets") asked.push(url.search);
    });
    await page.goto("/");
    await expect(page.locator(".tile-name", { hasText: "Gallery" })).toHaveCount(0);
    await expect(tile(page, "Library").locator(".widget")).toHaveAttribute(
      "data-widget-state",
      "ok",
      { timeout: 10_000 },
    );
    const keyed = () => asked.filter((search) => search !== "");
    expect(keyed()).toEqual([]); // the page's own widgets alone

    await page.keyboard.type("gallery");
    await expect(slot(page, "name")).toHaveText("Gallery");
    const widget = slot(page, "body").locator(".widget");
    await expect(widget).toHaveAttribute("data-widget-state", "ok", { timeout: 10_000 });
    await expect(widget.locator(".widget-figure")).toHaveText(
      await tile(page, "Library").locator(".widget-figure").allTextContents(),
    );
    await expect(slot(page, "status")).toHaveText("Down");
    const key = await page.evaluate(
      () =>
        JSON.parse(document.getElementById("porch-boot")?.textContent ?? "{}").search.find(
          (item: { name: string }) => item.name === "Gallery",
        ).widgetKey,
    );
    const asks = keyed().length;
    expect(keyed()).toEqual(Array(asks).fill(`?key=${key}`));
    // A key that keeps Gallery chosen asks for nothing more.
    await page.keyboard.press("Backspace");
    await expect(chosen(page)).toHaveText("Gallery");
    await page.waitForTimeout(500);
    expect(keyed()).toHaveLength(asks);
    const html = await (await request.get("/")).text();
    expect(html).toContain('"name":"Gallery"');
    expect(html).not.toContain("3527");
  });

  test("holds its widget's labels until the figures come", async ({ page }) => {
    let release = () => {};
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    await page.route(/\/api\/widgets\?key=/, async (route) => {
      await held;
      await route.continue().catch(() => {});
    });
    await page.goto("/");
    await page.keyboard.type("gallery");
    const widget = slot(page, "body").locator(".widget");
    await expect(widget).toHaveAttribute("aria-busy", "true");
    await expect(widget.locator(".widget-label")).toHaveText(["photos", "videos", "disk"]);
    await expect(widget.locator(".widget-value")).toHaveText(["–", "–", "–%"]);
    const before = await slotBoxes(page);
    release();
    await expect(widget).toHaveAttribute("data-widget-state", "ok");
    expect(await slotBoxes(page)).toBe(before);
  });

  test("the cached page carries none of its figures", async ({ page }) => {
    await page.goto("/");
    await page.keyboard.type("gallery");
    await expect(slot(page, "body").locator(".widget-value").first()).toHaveText("3527", {
      timeout: 10_000,
    });
    await page.evaluate(() => navigator.serviceWorker.ready.then(() => undefined));
    await page.reload(); // the worker keeps the page the server answers now, with fresh figures
    const cached = await page.evaluate(async () => {
      const name = (await caches.keys()).find((key) => key.startsWith("porch-"));
      const page =
        name && (await (await caches.open(name)).match(new URL("/", location.href).href));
      return page ? page.text() : "";
    });
    expect(cached).toContain('"name":"Gallery"');
    expect(cached).not.toContain("3527");
  });
});

// The rest of a widget's menu, below its tile's figures (docs/development/decisions/widgets.md):
// Requests (e2e/porch.yaml) is on the page and shows pending, completed and issues; Wishlist is off
// the page, shows the defaults and reads an Overseerr, which has no completed count.
test.describe("the rest of a widget's menu", () => {
  test.use({ viewport: { width: 1280, height: 800 } });
  const menu = (page: Page) => slot(page, "menu");
  const rows = (page: Page) => menu(page).locator(".preview-menu-row");
  const menuAsks = (asked: string[]) => asked.filter((search) => search.endsWith("&menu=1"));

  for (const { what, query, name, labels, values } of [
    {
      what: "an app on the page",
      query: "requests",
      name: "Requests",
      labels: ["processing", "approved", "requests"],
      values: ["6", "6", "30"],
    },
    {
      what: "an app off the page, leaving out what its app can't answer,",
      query: "wishlist",
      name: "Wishlist",
      labels: ["approved", "requests"],
      values: ["6", "28"],
    },
  ]) {
    test(`${what} lists the rest, asked for only once the pane shows the app`, async ({ page }) => {
      const asked: string[] = [];
      page.on("request", (r) => {
        const url = new URL(r.url());
        if (url.pathname === "/api/widgets") asked.push(url.search);
      });
      await page.goto("/");
      await expect(page.locator(".widget[data-widget-state=ok]").first()).toBeVisible({
        timeout: 10_000,
      });
      expect(menuAsks(asked)).toEqual([]);

      await page.keyboard.type(query);
      await expect(slot(page, "name")).toHaveText(name);
      await expect(rows(page).locator("dt")).toHaveText(labels, { timeout: 10_000 });
      await expect(rows(page).locator(".preview-menu-value")).toHaveText(values);
      await expect(menu(page).locator(".preview-menu-title")).toBeVisible();
      await expect(menu(page).locator("dl")).toHaveAccessibleName("Other figures");
      const key = await page.evaluate(
        (name) =>
          JSON.parse(document.getElementById("porch-boot")?.textContent ?? "{}").search.find(
            (item: { name: string }) => item.name === name,
          ).widgetKey,
        name,
      );
      expect(new Set(menuAsks(asked))).toEqual(new Set([`?key=${key}&menu=1`]));
      // Its tile's figures stay the tile's own.
      await expect(slot(page, "body").locator(".widget-figure")).toHaveCount(3);
    });
  }

  // On the page's own clock, so the last ask is old enough to be made again.
  test("a closed palette asks for nothing when the window crosses a breakpoint", async ({
    page,
  }) => {
    const REST_MS = 150;
    const asked: string[] = [];
    page.on("request", (r) => {
      if (r.url().includes("/api/widgets?key=")) asked.push(r.url());
    });
    await page.clock.install();
    await page.goto("/");
    await page.keyboard.type("wishlist"); // off the page, with more figures
    await page.clock.runFor(REST_MS);
    await expect.poll(() => asked.length).toBeGreaterThan(0);
    await page.keyboard.press("Escape");
    await expect(palette(page)).toBeHidden();
    await page.clock.runFor(REFRESH_MS + 1_000);
    const before = asked.length;
    await page.setViewportSize({ width: 1280, height: 700 }); // below the menu's breakpoint
    await page.clock.runFor(4 * REST_MS);
    await page.waitForTimeout(500);
    expect(asked.slice(before)).toEqual([]);
  });

  test("an app without more figures leaves the room empty, so nothing moves", async ({ page }) => {
    await page.goto("/");
    await page.keyboard.type("requests");
    await expect(rows(page)).toHaveCount(3, { timeout: 10_000 });
    const withMenu = await slotBoxes(page);
    await input(page).fill("hyperv"); // Proxmox's figures are fixed
    await expect(slot(page, "name")).toHaveText("Hypervisor cluster");
    await expect(rows(page)).toHaveCount(0);
    await expect(menu(page).locator(".preview-menu-title")).toBeHidden();
    expect(await slotBoxes(page)).toBe(withMenu);
  });

  // Every locale's labels, each beside the widest figures the server writes, in the page's face
  // and in a wide fallback: a label wraps or is hyphenated, and never runs into its figure or
  // pushes it out of the row.
  for (const font of ["", "Verdana, 'DejaVu Sans', sans-serif"]) {
    test(`no label runs into its figure in any locale, in ${font || "the page's face"}`, async ({
      page,
    }) => {
      await page.goto("/");
      await page.keyboard.type("requests");
      await expect(rows(page)).toHaveCount(3, { timeout: 10_000 });
      await page.evaluate(() => document.fonts.ready.then(() => undefined));
      const problems: string[] = [];
      for (const [locale, forms] of Object.entries(LOCALES)) {
        const say = (key: string) => forms[key] ?? "";
        const labels = Object.entries(forms)
          .filter(([key]) => /^widget\.\w+\.\w+$/.test(key) && !key.endsWith("_warn"))
          .map(([, label]) => label.replace("{n}", "88"));
        const figures = [
          ["888", say("number.thousand")],
          ["-888", say("number.million") + say("currency.PLN")],
          ["-9999", say("unit.kcal")],
          ["888", say("size.mib") + say("rate.per_second")],
          ["999", say("age.days")],
        ];
        const found = await page.evaluate(
          ({ font, labels, figures, locale }) => {
            document.documentElement.lang = locale; // hyphenation follows the page's language
            const row = document.querySelector<HTMLElement>(".preview-menu-row");
            const label = row?.querySelector<HTMLElement>(".preview-menu-label");
            const value = row?.querySelector<HTMLElement>(".preview-menu-value");
            const unit = value?.querySelector(".widget-unit");
            if (!row || !label || !value?.firstChild || !unit) return ["no row"];
            row.style.fontFamily = font;
            const out: string[] = [];
            for (const text of labels) {
              for (const [figure, scale] of figures) {
                label.textContent = text;
                (value.firstChild as Text).data = figure ?? "";
                unit.textContent = scale ?? "";
                // The drawn text, not the boxes: a word too long for its column spills out of its box.
                const [l, v] = [label, value].map((el) => {
                  const range = document.createRange();
                  range.selectNodeContents(el);
                  return range.getBoundingClientRect();
                });
                if (
                  (l as DOMRect).right > (v as DOMRect).left ||
                  (v as DOMRect).right > row.getBoundingClientRect().right + 0.5
                ) {
                  out.push(`"${text}" beside "${figure}${scale}"`);
                }
              }
            }
            return out;
          },
          { font, labels, figures, locale },
        );
        problems.push(...found.map((p) => `${locale}: ${p}`));
      }
      expect(problems).toEqual([]);
    });
  }

  // On the page's own clock, paused, so the pane rests only when the test lets time pass.
  test("arrowing through apps asks for none of them, and nothing moves when the list comes", async ({
    page,
  }) => {
    const REST_MS = 150;
    const asked: string[] = [];
    let release = () => {};
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    await page.route(/\/api\/widgets\?key=.*&menu=1$/, async (route) => {
      asked.push(route.request().url());
      await held;
      await route.continue().catch(() => {});
    });
    await page.clock.install();
    await page.goto("/");
    await page.clock.pauseAt(Date.now() + 10_000);
    await page.keyboard.type("st"); // Requests and Wishlist among others
    const passed = new Set<string>();
    const boxes = new Set<string>();
    for (let i = 0; i < 6; i++) {
      passed.add((await chosen(page).textContent()) ?? "");
      boxes.add(await slotBoxes(page));
      await page.keyboard.press("ArrowDown");
    }
    expect([...passed]).toEqual(expect.arrayContaining(["Requests", "Wishlist"]));
    expect(asked).toEqual([]);
    await input(page).fill("requests");
    await page.clock.runFor(REST_MS);
    await expect.poll(() => asked.length).toBe(1);
    boxes.add(await slotBoxes(page));
    release();
    await expect(rows(page)).toHaveCount(3);
    boxes.add(await slotBoxes(page));
    expect([...boxes]).toHaveLength(1);
  });
});

// The rest of the menu shows from 44.25em of height, where the pane still fits with it under the
// input.
for (const { height, shown } of [
  { height: 708, shown: true },
  { height: 707, shown: false },
]) {
  test(`at 850 × ${height} px the rest of a widget's menu is ${shown ? "shown" : "neither shown nor asked for"}`, async ({
    page,
  }) => {
    const asked: string[] = [];
    page.on("request", (r) => {
      if (r.url().endsWith("&menu=1")) asked.push(r.url());
    });
    await page.setViewportSize({ width: 850, height });
    await page.goto("/");
    await page.keyboard.type("requests");
    await expect(pane(page)).toBeVisible();
    if (shown) {
      await expect(slot(page, "menu").locator(".preview-menu-row")).toHaveCount(3, {
        timeout: 10_000,
      });
      await expectWhole(page);
    } else {
      await expect(slot(page, "menu")).toBeHidden();
      await page.waitForTimeout(500);
      expect(asked).toEqual([]);
    }
  });
}

// A stand-in for a tile off the page is built in the client, apart from the page's template: the
// pane must show it as it shows the same tile on the page.
for (const { what, hidden, twin, status } of [
  { what: "a plain tile with a status", hidden: "Inbox", twin: "Mail", status: "Up" },
  {
    what: "a widget tile without a status, past its threshold",
    hidden: "Attic",
    twin: "Archive",
    status: "Needs attention",
  },
]) {
  test(`${what}, off the page, shows in the pane as on the page`, async ({ page }) => {
    await page.goto("/");
    await page.keyboard.type(twin.toLowerCase());
    await expect(chosen(page)).toHaveText(twin);
    await expect(slot(page, "status")).toHaveText(status, { timeout: 10_000 });
    const onPage = await paneShape(page);
    await input(page).fill(hidden.toLowerCase());
    await expect(chosen(page)).toHaveText(hidden);
    await expect(slot(page, "status")).toHaveText(status, { timeout: 10_000 });
    await expect.poll(() => paneShape(page)).toBe(onPage);
  });
}

/** The pane's status and body as a viewer meets them: elements, classes, attributes and text. */
async function paneShape(page: Page): Promise<string> {
  return pane(page).evaluate((el) => {
    const shape = (node: Element): string => {
      const attributes = [...node.attributes]
        .filter((a) => a.name !== "class")
        .map((a) => `${a.name}="${a.value}"`)
        .sort();
      const inside = [...node.childNodes]
        .map((c) => (c instanceof Element ? shape(c) : (c.textContent ?? "").trim()))
        .join("");
      return `<${node.localName} ${[...node.classList].sort().join(".")} ${attributes.join(" ")}>${inside}</>`;
    };
    const parts = [".preview-status", ".preview-body"].map((s) => el.querySelector(s));
    return [el.classList.contains("tile-warn"), ...parts.map((p) => (p ? shape(p) : ""))].join(
      "\n",
    );
  });
}

/** The pane's status says the tile's words, and shows the same glyph. */
async function expectPaneLikeTile(
  page: Page,
  name: string,
  words: string,
  glyph: "up" | "down" | "warning",
): Promise<void> {
  const tileStatus = tile(page, name).locator(".tile-status");
  const paneStatus = slot(page, "status").locator(".tile-status");
  await expect(tileStatus).toHaveAttribute("title", words);
  await expect(paneStatus).toHaveText(words);
  for (const status of [tileStatus, paneStatus]) {
    const warning = status.locator(".status-warn");
    const other = status.locator("svg:not(.status-warn)");
    if (glyph === "warning") {
      await expect(warning).toBeVisible();
      await expect(other).toBeHidden();
    } else {
      await expect(warning).toBeHidden();
      await expect(other.locator("use")).toHaveAttribute("href", `#status-${glyph}`);
    }
  }
}

async function serveStatuses(page: Page, state: () => string): Promise<void> {
  await page.route("**/api/status", async (route) => {
    const keys = await page
      .locator("[data-status-key]")
      .evaluateAll((els) => els.map((el) => (el as HTMLElement).dataset.statusKey ?? ""));
    await route.fulfill({ json: Object.fromEntries(keys.map((key) => [key, state()])) });
  });
}

async function serveFigures(page: Page, answer: () => Widget, held?: Promise<void>): Promise<void> {
  await page.route("**/api/widgets", async (route) => {
    await held;
    const keys = await page
      .locator("[data-widget-key]")
      .evaluateAll((els) => els.map((el) => (el as HTMLElement).dataset.widgetKey ?? ""));
    await route.fulfill({ json: Object.fromEntries(keys.map((key) => [key, answer()])) });
  });
}

function answerWith(warn: boolean): Widget {
  const figure = { value: "8", unit: "", label: "guests" };
  return {
    state: "ok",
    fields: [warn ? { ...figure, warn, warnText: "needs attention" } : figure],
  };
}

/** Where every slot and action of the pane is, as one string to compare. */
async function slotBoxes(page: Page): Promise<string> {
  return pane(page).evaluate((el) => {
    const parts = [el, ...el.querySelectorAll(":scope > *, .preview-action")].map((part) => {
      const r = part.getBoundingClientRect();
      // The pane grows below its actions with more results, so not its height.
      return part === el ? `${r.x},${r.y},${r.width}` : `${r.x},${r.y},${r.width},${r.height}`;
    });
    return parts.join(" ");
  });
}

/** The pane fits in the palette, and none of its slots is squeezed to make it fit. */
async function expectWhole(page: Page): Promise<void> {
  const [panel, preview] = [await box(palette(page)), await box(pane(page))];
  expect(preview.y + preview.height).toBeLessThanOrEqual(panel.y + panel.height);
  expect((await box(slot(page, "head"))).height).toBe(68); // its 4.25rem
}

async function box(
  locator: Locator,
): Promise<{ x: number; y: number; width: number; height: number }> {
  const b = await locator.boundingBox();
  if (!b) throw new Error("not on screen");
  return b;
}
