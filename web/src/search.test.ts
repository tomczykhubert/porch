import { describe, expect, it } from "vitest";
import type { SearchItem } from "./generated/api";
import {
  bestMatch,
  fold,
  type Match,
  pastedQuery,
  Rank,
  search,
  shownAddress,
  typedAddress,
  webAddress,
  webSearchURL,
} from "./search";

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

describe("search for tabs", () => {
  const items = [
    item("Zdjęcia", "#tab-zdjęcia", "", "tab"),
    item("Server room", "#tab-server-room", "", "tab"),
    item("Server console", "https://console.example.com"),
  ];

  it.each([
    ["serv", ["Server room", "Server console"]],
    ["zdjecia", ["Zdjęcia"]],
    ["ROOM", ["Server room"]],
  ])("finds %j by name, with the other results, folded", (query, want) => {
    expect(names(items, query)).toEqual(want);
  });

  it.each(["tab", "#", "tab-server", "zdjęcia"])(
    "does not match the fragment a tab links to when %j is typed",
    (query) => {
      const matched = search(items, query).filter((m) => m.item.kind === "tab");
      expect(matched.map((m) => m.field)).not.toContain("address");
    },
  );
});

describe("search by group", () => {
  const inGroup = (name: string, group: string, kind = "app"): SearchItem => ({
    ...item(name, `https://${name.toLowerCase()}.example.com`, "", kind),
    group,
  });
  const items = [
    inGroup("Dom", "", "tab"),
    inGroup("Lights", "Dom"),
    inGroup("Heating", "Dom"),
    inGroup("Domoticz", "Server"),
    inGroup("Grafana", "Home server"),
    inGroup("Tuner", "TV"),
    inGroup("Shop", "", "site"),
  ];
  const ranked = (query: string) => search(items, query).map((m) => [m.item.name, m.rank]);

  it("lists a group's apps below every other match, the tab and an app's name first", () => {
    expect(ranked("dom")).toEqual([
      ["Dom", Rank.NamePrefix],
      ["Domoticz", Rank.NamePrefix],
      ["Lights", Rank.InGroup],
      ["Heating", Rank.InGroup],
    ]);
  });

  it("keeps the tie rule: the tab wins over an app of the same rank", () => {
    const place = (m: Match) => ["tab", "app", "site"].indexOf(m.item.kind);
    expect(bestMatch(search(items, "dom"), place)?.item.kind).toBe("tab");
  });

  it("matches the start of a word in the group's name, folded", () => {
    expect(ranked("SERV")).toEqual([
      ["Domoticz", Rank.InGroup],
      ["Grafana", Rank.InGroup],
    ]);
    expect(names([inGroup("Lampa", "Światło")], "swiat")).toEqual(["Lampa"]);
  });

  it("needs three characters, or the group's whole name", () => {
    expect(names(items, "do")).toEqual(["Dom", "Domoticz"]);
    expect(names(items, "tv")).toEqual(["Tuner"]);
    expect(names(items, "ser")).toEqual(["Domoticz", "Grafana"]);
  });

  it("does not match inside a word, nor a site", () => {
    expect(names(items, "erver")).toEqual([]);
    expect(names([inGroup("Shop", "Stores", "site")], "stores")).toEqual([]);
  });

  it("highlights nothing in the row", () => {
    const m = search(items, "dom").find((m) => m.field === "group");
    expect([m?.start, m?.end]).toEqual([0, 0]);
  });
});

describe("bestMatch", () => {
  const kinds = ["tab", "app", "site"];
  const place = (m: Match) => kinds.indexOf(m.item.kind);
  const items = [
    item("Smart home", "#tab-smart-home", "", "tab"),
    item("Media", "#tab-media", "", "tab"),
    item("Home Assistant", "https://ha.example.com"),
    item("Media", "https://media.example.com"),
    item("Shop home", "https://shop.example.com", "", "site"),
  ];
  const best = (query: string) => {
    const m = bestMatch(search(items, query), place);
    return m && `${m.item.kind} ${m.item.name}`;
  };

  it.each([
    ["home", "app Home Assistant"], // a name prefix beats a word prefix in an earlier group
    ["media", "tab Media"], // equal rank: the earlier group
    ["smart", "tab Smart home"],
    ["shop", "site Shop home"],
    ["zzz", undefined],
  ])("for %j takes %j", (query, want) => {
    expect(best(query)).toBe(want);
  });
});

describe("search without diacritics", () => {
  const items = [
    item("Zdjęcia", "https://photos.example.com"),
    item("Tłumacz", "https://translate.example.com"),
    item("Urząd", "https://office.example.com"),
    item("Książki", "https://books.example.com"),
  ];

  it.each([
    ["zdjecia", "Zdjęcia"],
    ["tlumacz", "Tłumacz"],
    ["urzad", "Urząd"],
    ["ksiazki", "Książki"],
    ["KSIĄŻKI", "Książki"],
  ])("%s finds %s", (query, want) => {
    expect(names(items, query)).toEqual([want]);
  });
});

describe("fold", () => {
  it.each([
    ["Zdjęcia", "zdjecia"],
    ["ŁÓDŹ", "lodz"],
    ["Ærøskøbing", "aeroskobing"],
    ["Đakovo", "dakovo"],
    ["Þórshöfn", "thorshofn"],
    ["İstanbul", "istanbul"],
    ["Œuvre", "oeuvre"],
    ["Ελληνικά", "ελληνικα"],
    ["कुछ", "कुछ"], // the vowel sign is a combining mark but not an accent
  ])("%s → %s", (text, want) => expect(fold(text).text).toBe(want));
});

describe("highlight", () => {
  it("marks the matched part of the original text", () => {
    const [m] = search([item("Home Assistant", "https://ha.example.com")], "assi");
    expect(m && "Home Assistant".slice(m.start, m.end)).toBe("Assi");
  });

  it("marks the original letters of a match typed without diacritics", () => {
    const [m] = search([item("Tłumacz", "https://translate.example.com")], "tlum");
    expect(m && "Tłumacz".slice(m.start, m.end)).toBe("Tłum");
  });

  it("maps back across a character that folds to two", () => {
    const f = fold("Straße");
    expect(f.text).toBe("strasse");
    expect(f.original(4, 7)).toEqual([4, 6]); // "sse" → "ße"
    expect(f.original(4, 5)).toEqual([4, 5]); // half of "ß" still marks all of it
  });

  it("keeps a combining mark with its letter", () => {
    // "e" followed by U+0328 COMBINING OGONEK, as some systems store "ę"; the mark folds to nothing.
    const f = fold("Zdje\u0328cia");
    expect(f.text).toBe("zdjecia");
    expect(f.original(2, 4)).toEqual([2, 5]); // "je" → "je" and its ogonek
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

describe("webAddress", () => {
  it.each([
    ["https://pve.example.com:8006/#v1", "pve.example.com:8006"],
    ["HTTP://nas.lan", "nas.lan"],
    ["javascript:alert(1)", undefined],
    ["data:text/html,x", undefined],
    ["not an address", undefined],
    ["", undefined],
  ])("%j → %s", (address, host) => expect(webAddress(address)?.host).toBe(host));
});

describe("typedAddress", () => {
  it.each([
    ["example.com", "https://example.com"],
    ["  example.com/wiki?page=1  ", "https://example.com/wiki?page=1"],
    ["https://example.com/path", "https://example.com/path"],
    ["HTTP://Example.COM", "HTTP://Example.COM"],
    ["app.exa", "https://app.exa"], // half-typed, still an address
    ["192.168.1.1", "https://192.168.1.1"],
    ["192.168.1.1:8080/admin", "https://192.168.1.1:8080/admin"],
    ["[::1]:8080", "https://[::1]:8080"],
    ["nas:5000", "https://nas:5000"],
    ["localhost", "https://localhost"],
    ["localhost:3000", "https://localhost:3000"],
    ["zdjęcia.pl", "https://zdjęcia.pl"],
  ])("%j → %s", (query, want) => expect(typedAddress(query)).toBe(want));

  it.each([
    "",
    "photos",
    "polka & co",
    "foo bar.com",
    "1.2.3", // a version, not an address
    "300.1.1.1",
    "e.g",
    "user@example.com",
    "nas:",
    "javascript:alert(1)",
    "ftp://example.com",
    "https://",
    // Shaped like an address, but the browser refuses it: a Visit row would lead nowhere.
    "localhost:99999",
    "https://localhost:99999",
    "[::1::2]",
  ])("%j is not an address", (query) => expect(typedAddress(query)).toBeUndefined());
});

describe("pastedQuery", () => {
  it.each([
    ["plain text", "photos", "photos"],
    ["its ends trimmed", "  photos \n", "photos"],
    ["a line break between words", "one\ntwo", "one two"],
    ["Windows line breaks", "one\r\ntwo", "one two"],
    ["tabs and runs of spaces", "one\t\t two   three", "one two three"],
    ["blank lines around a link", "\n\nhttps://example.com/a\n\n", "https://example.com/a"],
    ["a no-break space", "one\u00a0two", "one two"],
    ["only whitespace", " \n\t ", ""],
    ["nothing", "", ""],
  ])("%s", (_name, pasted, want) => {
    expect(pastedQuery(pasted)).toBe(want);
  });
});
