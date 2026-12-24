import { describe, expect, it } from "vitest";
import {
  iconURLs,
  pageKey,
  type Route,
  routeOf,
  staleCaches,
  storable,
  storablePage,
} from "./worker-rules";

const origin = "https://porch.example";

describe("routeOf", () => {
  const get = (path: string, mode: RequestMode = "no-cors") => ({
    url: new URL(path, origin).href,
    method: "GET",
    mode,
  });

  it.each<{
    name: string;
    request: { url: string; method: string; mode: RequestMode };
    route: Route;
  }>([
    { name: "the page", request: get("/", "navigate"), route: "page" },
    {
      name: "the page with a query and a tab",
      request: get("/?x=1#tab-home", "navigate"),
      route: "page",
    },
    {
      name: "a navigation to anything else",
      request: get("/api/status", "navigate"),
      route: "network",
    },
    { name: "a versioned file", request: get("/assets/main.js?v=1"), route: "cached-file" },
    {
      name: "a versioned file of another build",
      request: get("/assets/main.js?v=2"),
      route: "cached-file",
    },
    { name: "a versioned icon", request: get("/icons/films.png?v=9"), route: "cached-file" },
    {
      name: "a font, precached or not",
      request: get("/assets/fonts/inter-greek-1.woff2"),
      route: "cached-file",
    },
    {
      name: "a font on another origin",
      request: get("https://fonts.example.com/assets/fonts/inter-greek-1.woff2"),
      route: "network",
    },
    {
      name: "an unversioned file (an old page)",
      request: get("/assets/main.js"),
      route: "network",
    },
    { name: "data", request: get("/api/weather"), route: "network" },
    { name: "notifications", request: get("/api/notifications"), route: "network" },
    {
      name: "one widget's figures, asked for by its key",
      request: get("/api/widgets?key=0123456789ab"),
      route: "network",
    },
    {
      name: "the rest of one widget's menu",
      request: get("/api/widgets?key=0123456789ab&menu=1"),
      route: "network",
    },
    { name: "a POST", request: { ...get("/"), method: "POST" }, route: "network" },
    {
      name: "an app on another origin",
      request: get("https://films.example.com/", "navigate"),
      route: "network",
    },
    { name: "the worker's own script", request: get("/sw.js"), route: "network" },
  ])("$name → $route", ({ request, route }) => {
    expect(routeOf(request, origin)).toBe(route);
  });
});

describe("pageKey", () => {
  it("is the page's address without query or fragment, so every visit finds the same entry", () => {
    expect(pageKey("https://porch.example/?a=1#x")).toBe("https://porch.example/");
  });
});

describe("storable", () => {
  it.each<{
    name: string;
    response: { status: number; type: ResponseType; redirected: boolean };
    ok: boolean;
  }>([
    {
      name: "a plain success",
      response: { status: 200, type: "basic", redirected: false },
      ok: true,
    },
    {
      name: "a success after a redirect",
      response: { status: 200, type: "basic", redirected: true },
      ok: false,
    },
    {
      name: "a login redirect",
      response: { status: 0, type: "opaqueredirect", redirected: false },
      ok: false,
    },
    { name: "a 401", response: { status: 401, type: "basic", redirected: false }, ok: false },
    { name: "a 302", response: { status: 302, type: "basic", redirected: false }, ok: false },
    {
      name: "a cross-origin answer",
      response: { status: 200, type: "cors", redirected: false },
      ok: false,
    },
  ])("$name: $ok", ({ response, ok }) => {
    expect(storable(response)).toBe(ok);
  });
});

describe("staleCaches", () => {
  it("names Porch's caches of other versions and never anyone else's", () => {
    expect(staleCaches(["porch-a", "porch-b", "other"], "porch-b")).toEqual(["porch-a"]);
  });
});

describe("storablePage", () => {
  const page = (status: number, version: string | null) => ({
    status,
    type: "basic" as ResponseType,
    redirected: false,
    headers: new Headers(version === null ? {} : { "Porch-Version": version }),
  });

  it.each([
    { name: "a page of this version", response: page(200, "abc"), ok: true },
    {
      name: "a page of another build, which links files this cache lacks",
      response: page(200, "new"),
      ok: false,
    },
    { name: "a page without a version (a proxy's own page)", response: page(200, null), ok: false },
    { name: "a login redirect, even of this version", response: page(302, "abc"), ok: false },
  ])("$name: $ok", ({ response, ok }) => {
    expect(storablePage(response, "abc")).toBe(ok);
  });
});

describe("iconURLs", () => {
  it.each<{ name: string; html: string; urls: string[] }>([
    {
      name: "a tile's image",
      html: '<img class="tile-icon" src="/icons/films.png?v=9a" alt="">',
      urls: ["/icons/films.png?v=9a"],
    },
    {
      name: "an icon only the boot data names (a site in the palette)",
      html: '<script type="application/json">{"search":[{"iconUrl":"/icons/shop.svg?v=1f"}]}</script>',
      urls: ["/icons/shop.svg?v=1f"],
    },
    {
      name: "the same icon in an image and in the boot data, once",
      html: '<img src="/icons/a_b-1.svg?v=2c"><script>{"iconUrl":"/icons/a_b-1.svg?v=2c"}</script>',
      urls: ["/icons/a_b-1.svg?v=2c"],
    },
    {
      name: "two icons, in the order the page names them",
      html: '<img src="/icons/b.svg?v=1"><img src="/icons/a.png?v=2">',
      urls: ["/icons/b.svg?v=1", "/icons/a.png?v=2"],
    },
    {
      name: "an address of another host in a description",
      html: "<span>see https://other.example/icons/a.svg?v=1f</span>",
      urls: [],
    },
    {
      name: "an address in a description's text",
      html: "<span>/icons/x.svg?v=abc</span>",
      urls: [],
    },
    {
      name: "a quoted address in a description, as the boot data escapes it",
      html: String.raw`{"description":"say \"/icons/x.svg?v=abc\""}`,
      urls: [],
    },
    {
      name: "a quoted address in a description, as the page's text escapes it",
      html: "<span>say &#34;/icons/x.svg?v=abc&#34;</span>",
      urls: [],
    },
    { name: "an icon without a version", html: '<img src="/icons/a.svg">', urls: [] },
    { name: "a versioned client file", html: '<link href="/assets/page.css?v=3d">', urls: [] },
    { name: "a page without icons", html: "<p>Porch</p>", urls: [] },
  ])("$name", ({ html, urls }) => {
    expect(iconURLs(html)).toEqual(urls);
  });
});
