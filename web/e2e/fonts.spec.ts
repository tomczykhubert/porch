import type { APIRequestContext, Page } from "@playwright/test";
import { E2E } from "./ports";
import { expect, test } from "./test";
import { hasCompleteCache } from "./worker";

// The display face (docs/development/decisions/ui.md). Regression test for #129: the clock and the widget
// figures are drawn in Space Grotesk on every visit, the first and those the Service Worker serves;
// their columns are sized for it. A face is told by the width it draws: document.fonts.check is
// true in Chromium and WebKit while the page draws a fallback.
// page.route turns off the browser's HTTP cache, so only the tests that hold the file back use it,
// on a first visit anyway. Inter is not checked: it may fall back to the system face on a first
// visit (font-display: optional), and nothing is sized for its widths.

// The stand-in's control API, on its login server (see web/playwright.config.ts).
const CONTROL = `http://127.0.0.1:${E2E.loginPage}/_control`;

const DISPLAY_TEXT = [".clock-digits", ".widget[data-widget-state='ok'] .widget-value"];

// The stand-in's state is shared by every test file: each test starts logged in, at 200 ms.
test.beforeEach(async ({ request }) => logIn(request));

test("on a first visit, the clock and the figures are drawn in Space Grotesk", async ({ page }) => {
  await page.goto("/");
  await expectDisplayFace(page);
});

test("on tabs the Service Worker serves, the clock and the figures are drawn in Space Grotesk", async ({
  context,
}) => {
  const first = await context.newPage();
  await first.goto("/");
  await expect.poll(() => hasCompleteCache(first), { timeout: 10_000 }).toBe(true);
  for (let i = 0; i < 3; i++) {
    const tab = await context.newPage();
    const document = await tab.goto("/");
    expect(document?.fromServiceWorker(), "the page from the worker").toBe(true);
    await expectDisplayFace(tab);
    await tab.close();
  }
});

// The face arrives after the clock and figures are written (a first visit, the file held back).
// The clock card and tile boxes staying equal guards only the cards' sizes: their line heights fix
// them, so a face swapped in on screen (font-display: swap moves the clock's text 3–4 px) keeps
// them too. That is caught by the layout-shift check, which only Chromium can run: WebKit has no
// layout-shift API, so in WebKit this test cannot tell swap from block. The worker is kept out so
// the page's own request is the one held.
test.describe("while Space Grotesk is on its way", () => {
  test.use({ serviceWorkers: "block" });

  for (const width of [1280, 700, 390]) {
    test(`nothing moves when it arrives, at ${width} px`, async ({ page, browserName }) => {
      await page.setViewportSize({ width, height: 900 });
      const release = await holdDisplayFace(page);
      await page.goto("/", { waitUntil: "domcontentloaded" }); // "load" waits for the held file
      await expect(page.locator(".clock-digits")).not.toBeEmpty();
      await expect(page.locator(".widget[data-widget-state='pending']")).toHaveCount(0, {
        timeout: 5000,
      });
      const before = await cardBoxes(page);

      release();
      await expect
        .poll(() => displayFaceLoaded(page), {
          message: "Space Grotesk loaded once its file is let through",
          timeout: 5000,
        })
        .toBe(true);
      expect(movedCards(before, await cardBoxes(page)), "cards that moved").toEqual([]);
      if (browserName === "chromium") expect(await layoutShift(page), "layout shift").toBe(0);
    });
  }
});

async function logIn(request: APIRequestContext): Promise<void> {
  await request.post(`${CONTROL}/state`, {
    data: { logged_in: true, user: "alice", groups: ["admins"], denial: "redirect", delay_ms: 200 },
  });
}

/** Once the page has its clock and figures and its fonts, each is drawn in Space Grotesk. */
async function expectDisplayFace(page: Page): Promise<void> {
  await expect(page.locator(".clock-digits")).not.toBeEmpty();
  await expect(page.locator(".widget[data-widget-state='pending']")).toHaveCount(0, {
    timeout: 5000,
  });
  await page.evaluate(() => document.fonts.ready.then(() => undefined));
  const faces = await loadReferenceFaces(page);
  for (const selector of DISPLAY_TEXT) {
    const drawn = await drawnFaces(page, selector, faces);
    expect(drawn.length, selector).toBeGreaterThan(0);
    expect(drawn, selector).toEqual(drawn.map(() => "Space Grotesk"));
  }
}

/**
 * Loads Space Grotesk and Inter again from the page's own files, under names of their own so the
 * page's faces are not touched, and returns the font families to compare with, by face name: the
 * two and the system faces.
 */
async function loadReferenceFaces(page: Page): Promise<Record<string, string>> {
  return page.evaluate(async () => {
    const files = new Map<string, { url: string; weight: string }>();
    for (const sheet of document.styleSheets) {
      for (const rule of sheet.cssRules) {
        if (!(rule instanceof CSSFontFaceRule)) continue;
        const family = rule.style.getPropertyValue("font-family").replaceAll('"', "");
        const url = /url\("?([^")]+)"?\)/.exec(rule.style.getPropertyValue("src"))?.[1];
        if (!url || files.has(family)) continue; // Inter's first file holds the Latin letters
        const weight = rule.style.getPropertyValue("font-weight");
        files.set(family, { url: new URL(url, sheet.href ?? location.href).href, weight });
      }
    }
    const families: Record<string, string> = {
      "system-ui": "system-ui",
      "sans-serif": "sans-serif",
    };
    for (const [name, family] of [
      ["Space Grotesk", "Space Grotesk Variable"],
      ["Inter", "Inter Variable"],
    ] as const) {
      const file = files.get(family);
      if (!file) throw new Error(`no @font-face for ${family}`);
      const face = new FontFace(`Test ${name}`, `url(${file.url})`, { weight: file.weight });
      document.fonts.add(await face.load());
      families[name] = `"Test ${name}"`;
    }
    return families;
  });
}

/**
 * The face each element's first text is drawn in: of the given families, the one in which the
 * same text, at the element's size, weight and letter spacing, is nearest to the width drawn.
 */
async function drawnFaces(
  page: Page,
  selector: string,
  families: Record<string, string>,
): Promise<string[]> {
  return page.evaluate(
    ({ selector, families }) => {
      const width = (node: Node) => {
        const range = document.createRange();
        range.selectNodeContents(node);
        return range.getBoundingClientRect().width;
      };
      return [...document.querySelectorAll(selector)].flatMap((el) => {
        const text = el.firstChild;
        if (text?.nodeType !== Node.TEXT_NODE || !text.textContent?.trim()) return [];
        const style = getComputedStyle(el);
        const drawn = width(text);
        let nearest = "";
        let distance = Infinity;
        for (const [name, family] of Object.entries(families)) {
          const copy = document.createElement("span");
          copy.textContent = text.textContent;
          copy.style.cssText = `position: absolute; white-space: pre; font-family: ${family};`;
          copy.style.fontSize = style.fontSize;
          copy.style.fontWeight = style.fontWeight;
          copy.style.letterSpacing = style.letterSpacing;
          document.body.append(copy);
          const d = Math.abs(width(copy) - drawn);
          copy.remove();
          if (d < distance) [nearest, distance] = [name, d];
        }
        return [nearest];
      });
    },
    { selector, families },
  );
}

/** Holds the page's request for the Space Grotesk file until the returned function lets it go. */
async function holdDisplayFace(page: Page): Promise<() => void> {
  let release: () => void = () => {};
  const released = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route("**/fonts/space-grotesk*", async (route) => {
    await released;
    await route.continue();
  });
  return release;
}

type CardBox = { name: string; rect: number[] };

/** Where the clock card and every tile are, with their exact (sub-pixel) rects. */
async function cardBoxes(page: Page): Promise<CardBox[]> {
  return page.locator(".clock, .bento > li").evaluateAll((els) =>
    els.map((el, i) => {
      const r = el.getBoundingClientRect();
      return {
        name: `${el.className || el.tagName.toLowerCase()} #${i}`,
        rect: [r.x, r.y, r.width, r.height],
      };
    }),
  );
}

/**
 * The cards whose box differs at the half pixel, each with its rects before and after, so a
 * failure says which card moved and by how much instead of two arrays of numbers.
 */
function movedCards(before: CardBox[], after: CardBox[]): string[] {
  const half = (rect: number[] = []) => JSON.stringify(rect.map((n) => Math.round(n * 2) / 2));
  const moved: string[] = [];
  for (let i = 0; i < Math.max(before.length, after.length); i++) {
    const was = before[i];
    const now = after[i];
    if (half(was?.rect) === half(now?.rect)) continue;
    moved.push(`${(was ?? now)?.name}: [${was?.rect}] -> [${now?.rect}]`);
  }
  return moved;
}

/** Whether the page's Space Grotesk face has loaded. */
async function displayFaceLoaded(page: Page): Promise<boolean> {
  return page.evaluate(() =>
    [...document.fonts].some(
      (face) => face.family === "Space Grotesk Variable" && face.status === "loaded",
    ),
  );
}

/**
 * The page's layout shift since it began (Chromium), after two frames so that a move the face has
 * just caused is recorded. The entries come in a callback, which does not run when there are none.
 */
async function layoutShift(page: Page): Promise<number> {
  return page.evaluate(
    () =>
      new Promise<number>((resolve) => {
        requestAnimationFrame(() =>
          requestAnimationFrame(() => {
            let sum = 0;
            new PerformanceObserver((list) => {
              for (const entry of list.getEntries()) {
                sum += (entry as unknown as { value: number }).value;
              }
            }).observe({ type: "layout-shift", buffered: true });
            setTimeout(() => resolve(sum), 100);
          }),
        );
      }),
  );
}
