import { readdirSync, readFileSync } from "node:fs";
import type { APIRequestContext, Locator, Page } from "@playwright/test";
import type { WidgetField } from "../src/generated/api";
import { E2E } from "./ports";
import { expect, test } from "./test";

// Widgets (docs/design.md §7) against the fake apps (tools/fakeapps): "Library" reads a recorded
// Immich, "Archive" (admins only) one whose disk is past the threshold, "Backup" one that fails;
// "Requests" reads a Seerr with figures past their thresholds, chosen from its menu, for admins only
// (everyone else sees the tile without them). The server's store is shared by every test and both
// browsers: a test may find its figures fresh or older than the 30 s after which the server fetches
// them again.

const CONTROL = `http://127.0.0.1:${E2E.loginPage}/_control`;
// The widget tiles of porch.yaml an admin sees; everyone else sees all but Archive, and Requests as
// a plain tile.
const WIDGETS = 6;

test.beforeEach(async ({ request }) => as(request, "alice", ["admins"]));
test.afterEach(async ({ request }) => as(request, "alice", ["admins"]));

async function as(request: APIRequestContext, user: string, groups: string[]): Promise<void> {
  await request.post(`${CONTROL}/state`, {
    data: { logged_in: true, user, groups, denial: "redirect", delay_ms: 200, refused_paths: [] },
  });
}

// The windows the sweeps cover, from a small phone to a wide screen, and the step at which they
// look for a change of layout (layoutBands).
const NARROWEST = 320;
const WIDEST = 1920;
const STEP = 8;

type Forms = Record<string, string>;
type Figure = Omit<WidgetField, "label">;

// Every locale the server has, read from its files, so a new one is checked with no change here.
const LOCALE_DIR = new URL("../../internal/i18n/locales/", import.meta.url);
const LOCALES: Record<string, Forms> = Object.fromEntries(
  readdirSync(LOCALE_DIR)
    .filter((file) => file.endsWith(".json"))
    .map((file) => [
      file.replace(/\.json$/, ""),
      JSON.parse(readFileSync(new URL(file, LOCALE_DIR), "utf8")),
    ]),
);

/**
 * The longest figures the server writes (docs/design.md §7), three per widget, in a locale's forms:
 * a count in full below 10 000, a compact one with at most three digits and its scale, a
 * percentage with at most three digits, milliseconds with up to four, a count with its total, an
 * age in minutes, hours or days, a size with at most three digits and its binary symbol.
 */
function longestFigures(forms: Forms): Figure[][] {
  const say = (key: string) => forms[key] ?? "";
  const tenths = `8${say("number.decimal")}8`;
  const count = (value: string, unit = ""): Figure => ({ value, unit });
  const percent = (value: string): Figure => ({ value, unit: "%", bar: 1 });
  const ms = (value: string): Figure => ({ value, unit: "ms" });
  const age = (value: string, unit: string): Figure => ({ value, unit: say(unit) });
  const size = (value: string, unit: string): Figure => ({ value, unit: say(unit) });
  return [
    [count("888", say("number.thousand")), count("888", say("number.million")), percent("100")],
    [count("888", say("number.billion")), percent(tenths), ms("888")],
    [count("8888"), percent("100"), ms(tenths)],
    [count("128", "/128"), percent("100"), percent("100")],
    [count(tenths, say("number.million")), count("888", say("number.thousand")), ms("8888")],
    [age("999", "age.days"), age("47", "age.hours"), age("59", "age.minutes")],
    [size("888", "size.mib"), size(tenths, "size.gib"), size("888", "size.kib")],
  ];
}

/**
 * A locale's widget labels as the server writes them, a period's {n} as two digits. The words read
 * aloud past a threshold ("widget.immich.disk_warn") are never drawn, so they are left out.
 */
function widgetLabels(forms: Forms): string[] {
  return Object.entries(forms)
    .filter(([key]) => /^widget\.\w+\.\w+$/.test(key) && !key.endsWith("_warn"))
    .map(([, label]) => label.replace("{n}", "88"));
}

const tile = (page: Page, name: string) =>
  page.locator(".bento > li").filter({ has: page.locator(".tile-name", { hasText: name }) });

test("a widget's figures appear after load, and the page itself never carries them", async ({
  page,
  request,
}) => {
  await page.goto("/");
  const library = tile(page, "Library");
  await expect(library.locator(".widget-value").first()).toHaveText("3527", { timeout: 5000 });
  await expect(library.locator(".widget-label")).toHaveText(["photos", "videos", "disk"]);

  const html = await (await request.get("/")).text();
  expect(html).not.toContain(">3527<");
  expect(html).toContain('data-widget-state="pending"');
  expect(html).toContain(">photos<");
});

test("a cached page carries no figures", async ({ context }) => {
  const first = await context.newPage();
  await first.goto("/");
  await first.evaluate(() => navigator.serviceWorker.ready.then(() => undefined));
  await expect(tile(first, "Library").locator(".widget-value").first()).toHaveText("3527", {
    timeout: 5000,
  });
  const cached = await first.evaluate(async () => {
    const name = (await caches.keys()).find((key) => key.startsWith("porch-"));
    const page = name && (await (await caches.open(name)).match(new URL("/", location.href).href));
    return page ? page.text() : "";
  });
  expect(cached).toContain(">photos<");
  expect(cached).not.toContain("3527");
});

test("offline, the widgets say so at once", async ({ context }) => {
  const first = await context.newPage();
  await first.goto("/");
  await first.evaluate(() => navigator.serviceWorker.ready.then(() => undefined));
  await context.setOffline(true);
  try {
    const tab = await context.newPage();
    await tab.goto("/");
    // Far sooner than the 10 s after which an unanswered request means "no data".
    await expect(tab.locator(".widget-message")).toHaveText(Array(WIDGETS).fill("Offline"), {
      timeout: 1000,
    });
  } finally {
    await context.setOffline(false);
  }
});

// page.route does not reliably hold a request in WebKit once the Service Worker controls the
// page, so these tests run without one; what a cached page holds is tested above.
test.describe("with the answer held back", () => {
  test.use({ serviceWorkers: "block" });

  test("until the answer comes, every widget is a placeholder, quiet for screen readers", async ({
    page,
  }) => {
    const release = await holdWidgets(page);
    await page.goto("/");
    const widgets = page.locator(".widget");
    await expect(widgets).toHaveCount(WIDGETS);
    for (const widget of await widgets.all()) {
      await expect(widget).toHaveAttribute("data-widget-state", "pending");
      await expect(widget).toHaveAttribute("aria-busy", "true");
    }
    // As seen: the unit ("%") waits for its figure.
    await expect(tile(page, "Library").locator(".widget-value")).toHaveText(["–", "–", "–"], {
      useInnerText: true,
    });
    // The dashes are not read out as part of the tile's name.
    await expect(tile(page, "Library").locator("a")).toHaveAccessibleName("Library");
    release("continue");
    await expect(tile(page, "Library").locator(".widget-value").first()).toHaveText("3527", {
      timeout: 5000,
    });
  });

  test("after a pending answer, the page asks once more 2 s later and shows the figures", async ({
    page,
    request,
  }) => {
    await warmStore(request); // so the second answer has every widget's figures
    const html = await (await request.get("/")).text();
    const keys = [...html.matchAll(/data-widget-key="([^"]+)"/g)].map((m) => m[1]);
    expect(keys).toHaveLength(WIDGETS);
    const asked: number[] = [];
    await page.route("**/api/widgets", async (route) => {
      asked.push(Date.now());
      if (asked.length > 1) return route.continue();
      await route.fulfill({
        json: Object.fromEntries(keys.map((key) => [key, { state: "pending" }])),
        headers: { "Cache-Control": "no-store" },
      });
    });
    await page.goto("/");
    await expect(tile(page, "Library").locator(".widget-value").first()).toHaveText("3527", {
      timeout: 5000,
    });
    await expect(page.locator(".widget[data-widget-state='pending']")).toHaveCount(0);
    const [first, second] = asked;
    expect(asked).toHaveLength(2);
    expect((second ?? 0) - (first ?? 0)).toBeGreaterThanOrEqual(2000);
  });

  test("an answer that never comes ends as no data after 10 s", async ({ page }) => {
    await page.clock.install();
    await holdWidgets(page);
    await page.goto("/");
    await expect(page.locator(".widget[data-widget-state='pending']")).toHaveCount(WIDGETS);
    await page.clock.runFor(10_000);
    await expect(page.locator(".widget-message")).toHaveText(Array(WIDGETS).fill("No data"));
  });

  for (const outcome of ["figures", "offline"] as const) {
    const what = outcome === "figures" ? "the figures arrive" : "the widgets say offline";
    test(`nothing moves when ${what}, at any width`, async ({ page, request }) => {
      await warmStore(request); // so AdGuard's label in the page already names its period
      // The page's clock stands still, so the sweep can outlast the 10 s after which the
      // placeholder would give way to "No data".
      await page.clock.install();
      const release = await holdWidgets(page);
      await page.goto("/");
      await page.clock.pauseAt(Date.now() + 1000);
      await page.evaluate(() => document.fonts.ready.then(() => undefined));
      const widths = await layoutBands(page);
      const before = await tileBoxesAt(page, widths);
      await expect(page.locator(".widget[data-widget-state='pending']")).toHaveCount(WIDGETS);

      release(outcome === "figures" ? "continue" : "abort");
      await expect(page.locator(".widget[data-widget-state='pending']")).toHaveCount(0, {
        timeout: 5000,
      });
      // Figures, "No data" (Backup) and "Offline" each keep the placeholder's room.
      const settled = outcome === "figures" ? ["ok", "unavailable"] : ["offline"];
      for (const state of await page
        .locator(".widget")
        .evaluateAll((els) => els.map((el) => (el as HTMLElement).dataset.widgetState))) {
        expect(settled).toContain(state);
      }
      const after = await tileBoxesAt(page, widths);
      const moved = widths.filter(
        (w) => JSON.stringify(after.get(w)) !== JSON.stringify(before.get(w)),
      );
      expect(moved, "widths at which a tile moved").toEqual([]);
    });
  }

  test("the placeholder pulses, and is a calm dash for those who reduce motion", async ({
    page,
  }) => {
    await holdWidgets(page);
    await page.goto("/");
    const value = tile(page, "Library").locator(".widget-value").first();
    await expect(value).toHaveCSS("animation-name", "widget-loading");

    await page.emulateMedia({ reducedMotion: "reduce" });
    await expect(value).toHaveCSS("animation-name", "none");
    await expect(value).toHaveText("–");
    await expect(value).not.toHaveCSS("color", "rgba(0, 0, 0, 0)");
  });
});

// The test answers /api/widgets itself, so the Service Worker is kept out as above.
test.describe("with the figures given by the test", () => {
  test.use({ serviceWorkers: "block" });

  // Regression test for #116: every figure in its column, at every width. The answer holds the
  // longest figures the server writes (docs/design.md §7) in each locale's forms; the scales come
  // from the locale files.
  // Regression test for #192: every label in its column too, and above a phone a widget's figures
  // in one row. Each figure's label is the locale's widest, as any recipe's label can be in any
  // column.
  // Regression test for #200: figures crossing their thresholds leave every tile's size as it was.
  for (const [name, forms] of Object.entries(LOCALES)) {
    test(`no figure or label runs into another or out of its tile, at any width, in ${name}`, async ({
      page,
    }) => {
      const figures = longestFigures(forms);
      await page.route("**/api/widgets", async (route) => {
        // The page asks once it is drawn, so its widgets can be read and the labels measured.
        const keys = await page
          .locator("[data-widget-key]")
          .evaluateAll((els) => els.map((el) => (el as HTMLElement).dataset.widgetKey ?? ""));
        const label = await page.evaluate(widestLabel, widgetLabels(forms));
        await route.fulfill({
          json: Object.fromEntries(
            keys.map((key, i) => [
              key,
              {
                state: "ok",
                fields: (figures[i % figures.length] ?? []).map((f) => ({ ...f, label })),
              },
            ]),
          ),
          headers: { "Cache-Control": "no-store" },
        });
      });
      await page.goto("/");
      await expect(page.locator(".widget:not([data-widget-state='ok'])")).toHaveCount(0);
      await page.evaluate(() => document.fonts.ready.then(() => undefined));
      expect(await page.evaluate(drawnInDisplayFace), "figures drawn in Space Grotesk").toBe(true);

      const problems: string[] = [];
      for (const width of await layoutBands(page)) {
        await page.setViewportSize({ width, height: 900 });
        problems.push(...(await figureProblems(page)).map((p) => `${width} px: ${p}`));
        if (await thresholdResizesTiles(page)) {
          problems.push(`${width} px: a tile changes size when its figures cross their thresholds`);
        }
      }
      expect(problems).toEqual([]);
    });
  }

  // Regression test for #230: the room kept for the "▲" never wraps a label that fits its column
  // without it, and a "▲" shown after a label that fills its column stays clear of the next figure.
  // Each widget label of the locale is drawn in turn, at every band edge (layoutBands).
  for (const [name, forms] of Object.entries(LOCALES)) {
    test(`a label that fits without the marker stays on one line, at any width, in ${name}`, async ({
      page,
    }) => {
      const labels = widgetLabels(forms);
      await page.route("**/api/widgets", async (route) => {
        const keys = await page
          .locator("[data-widget-key]")
          .evaluateAll((els) => els.map((el) => (el as HTMLElement).dataset.widgetKey ?? ""));
        await route.fulfill({
          json: Object.fromEntries(
            keys.map((key, i) => [
              key,
              {
                state: "ok",
                fields: [0, 1, 2].map((n) => ({
                  value: "8",
                  unit: "",
                  label: labels[(i * 3 + n) % labels.length],
                })),
              },
            ]),
          ),
          headers: { "Cache-Control": "no-store" },
        });
      });
      await page.goto("/");
      await expect(page.locator(".widget:not([data-widget-state='ok'])")).toHaveCount(0);
      await page.evaluate(() => document.fonts.ready.then(() => undefined));

      const problems: string[] = [];
      for (const width of await layoutBands(page)) {
        await page.setViewportSize({ width, height: 900 });
        problems.push(...(await markerProblems(page)).map((p) => `${width} px: ${p}`));
      }
      expect(problems).toEqual([]);
    });
  }
});

// Every word a status label holds, in every locale: "Checking" until the first check, then "Up" or
// "Down". Read from the locale files, so a new locale's words are checked too.
const STATUS_WORDS = Object.entries(LOCALES).flatMap(([locale, forms]) =>
  ["unknown", "up", "down"].map((state) => ({
    locale,
    state,
    word: forms[`status.${state}`] ?? "",
  })),
);

// Regression test for #133 and #137: every status label is only its glyph, clear of its tile's
// name, at every band edge, with each word the label holds in each locale, on every kind of
// monitored tile: a plain one, one alone in its row on a phone, a widget tile. The words are
// written as status.ts writes them.
test.describe("with the status words given by the test", () => {
  test.use({ serviceWorkers: "block" });

  test("every status label is only its glyph, clear of the name, at any width, in any locale", async ({
    page,
  }) => {
    await page.goto("/");
    await page.evaluate(() => document.fonts.ready.then(() => undefined));
    const problems: string[] = [];
    const kinds = new Set<string>();
    for (const width of await layoutBands(page)) {
      await page.setViewportSize({ width, height: 900 });
      for (const kind of await monitoredKinds(page)) kinds.add(kind);
      for (const { locale, state, word } of STATUS_WORDS) {
        await showStatus(page, state, word);
        problems.push(
          ...(await labelProblems(page)).map((p) => `${width} px, ${locale} "${word}": ${p}`),
        );
      }
    }
    expect(problems).toEqual([]);
    expect([...kinds].sort()).toEqual(["alone on a phone", "plain", "widget"]);
  });
});

// The words are only out of sight, not gone: a screen reader still hears them first, and the
// label's tooltip shows them (docs/design.md §4.8), on a plain tile, a lone tile and a widget tile.
test("a status label's words stay in its link's accessible name and its tooltip", async ({
  page,
}) => {
  await page.goto("/");
  for (const name of ["Notes and journal", "Mail", "Hypervisor cluster"]) {
    const link = page.getByRole("link", { name: new RegExp(`^Up ${name}`) });
    await expect(link).toBeVisible({ timeout: 10_000 });
    await expect(link.locator(".tile-status")).toHaveAttribute("title", "Up");
  }
});

test("a value past its threshold is marked, with words for screen readers", async ({ page }) => {
  await page.goto("/");
  const disk = tile(page, "Archive").locator(".widget-figure").nth(2);
  await expect(disk).toHaveClass(/widget-warn/, { timeout: 5000 });
  await expect(disk.locator(".widget-value")).toHaveText("96%");
  await expect(disk.locator(".visually-hidden")).toHaveText("almost full");
  // The ▲ by the label shows only past the threshold; it keeps its room either way (#200).
  const marker = (figure: Locator) =>
    figure.locator(".widget-label").evaluate((el) => getComputedStyle(el, "::after").visibility);
  expect(await marker(disk)).toBe("visible");
  expect(await marker(tile(page, "Archive").locator(".widget-figure").nth(1))).toBe("hidden");
});

test("a widget whose app fails says it has no data, quietly", async ({ page }) => {
  await page.goto("/");
  const backup = tile(page, "Backup");
  await expect(backup.locator(".widget-message")).toHaveText("No data", { timeout: 5000 });
  // Out of sight, not out of the layout: the tile keeps its height.
  await expect(backup.locator(".widget-figures")).toHaveCSS("visibility", "hidden");
});

test("Proxmox shows guests running of all, CPU and memory", async ({ page }) => {
  await page.goto("/");
  const pve = tile(page, "Hypervisor");
  await expect(pve.locator(".widget-value").first()).toHaveText("9/10", { timeout: 5000 });
  await expect(pve.locator(".widget-label")).toHaveText(["guests", "CPU", "memory"]);
  await expect(pve.locator(".widget-value").nth(1)).toHaveText("10%");
  await expect(pve.locator(".widget-value").nth(2)).toHaveText("66%");
});

test("AdGuard shows queries over its period, the blocked share and the average time", async ({
  page,
}) => {
  await page.goto("/");
  const dns = tile(page, "AdGuard");
  await expect(dns.locator(".widget-value")).toHaveText(["284K", "2.4%", "4.4ms"], {
    timeout: 5000,
  });
  await expect(dns.locator(".widget-label")).toHaveText(["queries, 24 h", "blocked", "avg time"]);
});

test("Seerr shows the figures chosen from its menu, in their order, amber past 0", async ({
  page,
}) => {
  await page.goto("/");
  const requests = tile(page, "Requests");
  await expect(requests.locator(".widget-value")).toHaveText(["2", "21", "1"], { timeout: 5000 });
  await expect(requests.locator(".widget-label")).toHaveText(["pending", "completed", "issues"]);
  const figures = requests.locator(".widget-figure");
  for (const amber of [0, 2]) {
    await expect(figures.nth(amber)).toHaveClass(/widget-warn/);
    await expect(figures.nth(amber).locator(".visually-hidden")).toHaveText("needs attention");
  }
  await expect(figures.nth(1)).not.toHaveClass(/widget-warn/);
});

test("a widget of another audience is in neither the page nor /api/widgets", async ({
  page,
  request,
}) => {
  const adminCount = Object.keys(await (await request.get("/api/widgets")).json()).length;
  await as(request, "bob", ["users"]);
  await page.goto("/");
  await expect(tile(page, "Archive")).toHaveCount(0);
  const bobs = Object.keys(await (await request.get("/api/widgets")).json()).length;
  expect([adminCount, bobs]).toEqual([WIDGETS, WIDGETS - 2]);
});

test("a viewer outside a widget's audiences gets its tile without the widget", async ({
  page,
  request,
}) => {
  await page.goto("/");
  const requests = tile(page, "Requests");
  await expect(requests.locator(".widget-value")).toHaveText(["2", "21", "1"], { timeout: 5000 });
  const key = (await requests.locator("[data-widget-key]").getAttribute("data-widget-key")) ?? "";
  expect(key).not.toBe("");
  expect(Object.keys(await (await request.get("/api/widgets")).json())).toContain(key);

  await as(request, "bob", ["users"]);
  await page.goto("/");
  const plain = tile(page, "Requests");
  await expect(plain).toBeVisible();
  await expect(plain.locator(".widget")).toHaveCount(0);
  await expect(plain.locator(".tile")).not.toHaveClass(/tile-widget/);
  expect(await (await request.get("/")).text()).not.toContain(key);
  expect(Object.keys(await (await request.get("/api/widgets")).json())).not.toContain(key);
});

// Where two columns are too narrow for a widget's three figures (a phone, and up to the span
// breakpoint in page.css), widget tiles take the whole row, and so does Notes, left alone between
// two of them; Tasks and Mail pair up. Wider, every tile is one column again.
const ACROSS = { Library: 1, Notes: 1, Archive: 1, Backup: 1, Tasks: 0.5, Mail: 0.5 };
const PAIRED = { Library: 0.5, Notes: 0.5, Archive: 0.5, Backup: 0.5, Tasks: 0.5, Mail: 0.5 };
for (const { width, where, shares } of [
  { width: 390, where: "on a phone", shares: ACROSS },
  { width: 680, where: "in two columns too narrow for three figures", shares: ACROSS },
  { width: 730, where: "in two columns wide enough", shares: PAIRED },
]) {
  test(`${where} (${width} px), tiles take their share of the row, in config order`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height: 844 });
    await page.goto("/");
    const names = Object.keys(shares);
    const boxes = await Promise.all(names.map((n) => box(page, n)));
    const [, , , , tasks, mail] = boxes as [Box, Box, Box, Box, Box, Box];
    const row = await tile(page, "Library").evaluate(
      (li) => (li.parentElement as Element).getBoundingClientRect().width,
    );
    const taken = Object.fromEntries(
      names.map((n, i) => [n, Math.round(((boxes[i]?.width ?? 0) / row) * 2) / 2]),
    );
    expect(taken).toEqual(shares);
    const tops = boxes.slice(0, 5).map((b) => b.y);
    expect(tops).toEqual([...tops].sort((a, b) => a - b));
    expect(tasks.y).toBe(mail.y);
    expect(tasks.x).toBeLessThan(mail.x);
  });
}

type Box = { x: number; y: number; width: number; height: number };

async function box(page: Page, name: string): Promise<Box> {
  const b = await tile(page, name).boundingBox();
  if (!b) throw new Error(`${name} is not on the page`);
  return b;
}

/**
 * Holds the page's requests for /api/widgets until the returned function lets them through or
 * fails them as a lost connection would; later requests then pass at once (or fail).
 */
async function holdWidgets(page: Page): Promise<(how: "continue" | "abort") => void> {
  let release: (how: "continue" | "abort") => void = () => {};
  const released = new Promise<"continue" | "abort">((resolve) => {
    release = resolve;
  });
  await page.route("**/api/widgets", async (route) => {
    const how = await released;
    // The page may have given up on the request meanwhile (its 10 s timeout).
    await (how === "continue" ? route.continue() : route.abort("internetdisconnected")).catch(
      () => {},
    );
  });
  return release;
}

/** Asks /api/widgets until the server has fresh figures (or no data) for every widget. */
async function warmStore(request: APIRequestContext): Promise<void> {
  await expect
    .poll(
      async () => {
        const widgets = (await (await request.get("/api/widgets")).json()) as Record<
          string,
          { state: string }
        >;
        return Object.values(widgets).some((w) => w.state === "pending");
      },
      { timeout: 10_000 },
    )
    .toBe(false);
}

/**
 * Whether the figures are drawn in the display face, the first of their font stack, which the
 * columns are sized for (a fallback differs per system: DejaVu Sans on Linux is far wider): a value
 * is not as wide as a copy of it drawn in the rest of the stack, which is what a fallback would
 * draw. document.fonts.check would not tell: it is true while a fallback is drawn.
 */
function drawnInDisplayFace(): boolean {
  const value = document.querySelector(".widget-value") as HTMLElement;
  const fallback = value.cloneNode(true) as HTMLElement;
  fallback.style.fontFamily = getComputedStyle(value).fontFamily.split(",").slice(1).join(",");
  value.after(fallback);
  const textWidth = (el: HTMLElement) => {
    const range = document.createRange();
    range.selectNodeContents(el);
    return range.getBoundingClientRect().width;
  };
  const differs = textWidth(fallback) !== textWidth(value);
  fallback.remove();
  return differs;
}

/**
 * Of the labels, the one with the widest unbreakable piece as drawn on the page: a label wraps only
 * where a line can break (at a space, or after a hyphen or a slash, which stays on the line), so
 * its widest piece is the least room it needs. Measured once the face has every letter (Polish
 * ones come in a file of their own).
 */
async function widestLabel(labels: string[]): Promise<string> {
  const label = document.querySelector(".widget-label") as HTMLElement;
  const probe = label.cloneNode() as HTMLElement;
  probe.style.position = "absolute";
  probe.style.whiteSpace = "nowrap";
  label.after(probe);
  // Drawing every letter once starts the loads that document.fonts.ready then waits for.
  probe.textContent = labels.join(" ");
  probe.getBoundingClientRect();
  await document.fonts.ready;
  const widestWord = (text: string) =>
    Math.max(
      ...text.split(/\s|(?<=[-/])/).map((word) => {
        probe.textContent = word;
        return probe.getBoundingClientRect().width;
      }),
    );
  const widths = labels.map(widestWord);
  probe.remove();
  return labels[widths.indexOf(Math.max(...widths))] ?? "";
}

/**
 * The widths at which to check the page: the first and the last of each band with one layout of
 * the widget tiles (tiles to a row, whether a widget tile takes the whole row, its rows of figures,
 * their size), and the narrowest and widest windows. The bands are found on the page, not listed
 * here, since the layout's breakpoints come from its padding and gaps and would drift when the CSS
 * changes: the layout is read every STEP px and, where it changed, at halved distances down to the
 * exact width. Within a band a tile only widens with the window, so its figures change rows only
 * one way and no band hides between two reads, and a band's first width is the tightest for them.
 */
async function layoutBands(page: Page): Promise<number[]> {
  const widths = new Set([NARROWEST, WIDEST]);
  let width = NARROWEST;
  let layout = await layoutAt(page, width);
  while (width < WIDEST) {
    const next = Math.min(width + STEP, WIDEST);
    if ((await layoutAt(page, next)) === layout) {
      width = next;
      continue;
    }
    let [last, first] = [width, next]; // the last width of this layout, the first of the next
    while (first - last > 1) {
      const middle = Math.floor((last + first) / 2);
      if ((await layoutAt(page, middle)) === layout) last = middle;
      else first = middle;
    }
    widths.add(last).add(first);
    width = first;
    layout = await layoutAt(page, width);
  }
  return [...widths].sort((a, b) => a - b);
}

/**
 * How the widget tiles are laid out at a width: tiles to a row, whether the tile takes the whole
 * row, then on how many rows its figures are and their size.
 */
async function layoutAt(page: Page, width: number): Promise<string> {
  await page.setViewportSize({ width, height: 900 });
  return page.evaluate(() =>
    [...document.querySelectorAll(".widget")]
      .map((widget) => {
        const bento = widget.closest(".bento") as Element;
        const slot = widget.closest(".bento > li") as Element;
        const tops = [...widget.querySelectorAll(".widget-figure")].map((figure) =>
          Math.round(figure.getBoundingClientRect().top),
        );
        return [
          getComputedStyle(bento).gridTemplateColumns.split(" ").length,
          getComputedStyle(slot).gridColumnStart,
          new Set(tops).size,
          getComputedStyle(widget.querySelector(".widget-value") as Element).fontSize,
        ].join(" ");
      })
      .join(", "),
  );
}

/** Where every tile is at each of the widths, the page resized to each in turn. */
async function tileBoxesAt(page: Page, widths: number[]): Promise<Map<number, Box[]>> {
  const boxes = new Map<number, Box[]>();
  for (const width of widths) {
    await page.setViewportSize({ width, height: 900 });
    boxes.set(width, await tileBoxes(page));
  }
  return boxes;
}

/**
 * What is wrong with the figures as drawn: a value whose text runs past its column (into the next
 * figure or out of the tile) or is cut short, a label whose drawn text runs past its column,
 * figures whose columns overlap, a column outside the tile's content box, and above a phone a
 * widget whose figures do not share one row. Half a pixel is allowed for rounding.
 */
async function figureProblems(page: Page): Promise<string[]> {
  return page.locator(".widget").evaluateAll((widgets) => {
    const problems: string[] = [];
    // The phone layout is a product concept (docs/design.md §7), and its 40em the one breakpoint
    // this spec names; the others it finds on the page (layoutBands).
    const phone = matchMedia("(max-width: 40em)").matches;
    for (const widget of widgets) {
      const tile = widget.closest(".tile") as HTMLElement;
      const style = getComputedStyle(tile);
      const t = tile.getBoundingClientRect();
      const left = t.left + parseFloat(style.borderLeftWidth) + parseFloat(style.paddingLeft);
      const right = t.right - parseFloat(style.borderRightWidth) - parseFloat(style.paddingRight);
      const figures = [...widget.querySelectorAll<HTMLElement>(".widget-figure")];
      const boxes = figures.map((f) => f.getBoundingClientRect());
      const rows = new Set(boxes.map((b) => Math.round(b.top))).size;
      if (!phone && rows > 1) {
        problems.push(
          `${tile.querySelector(".tile-name")?.textContent} has figures on ${rows} rows`,
        );
      }
      figures.forEach((figure, i) => {
        const box = boxes[i] as DOMRect;
        // The value fills its column, so a text wider than the value runs past the column (cut
        // short by the guard, or drawn over the next figure without it).
        const value = figure.querySelector(".widget-value") as HTMLElement;
        const what = `${tile.querySelector(".tile-name")?.textContent} "${value.textContent}"`;
        const over = value.scrollWidth - value.clientWidth;
        if (over > 0) problems.push(`${what} needs ${over} px more than its column`);
        // A label may wrap between words; what is drawn of it stays in the column.
        const label = figure.querySelector(".widget-label") as HTMLElement;
        const text = document.createRange();
        text.selectNodeContents(label);
        const drawn = text.getBoundingClientRect();
        const past = Math.max(box.left - drawn.left, drawn.right - box.right);
        if (past > 0.5) {
          problems.push(
            `${what}: "${label.textContent}" runs ${past.toFixed(1)} px past its column`,
          );
        }
        if (box.left < left - 0.5 || box.right > right + 0.5) {
          problems.push(`${what} leaves the tile`);
        }
        for (const [j, other] of boxes.entries()) {
          if (j <= i) continue;
          const apart =
            box.right <= other.left ||
            other.right <= box.left ||
            box.bottom <= other.top ||
            other.bottom <= box.top;
          if (!apart) problems.push(`${what} overlaps figure ${j + 1}`);
        }
      });
    }
    return problems;
  });
}

/**
 * What the room kept for the "▲" does wrong to the labels as drawn now: a label taller than it is
 * without the marker (the marker wrapped), or one whose marker, shown after the last line of its
 * text, would reach the figure beside it (the marker hangs out of a label that fills its column,
 * into the gap). A pixel is allowed for the latter: the glyph's own blank edge is wider than the
 * half pixel the sweeps allow elsewhere.
 */
async function markerProblems(page: Page): Promise<string[]> {
  return page.locator(".widget-figures").evaluateAll((rows) => {
    const problems: string[] = [];
    const labels = [...document.querySelectorAll<HTMLElement>(".widget-label")];
    const heights = () => labels.map((label) => label.getBoundingClientRect().height);
    const withMarker = heights();
    const hide = document.createElement("style");
    hide.textContent = ".widget-label::after { display: none }";
    document.head.append(hide);
    const without = heights();
    hide.remove();
    withMarker.forEach((h, i) => {
      if (h > (without[i] ?? 0) + 0.5)
        problems.push(`label ${i} wraps for its ▲ (${h} px, ${without[i]} without)`);
    });
    for (const row of rows) {
      const figures = [...row.querySelectorAll<HTMLElement>(".widget-figure")];
      figures.forEach((figure, i) => {
        const next = figures[i + 1]?.getBoundingClientRect();
        const label = figure.querySelector(".widget-label") as HTMLElement;
        const probe = document.createElement("span");
        // Drawn as the marker is, whose box is of no width: only its text has one.
        const marker = getComputedStyle(label, "::after");
        probe.style.font = marker.font;
        probe.style.whiteSpace = "pre";
        probe.textContent = " ▲";
        label.append(probe);
        const markerWidth = probe.getBoundingClientRect().width;
        probe.remove();
        const text = document.createRange();
        text.selectNodeContents(label);
        const line = [...text.getClientRects()].at(-1);
        const here = figure.getBoundingClientRect();
        const sameRow = next && Math.abs(next.top - here.top) < 1;
        if (line && next && sameRow && line.right + markerWidth > next.left + 1) {
          const by = (line.right + markerWidth - next.left).toFixed(1);
          problems.push(`label ${i} of a row: its ▲ reaches the next figure by ${by} px`);
        }
      });
    }
    return problems;
  });
}

/**
 * Whether a tile changes size when every figure crosses its threshold, marked as widgets.ts marks
 * it (widget-warn), and back.
 */
async function thresholdResizesTiles(page: Page): Promise<boolean> {
  const figures = page.locator(".widget-figure");
  const before = await tileBoxes(page);
  await figures.evaluateAll((els) => {
    for (const el of els) el.classList.add("widget-warn");
  });
  const after = await tileBoxes(page);
  await figures.evaluateAll((els) => {
    for (const el of els) el.classList.remove("widget-warn");
  });
  return JSON.stringify(after) !== JSON.stringify(before);
}

/** Writes a state and its word on every status label, as status.ts does. */
async function showStatus(page: Page, state: string, word: string): Promise<void> {
  await page.locator("[data-status-key]").evaluateAll(
    (labels, [state, word]) => {
      for (const label of labels as HTMLElement[]) {
        label.dataset.status = state;
        const text = label.querySelector(".tile-status-text");
        if (text) text.textContent = word;
      }
    },
    [state, word] as const,
  );
}

/** The kinds of monitored tile on the page as laid out now. */
async function monitoredKinds(page: Page): Promise<string[]> {
  return page.locator(".tile:has(.tile-status)").evaluateAll((tiles) =>
    tiles.map((tile) => {
      if (tile.classList.contains("tile-widget")) return "widget";
      const wide = getComputedStyle(tile).display === "grid"; // a lone tile on a phone
      return wide ? "alone on a phone" : "plain";
    }),
  );
}

/**
 * What is wrong around the status labels of monitored tiles: a label wider than its glyph (its
 * words on show), a label over its tile's name (the name's drawn text, cut at its box), a name left
 * under 2.5rem wide (only "..."), a label out of its tile.
 */
async function labelProblems(page: Page): Promise<string[]> {
  return page.locator(".tile .tile-status").evaluateAll((labels) => {
    const problems: string[] = [];
    const rem = parseFloat(getComputedStyle(document.documentElement).fontSize);
    const minName = 2.5 * rem;
    for (const label of labels) {
      const tile = label.closest(".tile") as HTMLElement;
      const name = tile.querySelector(".tile-name") as HTMLElement;
      const l = label.getBoundingClientRect();
      const n = name.getBoundingClientRect();
      const text = document.createRange();
      text.selectNodeContents(name);
      const textRight = Math.min(text.getBoundingClientRect().right, n.right);
      const apart =
        textRight <= l.left || l.right <= n.left || n.bottom <= l.top || l.bottom <= n.top;
      const what = `"${name.textContent}"`;
      if (l.width > 1.5 * rem + 0.5)
        problems.push(`the label of ${what} shows its words (${l.width.toFixed(1)} px wide)`);
      if (!apart)
        problems.push(`${what} runs under its label by ${(textRight - l.left).toFixed(1)} px`);
      if (n.width < minName) problems.push(`${what} has only ${n.width.toFixed(1)} px`);
      const t = tile.getBoundingClientRect();
      if (l.left < t.left || l.right > t.right)
        problems.push(`the label of ${what} leaves its tile`);
    }
    return problems;
  });
}

/** Where every tile is, to the half pixel. */
async function tileBoxes(page: Page): Promise<Box[]> {
  const boxes = await page.locator(".bento > li").evaluateAll((els) =>
    els.map((el) => {
      const r = el.getBoundingClientRect();
      return { x: r.x, y: r.y, width: r.width, height: r.height };
    }),
  );
  const half = (n: number) => Math.round(n * 2) / 2;
  return boxes.map((b) => ({
    x: half(b.x),
    y: half(b.y),
    width: half(b.width),
    height: half(b.height),
  }));
}
