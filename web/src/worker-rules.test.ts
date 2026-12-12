import { describe, expect, it } from "vitest";
import { pageKey, type Route, routeOf, staleCaches, storable, storablePage } from "./worker-rules";

const origin = "https://porch.example";
const precache = ["/assets/main.js?v=1", "/assets/fonts/i-1.woff2"];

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
    { name: "a precached file", request: get("/assets/main.js?v=1"), route: "cached-file" },
    {
      name: "a versioned file of another build",
      request: get("/assets/main.js?v=2"),
      route: "cached-file",
    },
    { name: "a versioned icon", request: get("/icons/films.png?v=9"), route: "cached-file" },
    { name: "a precached font", request: get("/assets/fonts/i-1.woff2"), route: "cached-file" },
    {
      name: "an unversioned file (an old page)",
      request: get("/assets/main.js"),
      route: "network",
    },
    { name: "data", request: get("/api/weather"), route: "network" },
    { name: "a POST", request: { ...get("/"), method: "POST" }, route: "network" },
    {
      name: "an app on another origin",
      request: get("https://films.example.com/", "navigate"),
      route: "network",
    },
    { name: "the worker's own script", request: get("/sw.js"), route: "network" },
  ])("$name → $route", ({ request, route }) => {
    expect(routeOf(request, origin, precache)).toBe(route);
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
