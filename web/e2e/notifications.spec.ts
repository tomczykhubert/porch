import type { APIRequestContext, Locator, Page, Route } from "@playwright/test";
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

/** The visible parts of the card that reach over its padding, by class. */
function overPadding(section: Locator): Promise<string[]> {
  return section.evaluate((el) => {
    const { paddingLeft, paddingTop, borderTopWidth } = getComputedStyle(el);
    const x = parseFloat(paddingLeft) + parseFloat(borderTopWidth);
    const y = parseFloat(paddingTop) + parseFloat(borderTopWidth);
    const card = el.getBoundingClientRect();
    return [...el.querySelectorAll<HTMLElement>("*:not(.visually-hidden, svg *)")]
      .filter((part) => {
        const box = part.getBoundingClientRect();
        const over = [card.left + x - box.left, box.right - card.right + x];
        over.push(card.top + y - box.top, box.bottom - card.bottom + y);
        return box.width > 0 && Math.max(...over) > 0.5;
      })
      .map((part) => part.className);
  });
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
  await expect(card(page).getByRole("heading", { level: 2 })).toHaveText("Notifications");
  await expect(card(page).getByText("+5 more")).toBeVisible();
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
    { name: "two columns", width: 1000, beside: false, height: 68 },
    { name: "a phone", width: 390, beside: false, height: 68 },
    { name: "a small phone", width: 320, beside: false, height: 68 },
  ]) {
    test(`${name}: the card keeps its place in every state`, async ({ page }) => {
      let release = () => {};
      const held = new Promise<void>((resolve) => {
        release = resolve;
      });
      const long = { ...message, title: "Long ".repeat(50), message: "text\n".repeat(200) };
      const failed = read("A source with a very long name, ".repeat(5), "unavailable");
      let answer = { messages: Array(9).fill(long), sources: [read("Home"), failed] };
      await answerWith(page, async (route) => {
        await held;
        await route.fulfill({ json: answer });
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
          .locator(".notifications-title, .notifications-list, .notification")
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

      const header = card(page).locator(".notifications-header");
      await expect(header.getByText("Unavailable: A source")).toBeVisible();
      await expect(header.getByText("more")).toHaveCount(2);
      await expect(header.getByText("more").filter({ visible: true })).toHaveText(
        beside ? "+6 more" : "+8 more",
      );
      expect(await overPadding(card(page)), "nothing reaches into the padding").toEqual([]);
      await expect(title(page).filter({ visible: true })).toHaveCount(beside ? 3 : 1);

      answer = { messages: [], sources: [read("Home"), failed] };
      await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange")));
      await expect(card(page).getByText("No notifications")).toBeVisible();
      expect(await boxes()).toEqual(before);
      expect(await overPadding(card(page)), "nothing reaches into the padding").toEqual([]);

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
      texts: ["Hello", "Unavailable: Servers"],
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

  test("offline the messages stay, and the card says so, on a phone too", async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 700 });
    await page.goto("/");
    await expect(title(page).first()).toContainText("Disk almost full");
    await answerWith(page, (route) => route.abort());
    await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange")));
    await expect(card(page).getByText("Offline")).toBeVisible();
    await expect(title(page).first()).toContainText("Disk almost full");
  });
});
