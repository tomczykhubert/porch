import { expect, type Page, test } from "@playwright/test";

// The display face (docs/design.md §8): the clock and the widget figures are drawn in Space
// Grotesk on every visit, the first and those the Service Worker serves (#129); their columns are
// sized for it (§7). A face is told by the width it draws: document.fonts.check is true in
// Chromium and WebKit while the page draws a fallback. Nothing here uses page.route, which turns
// off the browser's HTTP cache. Inter is not checked: it may fall back to the system face on a
// first visit (font-display: optional), and nothing is sized for its widths.

const DISPLAY_TEXT = [".clock-digits", ".widget[data-widget-state='ok'] .widget-value"];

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

/** Once the page has its clock and figures and its fonts, each is drawn in Space Grotesk. */
async function expectDisplayFace(page: Page): Promise<void> {
  await expect(page.locator(".clock-digits")).not.toBeEmpty();
  await expect(page.locator(".widget[data-widget-state='pending']")).toHaveCount(0, {
    timeout: 5000,
  });
  await page.evaluate(() => document.fonts.ready.then(() => undefined));
  for (const selector of DISPLAY_TEXT) {
    const faces = await drawnFaces(page, selector);
    expect(faces.length, selector).toBeGreaterThan(0);
    expect(faces, selector).toEqual(faces.map(() => "Space Grotesk"));
  }
}

/**
 * The face each element's first text is drawn in: the nearest of the widths the same text takes,
 * at the element's size, weight and letter spacing, in Space Grotesk, in Inter and in the system
 * faces. The two fonts are loaded again from the page's own files under names of their own, so
 * the page's faces are not touched.
 */
async function drawnFaces(page: Page, selector: string): Promise<string[]> {
  return page.evaluate(async (selector) => {
    const files = new Map<string, { url: string; weight: string }>();
    for (const sheet of document.styleSheets) {
      for (const rule of sheet.cssRules) {
        if (!(rule instanceof CSSFontFaceRule)) continue;
        const family = rule.style.getPropertyValue("font-family").replaceAll('"', "");
        const url = /url\("?([^")]+)"?\)/.exec(rule.style.getPropertyValue("src"))?.[1];
        if (!url || files.has(family)) continue; // Inter's first file holds the Latin letters
        const weight = rule.style.getPropertyValue("font-weight");
        files.set(family, {
          url: new URL(url, sheet.href ?? location.href).href,
          weight,
        });
      }
    }
    const candidates: Record<string, string> = {
      "system-ui": "system-ui",
      "sans-serif": "sans-serif",
    };
    for (const [name, family] of [
      ["Space Grotesk", "Space Grotesk Variable"],
      ["Inter", "Inter Variable"],
    ] as const) {
      const file = files.get(family);
      if (!file) throw new Error(`no @font-face for ${family}`);
      const face = new FontFace(`Test ${name}`, `url(${file.url})`, {
        weight: file.weight,
      });
      document.fonts.add(await face.load());
      candidates[name] = `"Test ${name}"`;
    }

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
      for (const [name, family] of Object.entries(candidates)) {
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
  }, selector);
}

/** Whether a worker cache holds the marker its precache writes last (all files stored). */
async function hasCompleteCache(page: Page): Promise<boolean> {
  return page.evaluate(async () => {
    for (const name of await caches.keys()) {
      if (await (await caches.open(name)).match("/porch-cache-complete")) return true;
    }
    return false;
  });
}
