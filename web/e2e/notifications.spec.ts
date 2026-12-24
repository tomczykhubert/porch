import type { APIRequestContext, Page, Route } from "@playwright/test";
import type { Notifications } from "../src/generated/api";
import { E2E } from "./ports";
import { expect, test } from "./test";

// The card of notifications (docs/development/decisions/notifications.md) against the stand-in for
// ntfy (tools/fakeapps): "Household" for everyone, "Servers" for admins.

const CONTROL = `http://127.0.0.1:${E2E.loginPage}/_control`;

test.beforeEach(async ({ request }) => as(request, "alice", ["admins"]));
test.afterEach(async ({ request }) => as(request, "alice", ["admins"]));

async function as(request: APIRequestContext, user: string, groups: string[]): Promise<void> {
  await request.post(`${CONTROL}/state`, {
    data: { logged_in: true, user, groups, denial: "redirect", delay_ms: 200, refused_paths: [] },
  });
}

const card = (page: Page) => page.getByRole("region", { name: "Notifications" });
const title = (page: Page) => card(page).locator(".notification-title");

/** Answers /api/notifications instead of the server. */
function answerWith(page: Page, answer: Notifications | ((route: Route) => Promise<void>)) {
  return page.route("**/api/notifications", (route) =>
    typeof answer === "function" ? answer(route) : route.fulfill({ json: answer }),
  );
}

const message = { time: 1_700_000_000, title: "Hello", message: "text", priority: 3 };
const read = (name: string, state = "ok") => ({ name, state });

test("the card has the newest three messages, and counts the rest", async ({ page }) => {
  await page.setViewportSize({ width: 1680, height: 900 });
  await page.goto("/");
  await expect(title(page)).toHaveText([
    "High priority: Disk almost full",
    "Backup finished",
    "Household", // has no title of its own
  ]);
  await expect(card(page).locator(".notification-text").nth(2)).toHaveText(
    "The washing machine is done.",
  );
  await expect(card(page)).toContainText("+5 more");
  await expect(card(page)).not.toHaveAttribute("aria-busy");
});

test("another viewer gets only the messages of their own sources", async ({ page, request }) => {
  await as(request, "bob", ["users"]);
  const answer = page.waitForResponse("**/api/notifications");
  await page.goto("/");
  const body = await (await answer).text();
  await expect(title(page).first()).toHaveText("Backup finished");
  expect(body).not.toContain("Disk almost full");
  expect(body).not.toContain("Servers");
});

test("the messages are in neither the page nor the worker's cache", async ({ page }) => {
  const document = await (await page.goto("/"))?.text();
  await expect(title(page).first()).toContainText("Disk almost full");
  expect(document).not.toContain("Disk almost full");
  const cached = await page.evaluate(async () => {
    await navigator.serviceWorker.ready;
    let bodies = "";
    for (const name of await caches.keys()) {
      const cache = await caches.open(name);
      for (const request of await cache.keys()) {
        bodies += request.url;
        if (new URL(request.url).pathname === "/") {
          bodies += await (await cache.match(request))?.text();
        }
      }
    }
    return bodies;
  });
  expect(cached).toContain('class="card notifications"');
  expect(cached).not.toContain("Disk almost full");
  expect(cached).not.toContain("/api/notifications");
});

// With a worker the page's requests bypass page.route.
test.describe("with answers of the test's own", () => {
  test.use({ serviceWorkers: "block" });

  for (const { name, width, beside, height } of [
    { name: "many columns", width: 1680, beside: true, height: 200 },
    { name: "three columns", width: 1280, beside: true, height: 200 },
    { name: "two columns", width: 1000, beside: false, height: 48 },
    { name: "a phone", width: 390, beside: false, height: 48 },
    { name: "a small phone", width: 320, beside: false, height: 48 },
  ]) {
    test(`${name}: the card keeps its place when the messages come`, async ({ page }) => {
      let release = () => {};
      const held = new Promise<void>((resolve) => {
        release = resolve;
      });
      const long = { ...message, title: "Long ".repeat(50), message: "text\n".repeat(200) };
      await answerWith(page, async (route) => {
        await held;
        await route.fulfill({ json: { messages: Array(9).fill(long), sources: [read("Home")] } });
      });
      await page.setViewportSize({ width, height: 900 });
      await page.goto("/");
      await expect(card(page)).toHaveAttribute("aria-busy", "true");
      const boxes = () =>
        page.evaluate(() =>
          [".clock", ".notifications", "#tab-home .bento"].map((selector) =>
            document.querySelector(selector)?.getBoundingClientRect().toJSON(),
          ),
        );
      // Where each line stands: its width follows the text.
      const lines = () =>
        card(page)
          .locator(".notifications-list, .notification")
          .evaluateAll((els) =>
            els.map((el) => {
              const { left, top, height } = el.getBoundingClientRect();
              return { left, top, height };
            }),
          );
      const before = await boxes();
      const linesBefore = await lines();
      const inside = await card(page).evaluate((el) => el.scrollWidth <= el.clientWidth);
      expect(inside, "the placeholder fits in the card").toBe(true);
      release();
      await expect(card(page)).not.toHaveAttribute("aria-busy");
      expect(await boxes()).toEqual(before);
      expect(await lines()).toEqual(linesBefore);

      const [clock, notifications, tiles] = before;
      expect(tiles.top).toBeGreaterThan(notifications.bottom);
      expect(notifications.height).toBeCloseTo(height, 0);
      if (beside) {
        expect(notifications.top).toBe(clock.top);
        expect(notifications.left).toBeGreaterThan(clock.right);
      } else {
        expect(notifications.top).toBeGreaterThan(clock.bottom);
        expect(notifications.width).toBeCloseTo(clock.width, 0);
      }
      await expect(title(page).filter({ visible: true })).toHaveCount(beside ? 3 : 1);
      const over = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
      expect(over).toBeLessThanOrEqual(0);
    });
  }

  test("a message is drawn as text", async ({ page }) => {
    const html = '<img src=x onerror="alert(1)"> **bold**';
    await answerWith(page, {
      messages: [{ ...message, title: html, message: html, priority: 5 }],
      sources: [read("Home")],
    });
    await page.goto("/");
    await expect(title(page)).toHaveText(`Urgent: ${html}`);
    await expect(card(page).locator("img, a")).toHaveCount(0);
  });

  for (const { name, answer, texts } of [
    {
      name: "no messages",
      answer: { messages: [], sources: [read("Home")] },
      texts: ["No notifications"],
    },
    {
      name: "a source that failed",
      answer: { messages: [message], sources: [read("Home"), read("Servers", "unavailable")] },
      texts: ["Hello", "Not updated: Servers"],
    },
    {
      name: "every source failed",
      answer: { messages: [], sources: [read("Home", "unavailable")] },
      texts: ["Notifications unavailable"],
    },
  ]) {
    test(`${name}: the card says so`, async ({ page }) => {
      await answerWith(page, answer);
      await page.goto("/");
      for (const text of texts) await expect(card(page)).toContainText(text);
    });
  }

  test("offline the messages stay, and the card says they are not current", async ({ page }) => {
    await page.goto("/");
    await expect(title(page).first()).toContainText("Disk almost full");
    await answerWith(page, (route) => route.abort());
    await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange")));
    await expect(card(page)).toContainText("Offline");
    await expect(title(page).first()).toContainText("Disk almost full");
  });
});
