import type { APIRequestContext, Locator, Page, Route } from "@playwright/test";
import type { Notification, Notifications } from "../src/generated/api";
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
    return [...el.querySelectorAll<HTMLElement>("*:not(.visually-hidden, svg *, button)")]
      .filter((part) => {
        const box = part.getBoundingClientRect();
        const over = [card.left + x - box.left, box.right - card.right + x];
        over.push(card.top + y - box.top, box.bottom - card.bottom + y);
        return box.width > 0 && Math.max(...over) > 0.5;
      })
      .map((part) => part.className);
  });
}

const message = {
  key: "a",
  source: "Home",
  time: 1_700_000_000,
  title: "Hello",
  message: "text",
  priority: 3,
};
/** count messages, the newest first: "Message 0", "Message 1"… */
const messages = (count: number): Notification[] =>
  Array.from({ length: count }, (_, i) => ({
    ...message,
    key: `k${i}`,
    time: message.time - i,
    title: `Message ${i}`,
  }));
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

const list = (page: Page) => page.getByRole("dialog", { name: "Notifications" });
const fullTitles = (page: Page) => list(page).getByRole("heading", { level: 3 });
const openButton = (page: Page) => page.getByRole("button", { name: "Show all notifications" });
/** Asks for the messages again, as a return to the tab does. */
const refresh = (page: Page) =>
  page.evaluate(() => document.dispatchEvent(new Event("visibilitychange")));

test("a click anywhere on the card opens every message, whole", async ({ page }) => {
  await page.setViewportSize({ width: 1680, height: 900 });
  await page.goto("/");
  let asked = 0;
  page.on("request", (r) => {
    if (r.url().includes("/api/notifications")) asked++;
  });
  await title(page).nth(1).click({ force: true }); // the card's button lies over it
  await expect(fullTitles(page)).toHaveText([
    "High priority: Disk almost full",
    "Backup finished",
    "Household",
    "Parcel in the locker",
    "Certificate renewed",
    "New recipe",
    "Backup finished",
    "Smoke alarm test",
  ]);
  const newest = list(page).getByRole("listitem").nth(0);
  await expect(newest).toContainText("The pool holding photos is at 91%.");
  await expect(newest).toContainText(/ \d{4}.* · Source: Servers · warning/);
  await expect(newest.getByRole("link", { name: "Open pve.example.com:8006" })).toHaveAttribute(
    "href",
    "https://pve.example.com:8006/",
  );
  await expect(list(page).getByRole("listitem").nth(6).getByRole("link")).toHaveCount(0);
  const twoLines = await list(page).getByText("3 machines, 41.2 GB").boundingBox();
  expect(twoLines?.height).toBe(40);
  await expect(list(page).getByText("Older ones are in ntfy")).toHaveCount(0);
  expect(asked, "requests to open the list").toBe(0);
});

test("the card says each of its words once to a screen reader", async ({ page }) => {
  await page.setViewportSize({ width: 1680, height: 900 });
  await page.goto("/");
  await expect(openButton(page)).toBeVisible();
  await expect(card(page)).toMatchAriaSnapshot(`
    - region "Notifications":
      - heading "Notifications" [level=2]
      - text: +5 more
      - list:
        - listitem:
          - text: "High priority: Disk almost full The pool holding photos is at 91%."
          - time
        - listitem:
          - text: "Backup finished 3 machines, 41.2 GB in 12 minutes. Next run: tomorrow at 03:00."
          - time
        - listitem:
          - text: Household The washing machine is done.
          - time
      - button "Show all notifications"
  `);
});

test("the keyboard opens the list, scrolls it, and Escape goes back to the card", async ({
  page,
}) => {
  await page.setViewportSize({ width: 1000, height: 500 });
  await page.goto("/");
  await openButton(page).focus();
  await page.keyboard.press("Enter");
  await expect(list(page)).toBeVisible();
  const body = list(page).locator(".all-notifications-body");
  await expect(body).toBeFocused();
  // WebKit sometimes scrolls nothing with a key pressed in the first instant after opening.
  await body.evaluate(() => new Promise((r) => requestAnimationFrame(() => setTimeout(r, 50))));
  await page.keyboard.press("ArrowDown");
  await expect.poll(() => body.evaluate((el) => el.scrollTop)).toBeGreaterThan(0);
  await page.keyboard.press("Escape");
  await expect(list(page)).toBeHidden();
  await expect(openButton(page)).toBeFocused();
});

test("typing in the list searches", async ({ page }) => {
  await page.goto("/");
  await openButton(page).click();
  await expect(list(page)).toBeVisible();
  await page.keyboard.type("films");
  await expect(page.locator("dialog.palette input")).toHaveValue("films");
  await expect(list(page)).toBeHidden();
  await page.keyboard.press("Escape");
  await expect(openButton(page)).toBeFocused();
});

test("Close, and a click on the backdrop but not the end of a selection, close the list", async ({
  page,
}) => {
  await page.setViewportSize({ width: 1680, height: 900 });
  await page.goto("/");
  await openButton(page).click();
  await list(page).getByRole("button", { name: "Close" }).click();
  await expect(list(page)).toBeHidden();
  await expect(openButton(page)).toBeFocused();

  await openButton(page).click();
  await list(page).getByText("The pool holding photos").hover();
  await page.mouse.down();
  await page.mouse.move(20, 400, { steps: 3 });
  await page.mouse.up();
  await expect(list(page)).toBeVisible();
  await page.mouse.click(20, 400);
  await expect(list(page)).toBeHidden();
});

test.describe("on a phone", () => {
  test.use({ hasTouch: true, viewport: { width: 390, height: 700 } });

  test("a tap on the strip opens the list", async ({ page }) => {
    await page.goto("/");
    await openButton(page).tap();
    await expect(fullTitles(page)).toHaveCount(8);
    const box = await list(page).boundingBox();
    expect(box?.width).toBeGreaterThan(370);
    expect(box?.height).toBeGreaterThan(680);
  });
});

test("what is hidden stays hidden here, not for another user or in another browser", async ({
  page,
  request,
  browser,
}) => {
  const hide = (name: string) => list(page).getByRole("button", { name, exact: true });
  await page.goto("/");
  const other = await page.context().newPage(); // another tab
  await other.goto("/");
  await expect(title(other).first()).toContainText("Disk almost full");

  await openButton(page).click();
  await hide("Hide: Disk almost full").click();
  await expect(fullTitles(page)).toHaveCount(7);
  await expect(hide("Hide: Backup finished").first(), "the next message").toBeFocused();
  await expect(title(page).first()).toHaveText("Backup finished");
  await expect(title(other).first()).toHaveText("Backup finished");
  const stored = await page.evaluate(() => JSON.stringify(localStorage));
  expect(stored).toMatch(/porch-hidden-notifications-[0-9a-f]{16}/);
  for (const word of ["Disk", "Servers", "servers", "127.0.0.1"])
    expect(stored).not.toContain(word);

  await page.reload();
  await expect(title(page).first()).toHaveText("Backup finished");
  await openButton(page).click();
  await hide("Hide all").click();
  await expect(list(page).getByText("No notifications")).toBeVisible();
  await expect(list(page).getByRole("button", { name: "Close" })).toBeFocused();
  await expect(hide("Hide all")).toBeHidden();
  await page.keyboard.press("Escape");
  await expect(card(page)).toBeFocused();
  await expect(openButton(page)).toBeHidden();
  await page.reload();
  await expect(card(page).getByText("No notifications")).toBeVisible();

  const elsewhere = await browser.newContext();
  const fresh = await elsewhere.newPage();
  await fresh.goto("/");
  await expect(title(fresh).first()).toContainText("Disk almost full");
  await elsewhere.close();

  await as(request, "bob", ["users"]);
  await page.reload();
  await expect(title(page).first()).toHaveText("Backup finished");
});

test.describe("the list with answers of the test's own", () => {
  test.use({ serviceWorkers: "block" });

  test("a refresh keeps the focus and the place", async ({ page }) => {
    const answer = { messages: messages(30), sources: [read("Home")] };
    await answerWith(page, (route) => route.fulfill({ json: answer }));
    await page.goto("/");
    await openButton(page).click();
    const body = list(page).locator(".all-notifications-body");
    const twelfth = list(page).getByRole("button", { name: "Hide: Message 12" });
    await twelfth.focus();
    const top = async () => (await twelfth.boundingBox())?.y;
    const before = await top();
    expect(await body.evaluate((el) => el.scrollTop)).toBeGreaterThan(0);

    const added = {
      ...message,
      key: "new",
      time: message.time + 1,
      title: "New",
      message: "a\nb\nc",
    };
    answer.messages = [added, ...messages(30).filter((m) => m.key !== "k3")];
    await refresh(page);
    await expect(fullTitles(page)).toHaveCount(30);
    await expect(fullTitles(page).first()).toHaveText("New");
    await expect(twelfth).toBeFocused();
    expect(await top()).toBeCloseTo(before ?? 0, 0);

    answer.messages = messages(12); // the focused one is gone, and those after it
    await refresh(page);
    await expect(fullTitles(page)).toHaveCount(12);
    await expect(list(page).getByRole("button", { name: "Hide: Message 11" })).toBeFocused();

    answer.messages = [];
    await refresh(page);
    await expect(list(page).getByText("No notifications")).toBeVisible();
    await expect(list(page).getByRole("button", { name: "Close" })).toBeFocused();
  });

  test("an update of a hidden message stays hidden, an urgent one shows again", async ({
    page,
  }) => {
    const expires = Math.floor(Date.now() / 1000) + 3600;
    const answer: Notifications = { messages: [{ ...message, expires }], sources: [read("Home")] };
    await answerWith(page, (route) => route.fulfill({ json: answer }));
    await page.goto("/");
    await openButton(page).click();
    await list(page).getByRole("button", { name: "Hide: Hello" }).click();
    answer.messages = [
      { ...message, title: "Updated", expires: expires + 60 },
      { ...message, key: "b", title: "Another" },
    ];
    await refresh(page);
    await expect(fullTitles(page)).toHaveText(["Another"]);
    await page.reload();
    await expect(title(page)).toHaveText(["Another"]);

    // The server gives an urgent version a key of its own.
    answer.messages[0] = { ...message, key: "a-urgent", title: "Failed", priority: 4 };
    await refresh(page);
    await expect(title(page)).toHaveText(["High priority: Failed", "Another"]);
    await openButton(page).click();
    await expect(fullTitles(page)).toHaveText(["High priority: Failed", "Another"]);
  });

  test("a hidden message stays hidden while the page lists it, whatever the browser's clock says", async ({
    page,
  }) => {
    const expired = { ...message, expires: Math.floor(Date.now() / 1000) - 60 };
    await answerWith(page, {
      messages: [expired, { ...message, key: "b", title: "Another" }],
      sources: [read("Home")],
    });
    await page.goto("/");
    await openButton(page).click();
    await list(page).getByRole("button", { name: "Hide: Hello" }).click();
    await expect(fullTitles(page)).toHaveText(["Another"]);
    await refresh(page);
    await expect(title(page)).toHaveText(["Another"]);
  });

  test("Enter held down hides one message", async ({ page }) => {
    await answerWith(page, { messages: messages(5), sources: [read("Home")] });
    await page.goto("/");
    await openButton(page).click();
    await list(page).getByRole("button", { name: "Hide: Message 0" }).focus();
    for (let i = 0; i < 4; i++) await page.keyboard.down("Enter");
    await page.keyboard.up("Enter");
    await expect(fullTitles(page)).toHaveCount(4);
    await page.keyboard.press("Enter");
    await expect(fullTitles(page)).toHaveCount(3);
  });

  test("a close event that comes after the list is open again leaves the page held", async ({
    page,
  }) => {
    await answerWith(page, { messages: messages(5), sources: [read("Home")] });
    await page.goto("/");
    await openButton(page).click();
    await list(page).evaluate((dialog) => dialog.dispatchEvent(new Event("close")));
    await expect(page.locator("html")).toHaveCSS("overflow", "hidden");
  });

  test("without storage a message is hidden until the page is loaded again", async ({ page }) => {
    await page.addInitScript(() => {
      Object.defineProperty(window, "localStorage", {
        get: () => {
          throw new DOMException("blocked", "SecurityError");
        },
      });
    });
    await answerWith(page, { messages: messages(2), sources: [read("Home")] });
    await page.goto("/");
    await openButton(page).click();
    await list(page).getByRole("button", { name: "Hide: Message 0" }).click();
    await expect(title(page)).toHaveText(["Message 1"]);
    await refresh(page);
    await expect(title(page)).toHaveText(["Message 1"]);
    await page.reload();
    await expect(title(page)).toHaveText(["Message 0", "Message 1"]);
  });

  test("an address of another scheme is never a link, and text is never markup", async ({
    page,
  }) => {
    const html = '<img src=x onerror="alert(1)">';
    const links = ["javascript:alert(1)", "data:text/html,x", "app://x", "/relative"];
    await answerWith(page, {
      messages: links.map((link, i) => ({
        ...message,
        key: `k${i}`,
        title: html,
        message: html,
        tags: [html],
        link,
      })),
      sources: [read("Home")],
    });
    await page.goto("/");
    await openButton(page).click();
    await expect(fullTitles(page)).toHaveText(Array(4).fill(html));
    await expect(list(page).locator("a, img")).toHaveCount(0);
  });

  for (const { width, height } of [
    { width: 1680, height: 900 },
    { width: 320, height: 600 },
  ]) {
    test(`${width} px: fifty messages and a long one fit, and the page stays where it was`, async ({
      page,
    }) => {
      await page.setViewportSize({ width, height });
      const long = {
        title: "Long".repeat(60),
        message: `${"word ".repeat(300)}${"x".repeat(500)}`,
      };
      const link = `https://${"a-long-host-".repeat(5)}.example.com/`;
      const failed = "A source with a very long name";
      await answerWith(page, {
        messages: messages(50).map((m, i) => (i === 1 ? { ...m, ...long, link } : m)),
        sources: [read("Home"), read(failed, "unavailable")],
      });
      await page.goto("/");
      await expect(openButton(page)).toBeVisible();
      await page.evaluate(() => scrollTo(0, 60));
      const place = () =>
        page.evaluate(() => [
          scrollY,
          ...[".top-bar", ".clock", ".notifications", ".search-field", "#tab-home .bento"].map(
            (s) => document.querySelector(s)?.getBoundingClientRect().toJSON(),
          ),
        ]);
      const before = await place();
      await openButton(page).evaluate((el: HTMLElement) => el.click()); // a real click may scroll
      await expect(fullTitles(page)).toHaveCount(50);
      expect(await place(), "opening moves nothing").toEqual(before);
      await expect(list(page).getByText(`Unavailable: ${failed}`)).toBeVisible();

      const body = list(page).locator(".all-notifications-body");
      const cut = await list(page).evaluate((dialog) =>
        [
          dialog,
          ...dialog.querySelectorAll<HTMLElement>(
            "*:not(.visually-hidden, svg *, .all-notifications-close)",
          ),
        ]
          .filter((el) => el.scrollWidth > el.clientWidth + 1 && el.clientWidth > 0)
          .map((el) => el.className),
      );
      expect(cut, "nothing is cut").toEqual([]);
      // Where a click lands: a pixel inside each edge of the 3rem around the control's middle.
      const small = await list(page).evaluate((dialog) =>
        [...dialog.querySelectorAll<HTMLElement>("button, a")]
          .filter((el) => {
            el.scrollIntoView({ block: "center" });
            const { left, top, width, height } = el.getBoundingClientRect();
            const [x, y] = [left + width / 2, top + height / 2];
            const edges = [
              [x, y - 23],
              [x, y + 23],
              [x - 23, y],
              [x + 23, y],
            ] as const;
            return edges.some(([x, y]) => document.elementFromPoint(x, y) !== el);
          })
          .map((el) => `${el.className}: ${el.textContent}`),
      );
      expect(small, "controls under 3rem").toEqual([]);

      await body.evaluate((el) => {
        el.scrollTop = el.scrollHeight;
      });
      await expect(
        list(page).getByText("Home: the newest 50. Older ones are in ntfy."),
      ).toBeInViewport();
      await body.hover();
      await page.mouse.wheel(0, 500); // at the end of the list
      await page.mouse.move(width / 2, 4); // the backdrop
      await page.mouse.wheel(0, 500);
      await page.waitForTimeout(300);
      expect(await place(), "the page behind does not scroll").toEqual(before);
      await page.keyboard.press("Escape");
      await expect(list(page)).toBeHidden();
      expect(await place(), "closing moves nothing").toEqual(before);
      await page.mouse.wheel(0, 100);
      await expect.poll(() => page.evaluate(() => scrollY)).not.toBe(before[0]);
    });
  }
});
