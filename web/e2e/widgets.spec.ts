import { type APIRequestContext, expect, type Page, test } from "@playwright/test";

// Widgets (docs/design.md §7) against the fake apps (tools/fakeapps): "Library" reads a recorded
// Immich, "Archive" (admins only) one whose disk is past the threshold, "Backup" one that fails.
// The server's store is shared by every test and both browsers: a test may find its figures fresh
// or older than the 30 s after which the server fetches them again.

const CONTROL = "http://127.0.0.1:18001/_control";

test.beforeEach(async ({ request }) => as(request, "alice", ["admins"]));
test.afterEach(async ({ request }) => as(request, "alice", ["admins"]));

async function as(request: APIRequestContext, user: string, groups: string[]): Promise<void> {
  await request.post(`${CONTROL}/state`, {
    data: { logged_in: true, user, groups, denial: "redirect", delay_ms: 200, refused_paths: [] },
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
    // Far sooner than the 10 s after which an unanswered request means "no data".
    await expect(tab.locator(".widget-message")).toHaveText(Array(5).fill("Offline"), {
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
    await expect(widgets).toHaveCount(5);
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
    expect(keys).toHaveLength(5);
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
    await expect(page.locator(".widget[data-widget-state='pending']")).toHaveCount(5);
    await page.clock.runFor(10_000);
    await expect(page.locator(".widget-message")).toHaveText(Array(5).fill("No data"));
  });

  for (const width of [1280, 390]) {
    for (const outcome of ["figures", "offline"] as const) {
      const what = outcome === "figures" ? "the figures arrive" : "the widgets say offline";
      test(`nothing moves when ${what}, ${width} px wide`, async ({ page, request }) => {
        await warmStore(request); // so AdGuard's label in the page already names its period
        await page.setViewportSize({ width, height: 900 });
        const release = await holdWidgets(page);
        await page.goto("/");
        await page.evaluate(() => document.fonts.ready.then(() => undefined));
        const before = await tileBoxes(page);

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
        expect(await tileBoxes(page)).toEqual(before);
      });
    }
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

test("a value past its threshold is marked, with words for screen readers", async ({ page }) => {
  await page.goto("/");
  const disk = tile(page, "Archive").locator(".widget-figure").nth(2);
  await expect(disk).toHaveClass(/widget-warn/, { timeout: 5000 });
  await expect(disk.locator(".widget-value")).toHaveText("96%");
  await expect(disk.locator(".visually-hidden")).toHaveText("almost full");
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
  await expect(dns.locator(".widget-value")).toHaveText(["283.7K", "2.4%", "4.4ms"], {
    timeout: 5000,
  });
  await expect(dns.locator(".widget-label")).toHaveText(["queries, 24 h", "blocked", "avg time"]);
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
  expect([adminCount, bobs]).toEqual([5, 4]);
});

test("on a phone, widget tiles and a plain tile without a partner span the row, in config order", async ({
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/");
  const names = ["Library", "Notes", "Archive", "Backup", "Tasks", "Mail"];
  const boxes = await Promise.all(names.map((n) => box(page, n)));
  const [library, , , , tasks, mail] = boxes as [Box, Box, Box, Box, Box, Box];
  const widths = Object.fromEntries(
    names.map((n, i) => [n, Math.round(((boxes[i]?.width ?? 0) / library.width) * 2) / 2]),
  );
  // Whole row for the widgets and for Notes (alone between two widgets); Tasks and Mail pair up.
  expect(widths).toEqual({ Library: 1, Notes: 1, Archive: 1, Backup: 1, Tasks: 0.5, Mail: 0.5 });
  const tops = boxes.slice(0, 5).map((b) => b.y);
  expect(tops).toEqual([...tops].sort((a, b) => a - b));
  expect(tasks.y).toBe(mail.y);
  expect(tasks.x).toBeLessThan(mail.x);
});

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
