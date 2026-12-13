import { expect, type Locator, type Page, test } from "@playwright/test";

// How an app's icon is drawn (docs/design.md §8): a logo whole and on its own on the tinted tile,
// the initial on a square of the tile's colour. "Photos" (a plain tile) and "Library" (a widget
// tile) have a logo, icons/logo.svg, which fills its canvas so a clipped corner would show;
// "Films" has none.

const TRANSPARENT = "rgba(0, 0, 0, 0)";

const tileIcon = (page: Page, name: string) =>
  page
    .locator(".tile")
    .filter({ has: page.locator(".tile-name", { hasText: name }) })
    .locator(".tile-icon");

/** What the test checks of an icon, as the browser draws it. */
async function look(icon: Locator) {
  return icon.evaluate((el) => {
    const style = getComputedStyle(el);
    const box = el.getBoundingClientRect();
    return {
      background: style.backgroundColor,
      radius: style.borderRadius,
      fit: style.objectFit,
      padding: style.padding,
      size: `${box.width}×${box.height}`,
    };
  });
}

/** The tile's colour (--tile-color) as the browser computes a background in it. */
async function tileColor(icon: Locator): Promise<string> {
  return icon.evaluate((el) => {
    const probe = document.createElement("span");
    probe.style.background = getComputedStyle(el).getPropertyValue("--tile-color");
    document.body.append(probe);
    const color = getComputedStyle(probe).backgroundColor;
    probe.remove();
    return color;
  });
}

// A widget tile on a phone is the case to watch: its icon has its own phone rule.
for (const { name, width } of [
  { name: "Photos", width: 1280 },
  { name: "Library", width: 390 },
]) {
  test(`${name}'s logo is drawn whole with no square behind it, ${width} px wide`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height: 900 });
    await page.goto("/");
    expect(await look(tileIcon(page, name))).toEqual({
      background: TRANSPARENT,
      radius: "0px",
      fit: "contain",
      padding: "2px",
      size: "48×48",
    });
  });
}

for (const { width, radius } of [
  { width: 1280, radius: "14px" },
  { width: 390, radius: "12px" },
]) {
  test(`an app without a logo shows its initial on a square of its colour, ${width} px wide`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height: 900 });
    await page.goto("/");
    const films = tileIcon(page, "Films");
    await expect(films).toHaveText("F");
    const { background, radius: drawn } = await look(films);
    expect(background).toBe(await tileColor(films));
    expect(drawn).toBe(radius);
  });
}

test("in the palette, a logo has no rounded clip and an initial keeps its colour", async ({
  page,
}) => {
  await page.goto("/");
  await page.keyboard.type("fil"); // Films, and Photos by its description
  const row = (name: string) =>
    page
      .locator("dialog.palette .palette-row")
      .filter({ has: page.locator(".palette-name", { hasText: name }) })
      .locator(".palette-icon");
  const logo = await look(row("Photos"));
  expect(logo).toMatchObject({
    background: TRANSPARENT,
    radius: "0px",
    fit: "contain",
    padding: "2px",
  });
  expect((await look(row("Films"))).background).not.toBe(TRANSPARENT);
});
