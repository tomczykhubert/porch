import { type APIRequestContext, expect, type Page, test } from "@playwright/test";

// Widgets (docs/design.md §7) against the fake apps (tools/fakeapps): "Library" reads a recorded
// Immich, "Archive" (admins only) one whose disk is past the threshold, "Backup" one that fails.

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

test("a widget shows its figures within a few seconds, and the page itself carries them from then on", async ({
  page,
  request,
}) => {
  await page.goto("/");
  const library = tile(page, "Library");
  await expect(library.locator(".widget-value").first()).toHaveText("3527", { timeout: 5000 });
  await expect(library.locator(".widget-label")).toHaveText(["photos", "videos", "disk"]);

  const html = await (await request.get("/")).text();
  expect(html).toContain(">3527<");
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
