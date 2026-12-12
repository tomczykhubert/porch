// Bundles the client into internal/assets/dist, which the Go binary embeds.
// `node build.mjs` builds once (minified); `node build.mjs --watch` rebuilds on change.
import * as esbuild from "esbuild";

const watch = process.argv.includes("--watch");

/** @type {esbuild.BuildOptions} */
const options = {
  entryPoints: ["src/main.ts", "src/page.css", "src/sw.ts"],
  outdir: "../internal/assets/dist",
  bundle: true,
  // Fonts imported by page.css are copied next to it, named by their content.
  loader: { ".woff2": "file" },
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
