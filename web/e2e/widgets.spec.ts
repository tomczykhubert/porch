import { readdirSync, readFileSync } from "node:fs";
import type { APIRequestContext, Page } from "@playwright/test";
import type { Widget, WidgetField } from "../src/generated/api";
import { E2E } from "./ports";
import { expect, test } from "./test";

// Widgets (docs/development/decisions/widgets.md) against the fake apps (tools/fakeapps). "Archive"
// reads an Immich whose disk is past the threshold, "Backup" one that fails. The server's store is
// shared by every test and both browsers: a test may find its figures fresh or old enough for the
// server to fetch them again.

const CONTROL = `http://127.0.0.1:${E2E.loginPage}/_control`;
// The widget tiles of porch.yaml alice (an admin) sees; bob sees all but Archive, Requests as a
// plain tile, and his own Fitness tile instead of hers.
const WIDGETS = 7;

test.beforeEach(async ({ request }) => as(request, "alice", ["admins"]));
test.afterEach(async ({ request }) => as(request, "alice", ["admins"]));

async function as(request: APIRequestContext, user: string, groups: string[]): Promise<void> {
  await request.post(`${CONTROL}/state`, {
    data: { logged_in: true, user, groups, denial: "redirect", delay_ms: 200, refused_paths: [] },
  });
}

// The windows the sweeps cover, and the step at which they look for a change of layout
// (layoutBands).
const NARROWEST = 320;
const WIDEST = 2880; // four columns of the grid at almost their widest (.bento in page.css)
const STEP = 8;

// When the page first asks for the statuses after load (status.ts), and how often it asks for them
// and for the figures (widgets.ts) after that.
const FIRST_STATUS_MS = 2_000;
const REFRESH_MS = 60_000;

type Forms = Record<string, string>;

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

/** A key's text in one locale. */
type Translation = { locale: string; key: string; text: string };

const translations = (keys: (key: string) => boolean): Translation[] =>
  Object.entries(LOCALES).flatMap(([locale, forms]) =>
    Object.entries(forms)
      .filter(([key]) => keys(key))
      .map(([key, text]) => ({ locale, key, text })),
  );

/**
 * Every widget label as the server writes it, a period's {n} as two digits. The words read aloud
 * past a threshold ("widget.immich.disk_warn") are never drawn, so they are left out.
 */
const LABELS = translations((key) => /^widget\.\w+\.\w+$/.test(key) && !key.endsWith("_warn")).map(
  (label) => ({ ...label, text: label.text.replace("{n}", "88") }),
);

type Figure = Pick<WidgetField, "value" | "unit" | "bar">;

/**
 * The longest figures the server writes (docs/development/decisions/ui.md), three for each widget
 * of the page. A {key} stands for its text in a locale, {currency} for any of its symbols. A rate
 * is a size with "/s" after it, so it is wider than that size and stands for it.
 */
const LONGEST_FIGURES: Figure[][] = [
  [
    { value: "-888", unit: "{number.thousand}{currency}" },
    { value: "-888", unit: "{number.million}{currency}" },
    { value: "100", unit: "%", bar: 1 },
  ],
  [
    { value: "888", unit: "{number.billion}" },
    { value: "8{number.decimal}8", unit: "%", bar: 1 },
    { value: "888", unit: "ms" },
  ],
  [
    { value: "8888", unit: "" },
    { value: "-99", unit: "{number.thousand}{unit.kcal}" },
    { value: "8{number.decimal}8", unit: "ms" },
  ],
  [
    { value: "128", unit: "/128" },
    { value: "-9999", unit: "{unit.kcal}" },
    { value: "-9999", unit: "{currency}", bar: 1 },
  ],
  [
    { value: "8{number.decimal}8", unit: "{number.million}" },
    { value: "-888", unit: "{number.thousand}" },
    { value: "8888", unit: "ms" },
  ],
  [
    { value: "999", unit: "{age.days}" },
    { value: "47", unit: "{age.hours}" },
    { value: "59", unit: "{age.minutes}" },
  ],
  [
    { value: "888", unit: "{size.mib}{rate.per_second}" },
    { value: "8{number.decimal}8", unit: "{size.gib}{rate.per_second}" },
    { value: "888", unit: "{size.kib}{rate.per_second}" },
  ],
];

/** A figure as each locale writes it, with each of the locale's currencies if it is an amount. */
function writtenFigures(figure: Figure): (Figure & { from: string })[] {
  return Object.entries(LOCALES).flatMap(([locale, forms]) => {
    const currencies = figure.unit.includes("{currency}")
      ? Object.keys(forms).filter((key) => key.startsWith("currency."))
      : [""];
    return currencies.map((currency) => {
      const unit = figure.unit.replace("{currency}", `{${currency}}`);
      const write = (text: string) => text.replace(/{(.+?)}/g, (_, key) => forms[key] ?? "");
      const keys = [...(figure.value + unit).matchAll(/{(.+?)}/g)].map((m) => m[1]);
      const from = [locale, ...keys].join(" ");
      return { ...figure, value: write(figure.value), unit: write(unit), from };
    });
  });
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
    // Far sooner than an unanswered request would mean "no data".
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
      // The page's clock stands still, so the sweep can outlast the placeholder's timeout.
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

  // Regression test for #116: every figure in its column, at every width, with the longest figures
  // the server writes (docs/development/decisions/ui.md), each in the locale that draws it widest.
  // Regression test for #192: every label in its column too, and above a phone a widget's figures
  // in one row. Each figure's label is the widest of all, as any recipe's label can be in any
  // column.
  // Regression test for #200: figures crossing their thresholds leave every tile, and every name,
  // value and label in it, where it was.
  // Both labels are needed: one too wide for three figures in a row gives them wider columns, which
  // would hide a figure too long for the narrow columns that short labels leave.
  for (const kind of ["widest", "shortest"] as const) {
    test(`no figure or label runs into another or out of its tile, at any width, with the ${kind} label`, async ({
      page,
    }) => {
      await page.goto("/");
      const figures = await widestFigures(page);
      expect(figures).toHaveLength(WIDGETS); // so every row is drawn
      const label = kind === "widest" ? await widestLabel(page) : { text: "–", from: "no locale" };
      await serveFigures(page, (i) => ({
        state: "ok",
        fields: (figures[i] ?? []).map(({ from, ...figure }) => ({ ...figure, label: label.text })),
      }));
      await page.goto("/");
      await expect(page.locator(".widget[data-widget-state='ok']")).toHaveCount(WIDGETS);
      await page.evaluate(() => document.fonts.ready.then(() => undefined));
      expect(await page.evaluate(drawnInDisplayFace), "figures drawn in Space Grotesk").toBe(true);

      const sources = Object.fromEntries([
        ...figures.flat().map(({ value, unit, from }) => [value + unit, from]),
        [label.text, label.from],
      ]);
      const problems: string[] = [];
      for (const width of await layoutBands(page)) {
        await page.setViewportSize({ width, height: 900 });
        problems.push(...(await figureProblems(page, sources)).map((p) => `${width} px: ${p}`));
        if (await thresholdMovesAnything(page)) {
          problems.push(`${width} px: something moves when the figures cross their thresholds`);
        }
      }
      expect(problems).toEqual([]);
    });
  }

  // Regression test for #230: a label that fits its column on one line is drawn on one line, so
  // its tile's figures sit level with its neighbours'. Nothing may follow the label's text for a
  // mark: a hidden "▲" wrapped a label that just fit and, drawn from a fallback font on Linux, made
  // every label taller.
  test("a label that fits its column stays on one line, at any width", async ({ page }) => {
    await page.goto("/");
    const labels = await widestPerKey(page, ".widget-label", LABELS);
    await serveFigures(page, (i) => ({
      state: "ok",
      fields: [0, 1, 2].map((n) => ({
        value: "8",
        unit: "",
        label: labels[(i * 3 + n) % labels.length]?.text ?? "",
      })),
    }));
    await page.goto("/");
    await expect(page.locator(".widget:not([data-widget-state='ok'])")).toHaveCount(0);
    await page.evaluate(() => document.fonts.ready.then(() => undefined));

    const sources = Object.fromEntries(
      labels.map(({ locale, key, text }) => [text, `${locale} ${key}`]),
    );
    const problems: string[] = [];
    for (const width of await layoutBands(page)) {
      await page.setViewportSize({ width, height: 900 });
      problems.push(...(await wrapProblems(page, sources)).map((p) => `${width} px: ${p}`));
    }
    expect(problems).toEqual([]);
  });

  // A long name takes its second line in the room the tile already has (#239).
  test("a name on two lines moves nothing around it and stays clear of it, at any width", async ({
    page,
  }) => {
    await page.goto("/");
    const label = (await widestLabel(page)).text;
    const field = { value: "88", unit: "%", bar: 1, label };
    await serveFigures(page, () => ({ state: "ok", fields: [field, field, field] }));
    await page.goto("/");
    await expect(page.locator(".widget[data-widget-state='ok']")).toHaveCount(WIDGETS);
    await page.evaluate(() => document.fonts.ready.then(() => undefined));

    const longNames = ["Kopie zapasowe ".repeat(12), "Dokumentenverwaltung".repeat(9)];
    const around = ".bento > li, .tile-icon, .tile-status, .widget-figure";
    const problems: string[] = [];
    for (const width of await layoutBands(page)) {
      await page.setViewportSize({ width, height: 900 });
      await nameWidgetTiles(page, "Zdjęcia");
      const before = await boxesOf(page, around);
      const found = await headProblems(page, 1);
      for (const name of longNames) {
        await nameWidgetTiles(page, name);
        found.push(...(await headProblems(page, 2)), ...(await labelProblems(page)));
        if (JSON.stringify(await boxesOf(page, around)) !== JSON.stringify(before)) {
          found.push(`"${name}" moves or resizes something around it`);
        }
      }
      problems.push(...found.map((p) => `${width} px: ${p}`));
    }
    expect(problems).toEqual([]);
  });
});

// Every word a status label holds.
const STATUS_WORDS = [
  { state: "unknown", key: "status.unknown", warn: false },
  { state: "up", key: "status.up", warn: false },
  { state: "down", key: "status.down", warn: false },
  { state: "up", key: "status.up_attention", warn: true },
];

// Regression test for #133 and #137: every status label is only its glyph, clear of its tile's
// name, on every kind of monitored tile. The words are written as status.ts writes them. A widget
// tile without a status, whose warning glyph stands in the same place, is checked too.
test.describe("with the status words given by the test", () => {
  test.use({ serviceWorkers: "block" });

  test("every status label is only its glyph, clear of the name, at any width", async ({
    page,
  }) => {
    await page.goto("/");
    await page.evaluate(() => document.fonts.ready.then(() => undefined));
    const words = await widestPerKey(
      page,
      ".tile-status-text",
      translations((key) => STATUS_WORDS.some((word) => word.key === key)),
    );
    const problems: string[] = [];
    const kinds = new Set<string>();
    for (const width of await layoutBands(page)) {
      await page.setViewportSize({ width, height: 900 });
      for (const kind of await monitoredKinds(page)) kinds.add(kind);
      for (const { state, key, warn } of STATUS_WORDS) {
        const { locale, text } = words.find((word) => word.key === key) as Translation;
        await showStatus(page, state, text, warn);
        problems.push(
          ...(await labelProblems(page)).map(
            (p) => `${width} px, "${text}" (${locale} ${key}): ${p}`,
          ),
        );
      }
    }
    expect(problems).toEqual([]);
    expect([...kinds].sort()).toEqual([
      "alone on a phone",
      "plain",
      "widget",
      "widget without a status",
    ]);
  });
});

// The words are only out of sight: a screen reader still hears them first, and the label's tooltip
// shows them. Checked on a plain tile, a lone tile and a widget tile.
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

// The tile's status glyph (docs/development/decisions/ui.md). The statuses and figures are the
// test's, written by status.ts and widgets.ts on the page's own clock. The dots of a tile not
// checked yet are left to the Go tests: the server these tests share has long checked every
// address.
test.describe("with the statuses and figures given by the test", () => {
  test.use({ serviceWorkers: "block" });

  for (const { status, warn, glyph, color, words } of [
    { status: "down", warn: true, glyph: "down", color: "--status-down", words: "Down" },
    { status: "up", warn: true, glyph: "warning", color: "--warn", words: "Up, needs attention" },
    { status: "up", warn: false, glyph: "up", color: "--status-up", words: "Up" },
  ] as const) {
    const figures = warn ? "a figure past its threshold" : "no figure past its threshold";
    test(`a widget tile ${status} with ${figures} shows the ${glyph} glyph and says "${words}"`, async ({
      page,
    }) => {
      await page.clock.install();
      await serveStatuses(page, () => status);
      await serveFigures(page, () => answerWith(warn));
      await page.goto("/");
      await page.clock.runFor(FIRST_STATUS_MS);
      // Before its figures a tile shows no warning either: the glyph is checked once they are drawn.
      const pve = tile(page, "Hypervisor cluster");
      await expect(pve.locator(".widget")).toHaveAttribute("data-widget-state", "ok");
      await expect(pve.locator(".widget-warn")).toHaveCount(warn ? 1 : 0);
      await expectTileState(page, "Hypervisor cluster", { glyph, color, words });
    });
  }

  test("the warning and its words follow whichever answer comes last", async ({ page }) => {
    await page.clock.install();
    let warn = true;
    await serveStatuses(page, () => "up");
    let release = () => {};
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    await serveFigures(page, () => answerWith(warn), held);
    await page.goto("/");
    await page.clock.runFor(FIRST_STATUS_MS);
    const up = { glyph: "up", color: "--status-up", words: "Up" } as const;
    await expectTileState(page, "Hypervisor cluster", up);

    release(); // the figures after the status
    await expectTileState(page, "Hypervisor cluster", {
      glyph: "warning",
      color: "--warn",
      words: "Up, needs attention",
    });

    warn = false;
    await page.clock.runFor(REFRESH_MS);
    await expectTileState(page, "Hypervisor cluster", up);
  });

  test("a widget tile without a status shows the warning alone, only while a figure is past its threshold", async ({
    page,
  }) => {
    await page.clock.install();
    let answer: "warn" | "none past" | "no data" | "offline" = "warn";
    await serveStatuses(page, () => "up");
    await serveFigures(page, () => {
      if (answer === "offline") return "offline";
      if (answer === "no data") return { state: "unavailable" };
      return answerWith(answer === "warn");
    });
    await page.goto("/");
    const flag = tile(page, "Archive").locator(".tile-flag");
    await expect(flag).toBeVisible();
    expect(await flag.evaluate((el) => getComputedStyle(el).color)).toBe(
      await tokenColor(page, "--warn"),
    );
    // A tooltip for sight; hidden from screen readers, as the figure's own words say it.
    await expect(flag).toHaveAttribute("title", "Needs attention");
    await expect(flag).toHaveAttribute("aria-hidden", "true");
    // A plain tile never has it.
    await expect(page.locator(".tile:not(.tile-widget) .status-warn")).toHaveCount(0);

    for (const [next, shown] of [
      ["none past", false],
      ["warn", true],
      ["no data", false],
      ["warn", true],
    ] as const) {
      answer = next;
      await page.clock.runFor(REFRESH_MS);
      await expect(flag, `after "${next}"`).toBeVisible({ visible: shown });
    }
    // Offline, the figures stay for a while, and with them the warning; then both go.
    answer = "offline";
    await page.clock.runFor(REFRESH_MS);
    await expect(flag).toBeVisible();
    await page.clock.runFor(2 * REFRESH_MS);
    await expect(tile(page, "Archive").locator(".widget-message")).toHaveText("Offline");
    await expect(flag).toBeHidden();
  });
});

test("a value past its threshold is marked, with words for screen readers", async ({ page }) => {
  await page.goto("/");
  const disk = tile(page, "Archive").locator(".widget-figure").nth(2);
  await expect(disk).toHaveClass(/widget-warn/, { timeout: 5000 });
  await expect(disk.locator(".widget-value")).toHaveText("96%");
  await expect(disk.locator(".visually-hidden")).toHaveText("almost full");
  // TestThemeContrast (Go) keeps the two tokens 3:1 apart; this checks that the page uses them, in
  // both themes.
  const other = tile(page, "Archive").locator(".widget-figure").nth(1);
  const normalBar = tile(page, "Library").locator(".widget-bar i");
  for (const colorScheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme });
    const [warn, figure] = [await tokenColor(page, "--warn"), await tokenColor(page, "--figure")];
    expect(warn, colorScheme).not.toBe(figure);
    await expect(disk.locator(".widget-value")).toHaveCSS("color", warn);
    await expect(disk.locator(".widget-bar i")).toHaveCSS("background-color", warn);
    await expect(tile(page, "Archive").locator(".tile-flag")).toHaveCSS("color", warn);
    await expect(other.locator(".widget-value")).toHaveCSS("color", figure);
    await expect(normalBar).toHaveCSS("background-color", figure);
  }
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

test("Seerr shows the figures chosen from its menu, in their order, a warning past 0", async ({
  page,
}) => {
  await page.goto("/");
  const requests = tile(page, "Requests");
  await expect(requests.locator(".widget-value")).toHaveText(["2", "21", "1"], { timeout: 5000 });
  await expect(requests.locator(".widget-label")).toHaveText(["pending", "completed", "issues"]);
  const figures = requests.locator(".widget-figure");
  for (const warned of [0, 2]) {
    await expect(figures.nth(warned)).toHaveClass(/widget-warn/);
    await expect(figures.nth(warned).locator(".visually-hidden")).toHaveText("needs attention");
  }
  await expect(figures.nth(1)).not.toHaveClass(/widget-warn/);
});

test("SparkyFitness shows each person their own day, in kcal, and never the other's", async ({
  page,
  request,
}) => {
  await page.goto("/");
  const fitness = tile(page, "Fitness");
  await expect(fitness.locator(".widget-value")).toHaveText(["1240 kcal", "960 kcal", "56%"], {
    timeout: 5000,
  });
  await expect(fitness.locator(".widget-label")).toHaveText(["eaten", "left", "progress"]);
  const alices = Object.keys(await (await request.get("/api/widgets")).json());
  const aliceKey =
    (await fitness.locator("[data-widget-key]").getAttribute("data-widget-key")) ?? "";
  expect(alices).toContain(aliceKey);

  // Bob, in the same browser: the figures shown on his Fitness tile, from the first frame, are
  // never alice's.
  await page.addInitScript(() => {
    new MutationObserver(() => {
      const shown = [...document.querySelectorAll(".widget-value")].map((v) => v.textContent);
      if (shown.some((text) => text?.startsWith("1240"))) {
        (window as unknown as { sawAlices: boolean }).sawAlices = true;
      }
    }).observe(document, { subtree: true, childList: true, characterData: true });
  });
  await as(request, "bob", ["users"]);
  await page.goto("/");
  await expect(fitness.locator(".widget-value")).toHaveText(["0 kcal", "2000 kcal", "0%"], {
    timeout: 5000,
  });
  expect(await page.evaluate(() => (window as unknown as { sawAlices?: boolean }).sawAlices)).toBe(
    undefined,
  );
  const bobs = Object.keys(await (await request.get("/api/widgets")).json());
  const bobKey = (await fitness.locator("[data-widget-key]").getAttribute("data-widget-key")) ?? "";
  expect(bobs).toContain(bobKey);
  expect(bobs).not.toContain(aliceKey);
  expect(alices).not.toContain(bobKey);
  expect(await (await request.get("/")).text()).not.toContain(aliceKey);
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
// two of them; Tasks and Mail pair up.
const ACROSS = { Library: 1, Notes: 1, Archive: 1, Backup: 1, Tasks: 0.5, Mail: 0.5 };
const PAIRED = { Library: 0.5, Notes: 0.5, Archive: 0.5, Backup: 0.5, Tasks: 0.5, Mail: 0.5 };
for (const { width, where, shares } of [
  { width: 390, where: "on a phone", shares: ACROSS },
  { width: 800, where: "in two columns too narrow for three figures", shares: ACROSS },
  { width: 860, where: "in two columns wide enough", shares: PAIRED },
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
    // The page may have given up on the request meanwhile.
    await (how === "continue" ? route.continue() : route.abort("internetdisconnected")).catch(
      () => {},
    );
  });
  return release;
}

async function serveStatuses(page: Page, state: () => string): Promise<void> {
  await page.route("**/api/status", async (route) => {
    const keys = await page
      .locator("[data-status-key]")
      .evaluateAll((els) => els.map((el) => (el as HTMLElement).dataset.statusKey ?? ""));
    await route.fulfill({
      json: Object.fromEntries(keys.map((key) => [key, state()])),
      headers: { "Cache-Control": "no-store" },
    });
  });
}

/**
 * Answers /api/widgets for each widget on the page, by its place on the page, or fails as a lost
 * connection would if any answer is "offline". Waits for held first, if given.
 */
async function serveFigures(
  page: Page,
  answer: (i: number) => Widget | "offline",
  held?: Promise<void>,
): Promise<void> {
  await page.route("**/api/widgets", async (route) => {
    await held;
    const keys = await page
      .locator("[data-widget-key]")
      .evaluateAll((els) => els.map((el) => (el as HTMLElement).dataset.widgetKey ?? ""));
    const widgets = keys.map((_, i) => answer(i));
    if (widgets.includes("offline")) return route.abort("internetdisconnected");
    await route.fulfill({
      json: Object.fromEntries(keys.map((key, i) => [key, widgets[i]])),
      headers: { "Cache-Control": "no-store" },
    });
  });
}

function answerWith(warn: boolean): Widget {
  const figure: WidgetField = { value: "8", unit: "", label: "guests" };
  return {
    state: "ok",
    fields: [warn ? { ...figure, warn, warnText: "needs attention" } : figure],
  };
}

/** want.color is a token of page.css. The words are in the tooltip and lead the link's name. */
async function expectTileState(
  page: Page,
  name: string,
  want: { glyph: "up" | "down" | "warning"; color: string; words: string },
): Promise<void> {
  const status = tile(page, name).locator(".tile-status");
  const glyph = status.locator("svg:not(.status-warn)");
  const warning = status.locator(".status-warn");
  if (want.glyph === "warning") {
    await expect(warning).toBeVisible();
    await expect(glyph).toBeHidden();
  } else {
    await expect(glyph.locator("use")).toHaveAttribute("href", `#status-${want.glyph}`);
    await expect(glyph).toBeVisible();
    await expect(warning).toBeHidden();
  }
  await expect(status).toHaveAttribute("title", want.words);
  await expect(tile(page, name).locator("a")).toHaveAccessibleName(
    new RegExp(`^${want.words} ${name}`),
  );
  expect(await status.evaluate((el) => getComputedStyle(el).color)).toBe(
    await tokenColor(page, want.color),
  );
}

/** The colour a token of page.css (a custom property) stands for, as computed styles give it. */
async function tokenColor(page: Page, token: string): Promise<string> {
  return page.evaluate((token) => {
    const probe = document.createElement("span");
    probe.style.color = `var(${token})`;
    document.body.append(probe);
    const color = getComputedStyle(probe).color;
    probe.remove();
    return color;
  }, token);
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
 * Whether the figures are drawn in the display face, which the columns are sized for: a fallback
 * differs per system (DejaVu Sans on Linux is far wider). A value must not be as wide as a copy of
 * it drawn in the rest of its font stack. document.fonts.check would not tell: it is true while a
 * fallback is drawn.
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

/** Of each key's translations, the one drawn widest on one line in the selector's element. */
async function widestPerKey(
  page: Page,
  selector: string,
  texts: Translation[],
): Promise<Translation[]> {
  const width = await drawnWidths(
    page,
    selector,
    texts.map(({ text }) => text),
  );
  const keys = [...new Set(texts.map(({ key }) => key))];
  return keys.map((key) =>
    widest(
      texts.filter((text) => text.key === key),
      ({ text }) => width(text),
    ),
  );
}

/**
 * Of every locale's labels, the one with the widest unbreakable piece: a label wraps only at a
 * space, or after a hyphen or a slash, so its widest piece is the least room it needs.
 */
async function widestLabel(page: Page): Promise<{ text: string; from: string }> {
  const pieces = (text: string) => text.split(/\s|(?<=[-/])/);
  const width = await drawnWidths(
    page,
    ".widget-label",
    LABELS.flatMap(({ text }) => pieces(text)),
  );
  const label = widest(LABELS, ({ text }) => Math.max(...pieces(text).map(width)));
  return { text: label.text, from: `${label.locale} ${label.key}` };
}

/** Each of the longest figures as the locale that draws it widest writes it. */
async function widestFigures(page: Page): Promise<(Figure & { from: string })[][]> {
  const written = LONGEST_FIGURES.map((row) => row.map(writtenFigures));
  const all = written.flat(2);
  const valueWidth = await drawnWidths(
    page,
    ".widget-value",
    all.map(({ value }) => value),
  );
  const unitWidth = await drawnWidths(
    page,
    ".widget-unit",
    all.map(({ unit }) => unit),
  );
  return written.map((row) =>
    row.map((figures) => widest(figures, (f) => valueWidth(f.value) + unitWidth(f.unit))),
  );
}

function widest<T>(items: T[], width: (item: T) => number): T {
  return items.reduce((a, b) => (width(b) > width(a) ? b : a));
}

/**
 * How wide each text is on one line in the place of the first element the selector finds. Measured
 * once the face has every letter (Polish ones come in a file of their own).
 */
async function drawnWidths(
  page: Page,
  selector: string,
  texts: string[],
): Promise<(text: string) => number> {
  const widths = await page
    .locator(selector)
    .first()
    .evaluate(async (el, texts) => {
      const probe = el.cloneNode() as HTMLElement;
      probe.style.position = "absolute";
      probe.style.whiteSpace = "pre"; // a unit starts with a space
      el.after(probe);
      const drawn = document.createRange();
      const measure = (text: string) => {
        probe.textContent = text;
        drawn.selectNodeContents(probe);
        return drawn.getBoundingClientRect().width;
      };
      // Drawing every letter once starts the loads that document.fonts.ready then waits for.
      measure(texts.join(" "));
      await document.fonts.ready;
      const widths = texts.map((text) => [text, measure(text)] as const);
      probe.remove();
      return widths;
    }, texts);
  const byText = new Map(widths);
  return (text) => byText.get(text) ?? 0;
}

/**
 * The widths at which to check the page: the first and the last of each band with one layout of
 * the widget tiles, and the narrowest and widest windows. The bands are found on the page, not
 * listed here: the breakpoints come from the CSS's padding and gaps and would drift. The layout is
 * read every STEP px and, where it changed, at halved distances down to the exact width. Within a
 * band a tile only widens with the window, so no band hides between two reads, and a band's first
 * width is the tightest for its figures.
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

async function tileBoxesAt(page: Page, widths: number[]): Promise<Map<number, Box[]>> {
  const boxes = new Map<number, Box[]>();
  for (const width of widths) {
    await page.setViewportSize({ width, height: 900 });
    boxes.set(width, await boxesOf(page, ".bento > li"));
  }
  return boxes;
}

/**
 * What is wrong with the figures as drawn: a value or a label past its column, columns that
 * overlap or leave the tile's content box, labels of one row not level, a value without a bar not
 * sitting on its label (level with a neighbour's bar), and above a phone a widget whose figures do
 * not share one row. Half a pixel is allowed for rounding. sources says which locale and keys each
 * text drawn is from.
 */
async function figureProblems(page: Page, sources: Record<string, string>): Promise<string[]> {
  return page.locator(".widget").evaluateAll((widgets, sources) => {
    const problems: string[] = [];
    const quote = (el: Element | null) =>
      `"${el?.textContent}" (${sources[el?.textContent ?? ""]})`;
    // The phone layout is a product concept (docs/development/decisions/ui.md), and its 40em the one
    // breakpoint this spec names; the others it finds on the page (layoutBands).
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
          `${tile.querySelector(".tile-name")?.textContent} has figures on ${rows} rows with the label ${quote(widget.querySelector(".widget-label"))}`,
        );
      }
      // Per row: where each label starts, and where each bar ends or, without one, its value.
      const rowsOf = new Map<number, { labels: number[]; bottoms: number[] }>();
      for (const [i, figure] of figures.entries()) {
        const key = Math.round((boxes[i] as DOMRect).top);
        const row = rowsOf.get(key) ?? { labels: [], bottoms: [] };
        const bottom = figure.querySelector(".widget-bar") ?? figure.querySelector(".widget-value");
        row.labels.push(figure.querySelector(".widget-label")?.getBoundingClientRect().top ?? 0);
        row.bottoms.push(bottom?.getBoundingClientRect().bottom ?? 0);
        rowsOf.set(key, row);
      }
      const name = tile.querySelector(".tile-name")?.textContent;
      const spread = (ns: number[]) => Math.max(...ns) - Math.min(...ns);
      for (const row of rowsOf.values()) {
        if (spread(row.labels) > 0.5) problems.push(`${name} has labels out of line`);
        if (spread(row.bottoms) > 0.5) problems.push(`${name} has a value off its label`);
      }
      figures.forEach((figure, i) => {
        const box = boxes[i] as DOMRect;
        // The value fills its column, so a text wider than the value runs past the column (cut
        // short by the guard, or drawn over the next figure without it).
        const value = figure.querySelector(".widget-value") as HTMLElement;
        const what = `${tile.querySelector(".tile-name")?.textContent} ${quote(value)}`;
        const over = value.scrollWidth - value.clientWidth;
        if (over > 0) problems.push(`${what} needs ${over} px more than its column`);
        // A label may wrap between words; what is drawn of it stays in the column.
        const label = figure.querySelector(".widget-label") as HTMLElement;
        const text = document.createRange();
        text.selectNodeContents(label);
        const drawn = text.getBoundingClientRect();
        const past = Math.max(box.left - drawn.left, drawn.right - box.right);
        if (past > 0.5) {
          problems.push(`${what}: ${quote(label)} runs ${past.toFixed(1)} px past its column`);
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
  }, sources);
}

/**
 * The labels drawn taller than their text needs, each in a column that just fits it: a wider one
 * would hide a mark after the text, whichever the locale. A label is compared with its text alone
 * in a plain span, so nothing the label's own style adds counts.
 */
async function wrapProblems(page: Page, sources: Record<string, string>): Promise<string[]> {
  return page.locator(".widget-label").evaluateAll((labels, sources) => {
    const problems: string[] = [];
    for (const label of labels as HTMLElement[]) {
      const probe = document.createElement("span");
      probe.style.font = getComputedStyle(label).font;
      probe.style.position = "absolute";
      probe.style.whiteSpace = "nowrap";
      probe.textContent = label.textContent;
      label.after(probe);
      const line = probe.getBoundingClientRect();
      probe.remove();
      label.style.width = `${line.width + 0.1}px`; // for rounding
      const { height } = label.getBoundingClientRect();
      label.style.width = "";
      if (height > line.height + 0.5) {
        const text = label.textContent ?? "";
        problems.push(
          `"${text}" (${sources[text]}) fits its column but is ${height} px tall, ${line.height} on one line`,
        );
      }
    }
    return problems;
  }, sources);
}

/** Gives every widget tile this name, and a description. */
async function nameWidgetTiles(page: Page, name: string): Promise<void> {
  await page.locator(".tile-widget .tile-text").evaluateAll((texts, name) => {
    for (const text of texts) {
      const [title, description] = [document.createElement("span"), document.createElement("span")];
      title.className = "tile-name";
      title.textContent = name;
      description.className = "tile-description";
      description.textContent = "Wspólna biblioteka";
      text.replaceChildren(title, description);
    }
  }, name);
}

/**
 * What is wrong with the widget tiles' names and descriptions as drawn: a name not on that many
 * lines, a one-line name and its description off the middle of the icon, or a text within half a
 * rem of the figures or the tile's top edge.
 */
async function headProblems(page: Page, lines: number): Promise<string[]> {
  return page.locator(".tile-widget").evaluateAll((tiles, lines) => {
    const problems: string[] = [];
    const halfRem = parseFloat(getComputedStyle(document.documentElement).fontSize) / 2;
    for (const tile of tiles) {
      // An icon with a file per theme is two images, one of them hidden.
      const boxes = (selector: string) =>
        [...tile.querySelectorAll(selector)]
          .map((el) => el.getBoundingClientRect())
          .filter((box) => box.height > 0);
      const [icon] = boxes(".tile-icon") as [DOMRect];
      const [name] = boxes(".tile-name") as [DOMRect];
      const [description] = boxes(".tile-description") as [DOMRect];
      const nameEl = tile.querySelector(".tile-name") as Element;
      const what = `"${nameEl.textContent}"`;
      const drawn = Math.round(name.height / (1.2 * parseFloat(getComputedStyle(nameEl).fontSize)));
      if (drawn !== lines) problems.push(`${what} is on ${drawn} lines, not ${lines}`);
      const offMiddle = (name.top + description.bottom - icon.top - icon.bottom) / 2;
      if (lines === 1 && Math.abs(offMiddle) > 0.5) {
        problems.push(`${what} is ${offMiddle} px off the middle of its icon`);
      }
      const above = name.top - tile.getBoundingClientRect().top;
      const below = Math.min(...boxes(".widget-value").map((b) => b.top)) - description.bottom;
      if (above < halfRem) problems.push(`${what} is ${above} px from the tile's top`);
      if (below < halfRem) problems.push(`${what} leaves ${below} px above the figures`);
    }
    return problems;
  }, lines);
}

/** Whether anything moves or changes size when every figure crosses its threshold, and back. */
async function thresholdMovesAnything(page: Page): Promise<boolean> {
  const parts = ".bento > li, .tile-name, .widget-value, .widget-bar, .widget-label";
  const before = await boxesOf(page, parts);
  await markPastThreshold(page, true);
  const after = await boxesOf(page, parts);
  await markPastThreshold(page, false);
  return JSON.stringify(after) !== JSON.stringify(before);
}

/** The classes widgets.ts sets: widget-warn on the figure, tile-warn on its tile. */
async function markPastThreshold(page: Page, warn: boolean): Promise<void> {
  await page.locator(".tile-widget").evaluateAll((tiles, warn) => {
    for (const tile of tiles) {
      tile.classList.toggle("tile-warn", warn);
      for (const figure of tile.querySelectorAll(".widget-figure")) {
        figure.classList.toggle("widget-warn", warn);
      }
    }
  }, warn);
}

/** Writes a state and its word on every status label, as status.ts does. */
async function showStatus(page: Page, state: string, word: string, warn: boolean): Promise<void> {
  await markPastThreshold(page, warn);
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

/** The kinds of tile with a status label or a warning glyph on the page as laid out now. */
async function monitoredKinds(page: Page): Promise<string[]> {
  return page.locator(".tile:has(.tile-status)").evaluateAll((tiles) =>
    tiles.map((tile) => {
      if (tile.querySelector(".tile-flag")) return "widget without a status";
      if (tile.classList.contains("tile-widget")) return "widget";
      const wide = getComputedStyle(tile).display === "grid"; // a lone tile on a phone
      return wide ? "alone on a phone" : "plain";
    }),
  );
}

/**
 * What is wrong around the status labels: a label wider than its glyph (its words on show), a
 * label over its tile's name (the name's drawn text, cut at its box), a name left too narrow to
 * read (only "..."), a label out of its tile.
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

/** Where every element the selector finds is, to the half pixel. */
async function boxesOf(page: Page, selector: string): Promise<Box[]> {
  const boxes = await page.locator(selector).evaluateAll((els) =>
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
