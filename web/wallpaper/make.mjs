// Draws Porch's built-in wallpapers in a canvas, with Playwright's Chromium: hills at dawn for the
// light theme and hills at night, under stars, for the dark one. Run from web/:
// `node wallpaper/make.mjs`, then commit the JPEGs and run TestWallpaperContrast.
import { writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { chromium } from "@playwright/test";

// Sharp at 1:1 on a 2560 px wide screen; under the scrim a quality of 0.7 shows no blocks.
const WIDTH = 2560;
const HEIGHT = 1600;
const QUALITY = 0.7;
const SEED = 7;

// The hills, back to front, in both scenes; each scene colours them.
const RIDGES = [
  { base: 0.66, height: 0.2, rough: 1.1 },
  { base: 0.74, height: 0.2, rough: 1.0 },
  { base: 0.84, height: 0.22, rough: 0.9 },
  { base: 0.97, height: 0.24, rough: 0.8 },
];
const coloured = (colours) => RIDGES.map((ridge, i) => ({ ...ridge, ...colours[i] }));

const light = {
  sky: [
    [0, "#9fb4d8"],
    [0.35, "#c9c3e0"],
    [0.62, "#f3d2c4"],
    [0.78, "#f7e1c8"],
  ],
  // The light of a sun just below the hills: a glow, with no disc.
  glow: { x: 0.6, y: 0.5, radius: 0.42, color: [255, 236, 205, 0.85] },
  ridges: coloured([
    { top: "#b9b3d6", bottom: "#cbbfd8" },
    { top: "#9c97c4", bottom: "#b3a9cc" },
    { top: "#7c7bb0", bottom: "#958fbd" },
    { top: "#5f6596", bottom: "#6f6f9f" },
  ]),
  haze: [250, 228, 215, 0.35],
};

const dark = {
  sky: [
    [0, "#05070f"],
    [0.4, "#0d1430"],
    [0.66, "#1d2550"],
    [0.8, "#2a2c5a"],
  ],
  stars: 900,
  ridges: coloured([
    { top: "#232a52", bottom: "#1b2045" },
    { top: "#181d3d", bottom: "#141834" },
    { top: "#10142c", bottom: "#0c0f22" },
    { top: "#090b19", bottom: "#06070f" },
  ]),
  haze: [60, 70, 130, 0.25],
};

const browser = await chromium.launch();
const page = await browser.newPage();
// The page gets the drawing functions as a script: page.evaluate sends only the one it calls.
await page.addScriptTag({
  content: [draw, random, rgba, drawSky, drawStars, drawGlow, drawRidge, ridgeLine, addGrain]
    .map(String)
    .join("\n"),
});
for (const [name, scene] of [
  ["wallpaper-light", light],
  ["wallpaper-dark", dark],
]) {
  const url = await page.evaluate((options) => draw(options), {
    ...scene,
    width: WIDTH,
    height: HEIGHT,
    quality: QUALITY,
    seed: SEED,
  });
  const file = fileURLToPath(new URL(`${name}.jpg`, import.meta.url));
  writeFileSync(file, Buffer.from(url.split(",")[1], "base64"));
  console.log(file);
}
await browser.close();

/**
 * Runs in the page and returns the JPEG as a data URL. Sizes are fractions of the width or height,
 * so any size draws one scene. One random sequence feeds every step, in this order.
 */
function draw({ width, height, quality, seed, sky, glow, ridges, stars, haze }) {
  const canvas = document.createElement("canvas");
  canvas.width = width;
  canvas.height = height;
  const g = canvas.getContext("2d");
  const rnd = random(seed);
  drawSky(g, sky);
  drawStars(g, rnd, stars ?? 0);
  if (glow) drawGlow(g, glow);
  ridges.forEach((ridge, k) => {
    drawRidge(g, rnd, ridge, k < ridges.length - 1 ? haze : undefined);
  });
  addGrain(g, rnd);
  return canvas.toDataURL("image/jpeg", quality);
}

function random(seed) {
  let s = seed;
  return () => {
    s = (s * 1664525 + 1013904223) % 4294967296;
    return s / 4294967296;
  };
}

function rgba([r, g, b, a], alpha = a) {
  return `rgba(${r},${g},${b},${alpha})`;
}

function drawSky(g, sky) {
  const fill = g.createLinearGradient(0, 0, 0, g.canvas.height);
  for (const [at, color] of sky) fill.addColorStop(at, color);
  g.fillStyle = fill;
  g.fillRect(0, 0, g.canvas.width, g.canvas.height);
}

/** Stars scale with the width, so each keeps its share of the sky at any size. */
function drawStars(g, rnd, count) {
  const { width: W, height: H } = g.canvas;
  for (let i = 0; i < count; i++) {
    const x = rnd() * W;
    const y = rnd() * H * 0.62;
    const r = ((rnd() * 1.6 + 0.3) * W) / 2880;
    g.fillStyle = `rgba(255,255,255,${0.15 + rnd() * 0.45})`;
    g.beginPath();
    g.arc(x, y, r, 0, Math.PI * 2);
    g.fill();
  }
}

function drawGlow(g, glow) {
  const { width: W, height: H } = g.canvas;
  const [x, y] = [glow.x * W, glow.y * H];
  const fill = g.createRadialGradient(x, y, 0, x, y, glow.radius * W);
  fill.addColorStop(0, rgba(glow.color));
  fill.addColorStop(1, rgba(glow.color, 0));
  g.fillStyle = fill;
  g.fillRect(0, 0, W, H);
}

/** A ridge, then the haze that lies over its foot, if any: each ridge is hazier than the next. */
function drawRidge(g, rnd, ridge, haze) {
  const { width: W, height: H } = g.canvas;
  const pts = ridgeLine(rnd, ridge.rough);
  g.beginPath();
  g.moveTo(0, H);
  pts.forEach((p, i) => {
    g.lineTo((i / (pts.length - 1)) * W, (ridge.base - p * ridge.height) * H);
  });
  g.lineTo(W, H);
  g.closePath();
  const fill = g.createLinearGradient(0, (ridge.base - ridge.height) * H, 0, H);
  fill.addColorStop(0, ridge.top);
  fill.addColorStop(1, ridge.bottom);
  g.fillStyle = fill;
  g.fill();
  if (!haze) return;
  const [top, bottom] = [(ridge.base - 0.1) * H, (ridge.base + 0.05) * H];
  const mist = g.createLinearGradient(0, top, 0, bottom);
  mist.addColorStop(0, rgba(haze, 0));
  mist.addColorStop(0.7, rgba(haze));
  mist.addColorStop(1, rgba(haze, 0));
  g.fillStyle = mist;
  g.fillRect(0, top, W, bottom - top);
}

/** A ridge's heights by midpoint displacement. */
function ridgeLine(rnd, rough) {
  const n = 1025;
  const pts = new Array(n).fill(0);
  pts[0] = rnd();
  pts[n - 1] = rnd();
  let step = n - 1;
  let amp = rough;
  while (step > 1) {
    for (let i = step / 2; i < n; i += step) {
      pts[i] = (pts[i - step / 2] + pts[i + step / 2]) / 2 + (rnd() - 0.5) * amp;
    }
    step /= 2;
    amp *= 0.52;
  }
  return pts;
}

/** Film grain, so the gradients show no bands. */
function addGrain(g, rnd) {
  const img = g.getImageData(0, 0, g.canvas.width, g.canvas.height);
  for (let i = 0; i < img.data.length; i += 4) {
    const v = (rnd() - 0.5) * 10;
    img.data[i] += v;
    img.data[i + 1] += v;
    img.data[i + 2] += v;
  }
  g.putImageData(img, 0, 0);
}
