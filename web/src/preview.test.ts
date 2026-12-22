import { describe, expect, it } from "vitest";
import type { SearchItem, WebSearch } from "./generated/api";
import { appsOn, comesTo, previewText, type Subject, tabIcons, towardsPane } from "./preview";

const app = (name: string, more: Partial<SearchItem> = {}): SearchItem => ({
  kind: "app",
  name,
  url: `https://${name.toLowerCase()}.example.com`,
  initial: name[0] ?? "",
  color: "#4250af",
  ...more,
});
const tab = (name: string, url: string): SearchItem => ({
  kind: "tab",
  name,
  url,
  initial: "",
  color: "",
});

const items = [
  tab("Home", "#tab-home"),
  tab("Server room", "#tab-server-room"),
  app("Photos", { description: "Family photos", tab: "#tab-home", group: "Media" }),
  app("Wiki", { tab: "#tab-home" }),
  app("Films", { tab: "#tab-home", group: "Media" }),
  app("Backup", { tab: "#tab-server-room", group: "Infrastructure" }),
  app("Lone", { group: "Tools" }),
  { ...app("Shop", { description: "marketplace" }), kind: "site" },
];
const web: WebSearch = {
  url: "https://www.duckduckgo.com/?q={query}",
  label: "Search with DuckDuckGo",
  initial: "D",
  color: "#de5833",
};
const named = (name: string): Subject => ({
  kind: "item",
  item: items.find((i) => i.name === name) as SearchItem,
});

describe("previewText", () => {
  it.each([
    {
      what: "an app: its description, its tab and group, its address",
      subject: named("Photos"),
      want: {
        kind: "app",
        name: "Photos",
        description: "Family photos",
        place: "Home › Media",
        address: "photos.example.com",
      },
    },
    {
      what: "an app in a group without a name: its tab alone",
      subject: named("Wiki"),
      want: {
        kind: "app",
        name: "Wiki",
        description: "",
        place: "Home",
        address: "wiki.example.com",
      },
    },
    {
      what: "an app without a tab bar: its group alone",
      subject: named("Lone"),
      want: {
        kind: "app",
        name: "Lone",
        description: "",
        place: "Tools",
        address: "lone.example.com",
      },
    },
    {
      what: "a site: no place",
      subject: named("Shop"),
      want: {
        kind: "site",
        name: "Shop",
        description: "marketplace",
        place: "",
        address: "shop.example.com",
      },
    },
    {
      what: "a tab: its groups' names, once each, in page order",
      subject: named("Home"),
      want: { kind: "tab", name: "Home", description: "Media", place: "", address: "" },
    },
    {
      what: "a typed address: its host",
      subject: { kind: "url", address: "https://news.example.com:8080/today?x=1" },
      want: {
        kind: "url",
        name: "news.example.com:8080",
        description: "Visit URL",
        place: "",
        address: "",
      },
    },
    {
      what: "a web search: the text as typed, and the engine's host",
      subject: { kind: "web", query: "Łódź  weather?" },
      want: {
        kind: "web",
        name: "Łódź  weather?",
        description: "Search with DuckDuckGo",
        place: "",
        address: "duckduckgo.com",
      },
    },
  ] as const)("$what", ({ subject, want }) => {
    expect(previewText(subject as Subject, items, web, "Visit URL")).toEqual(want);
  });
});

describe("appsOn", () => {
  it("lists a tab's apps in page order, and never a site", () => {
    const home = items[0] as SearchItem;
    expect(appsOn(home, items).map((a) => a.name)).toEqual(["Photos", "Wiki", "Films"]);
  });

  it("leaves out an app that is off the page", () => {
    const home = items[0] as SearchItem;
    const hidden = { ...app("Vault"), tab: home.url, group: "Cellar", offPage: true };
    expect(appsOn(home, [...items, hidden]).map((a) => a.name)).toEqual([
      "Photos",
      "Wiki",
      "Films",
    ]);
  });
});

describe("tabIcons", () => {
  const apps = (n: number) => Array.from({ length: n }, (_, i) => app(`App ${i}`));
  it.each([
    { apps: 0, shown: 0, more: 0 },
    { apps: 18, shown: 18, more: 0 },
    { apps: 19, shown: 17, more: 2 },
    { apps: 40, shown: 17, more: 23 },
  ])("$apps apps take $shown icons and +$more", (c) => {
    const icons = tabIcons(apps(c.apps), 18);
    expect([icons.shown.length, icons.more]).toEqual([c.shown, c.more]);
  });
});

describe("comesTo", () => {
  const photos = named("Photos");
  it.each<{ what: string; before: Subject | undefined; want: boolean }>([
    { what: "from nothing chosen (the palette just opened)", before: undefined, want: true },
    { what: "from another app", before: named("Films"), want: true },
    { what: "from the web search", before: { kind: "web", query: "pho" }, want: true },
    { what: "from itself, as a key is typed", before: photos, want: false },
  ])("comes to an app $what: $want", ({ before, want }) => {
    expect(comesTo(before, (photos as { item: SearchItem }).item)).toBe(want);
  });
});

describe("towardsPane", () => {
  it.each([
    { dx: 10, dy: 3, want: true, what: "right and a little down" },
    { dx: 5, dy: -5, want: true, what: "diagonally right and up" },
    { dx: 3, dy: 10, want: false, what: "mostly down" },
    { dx: -10, dy: 0, want: false, what: "left" },
    { dx: 0, dy: 0, want: false, what: "still" },
  ])("$what: $want", ({ dx, dy, want }) => {
    expect(towardsPane(dx, dy)).toBe(want);
  });
});
