// Renders the logo's two PNG icons from the SVGs of the same name, with Playwright's Chromium
// (`npx playwright install chromium`; another Chromium version may differ by a pixel). Run from
// web/: `node logo/render.mjs`, then commit the PNGs.
import { fileURLToPath } from "node:url";
import { chromium } from "@playwright/test";

const icons = [
  ["favicon-32", 32],
  ["apple-touch-icon", 180],
];

const browser = await chromium.launch();
for (const [name, size] of icons) {
  const page = await browser.newPage({ viewport: { width: size, height: size } });
  await page.goto(new URL(`${name}.svg`, import.meta.url).href);
  await page.screenshot({
    path: fileURLToPath(new URL(`${name}.png`, import.meta.url)),
    omitBackground: true,
  });
}
await browser.close();
