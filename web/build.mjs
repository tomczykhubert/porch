// Bundles the client into internal/assets/dist, which the Go binary embeds.
// `node build.mjs` builds once (minified); `node build.mjs --watch` rebuilds on change.
import * as esbuild from "esbuild";

const watch = process.argv.includes("--watch");

/** @type {esbuild.BuildOptions} */
const options = {
  entryPoints: [
    { in: "src/main.ts", out: "main" },
    { in: "src/page.css", out: "page" },
    { in: "src/sw.ts", out: "sw" },
    // The icons the page's head links (web/logo), copied as they are.
    { in: "logo/favicon.svg", out: "favicon" },
    { in: "logo/favicon-32.png", out: "favicon-32" },
    { in: "logo/apple-touch-icon.png", out: "apple-touch-icon" },
    // The built-in wallpapers (web/wallpaper), copied as they are.
    { in: "wallpaper/wallpaper-light.jpg", out: "wallpaper-light" },
    { in: "wallpaper/wallpaper-dark.jpg", out: "wallpaper-dark" },
  ],
  outdir: "../internal/assets/dist",
  bundle: true,
  // Fonts the stylesheets import are copied next to it, named by their content.
  // .svg, .png and .jpg are copied as they are, for the entry points above. Any image a
  // stylesheet references with url() would also land under assetNames' fonts/ path and be treated as
  // a font, so give such an image its own loader and path first.
  loader: { ".woff2": "file", ".svg": "copy", ".png": "copy", ".jpg": "copy" },
  assetNames: "fonts/[name]-[hash]",
  format: "esm",
  target: ["es2022", "safari16"],
  minify: !watch,
  sourcemap: watch ? "inline" : false,
  metafile: true,
  logLevel: "info",
};

if (watch) {
  const ctx = await esbuild.context(options);
  await ctx.watch();
} else {
  const result = await esbuild.build(options);
  console.log(await esbuild.analyzeMetafile(result.metafile));
}
