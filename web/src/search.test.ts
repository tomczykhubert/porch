import { describe, expect, it } from "vitest";
import type { SearchItem } from "./generated/api";
import { fold, Rank, search, shownAddress, webSearchURL } from "./search";

const item = (name: string, url: string, description = "", kind = "app"): SearchItem => ({
  kind,
  name,
  url,
  description,
  initial: name[0] ?? "",
  color: "#4250af",
});

const names = (items: SearchItem[], query: string) => search(items, query).map((m) => m.item.name);

describe("search ranking", () => {
  const items = [
    item("Home Assistant", "https://ha.example.com", "Lights and heating"),
    item("Photos", "https://photos.example.com", "Family photo library"),
    item("Assist", "https://assist.example.com"),
    item("Bassist", "https://bass.example.com"),
    item("Router", "https://router.example.lan", "Assistant to the network"),
    item("Wiki", "https://wiki.example.com/assist"),
  ];

  it("orders name prefix, word prefix, in name, description, address", () => {
    expect(search(items, "assist").map((m) => [m.item.name, m.rank])).toEqual([
      ["Assist", Rank.NamePrefix],
      ["Home Assistant", Rank.WordPrefix],
      ["Bassist", Rank.InName],
      ["Router", Rank.InDescription],
      ["Wiki", Rank.InAddress],
    ]);
  });

  it("keeps the items' order within a rank", () => {
    const twins = [
      item("Photos B", "https://b.example.com"),
      item("Photos A", "https://a.example.com"),
    ];
    expect(names(twins, "photos")).toEqual(["Photos B", "Photos A"]);
  });

  it("ignores case and surrounding spaces, and finds nothing for an empty query", () => {
    expect(names(items, "  PHOTOS ")).toEqual(["Photos"]);
    expect(search(items, "   ")).toEqual([]);
  });
});

describe("search by address", () => {
  const items = [
    item("Example", "https://www.example.com/"),
    item("App", "https://app.example.lan"),
    item("Router", "http://192.168.1.1"),
  ];

  it.each([
    ["example.com", ["Example"]],
    ["https://example.com", ["Example"]],
    ["www.example.com", ["Example"]],
    ["app.example.lan", ["App"]],
    ["example", ["Example", "App"]],
    ["192.168", ["Router"]],
  ])("%s finds %j", (query, want) => {
    expect(names(items, query)).toEqual(want);
  });

  it("highlights the match in the address as shown", () => {
    const [m] = search(items, "https://app.exa");
    expect(m?.field).toBe("address");
    expect(shownAddress(m?.item.url ?? "").slice(m?.start, m?.end)).toBe("app.exa");
  });
});

describe("highlight", () => {
  it("marks the matched part of the original text", () => {
    const [m] = search([item("Home Assistant", "https://ha.example.com")], "assi");
    expect(m && "Home Assistant".slice(m.start, m.end)).toBe("Assi");
  });

  it("maps back across a character that folds to two", () => {
    // "İ" lower-cases to "i" plus a combining dot: two code units from one character.
    const f = fold("İstanbul");
    expect(f.text.length).toBe("İstanbul".length + 1);
    expect(f.original(3, 6)).toEqual([2, 5]); // "tan"
    expect(f.original(0, 1)).toEqual([0, 1]); // half of "İ" still marks all of it
  });
});

describe("shownAddress", () => {
  it.each([
    ["https://www.example.com/", "example.com"],
    ["http://192.168.1.1:8080", "192.168.1.1:8080"],
    ["https://wiki.example.com/page/", "wiki.example.com/page"],
  ])("%s → %s", (url, want) => expect(shownAddress(url)).toBe(want));
});

describe("webSearchURL", () => {
  it.each([
    ["https://duckduckgo.com/?q={query}", "polka", "https://duckduckgo.com/?q=polka"],
    // The typed text goes as typed: not folded, not corrected.
    ["https://duckduckgo.com/?q={query}", "półka", "https://duckduckgo.com/?q=p%C3%B3%C5%82ka"],
    [
      "https://duckduckgo.com/?q={query}",
      "a&b=c #1 ?/+",
      "https://duckduckgo.com/?q=a%26b%3Dc%20%231%20%3F%2F%2B",
    ],
    [
      "https://find.example.com/{query}/?again={query}",
      "x y",
      "https://find.example.com/x%20y/?again=x%20y",
    ],
  ])("%s with %j → %s", (template, query, want) => {
    expect(webSearchURL(template, query)).toBe(want);
  });
});
