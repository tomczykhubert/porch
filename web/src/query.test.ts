import { describe, expect, it } from "vitest";
import { groupNames } from "./browse";
import type { SearchItem } from "./generated/api";
import {
  accept,
  keeps,
  listing,
  parseQuery,
  type QueryContext,
  qualifierText,
  type Suggestion,
  suggest,
} from "./query";

const item = (name: string, more: Partial<SearchItem> = {}): SearchItem => ({
  kind: "app",
  name,
  url: `https://${name.toLowerCase()}.example.com`,
  initial: name[0] ?? "",
  color: "#4250af",
  ...more,
});

// The page's order: tabs, then each tab's groups, then sites. Media is on both tabs.
const items = [
  item("Dom", { kind: "tab", url: "#tab-dom" }),
  item("Piwnica", { kind: "tab", url: "#tab-piwnica" }),
  item("Films", { tab: "#tab-dom", group: "Media", statusKey: "f" }),
  item("Lights", { tab: "#tab-dom", group: "Smart home", statusKey: "l" }),
  item("Notes", { tab: "#tab-dom" }),
  item("Vault", { tab: "#tab-dom", group: "Media", offPage: true }),
  item("Radio", { tab: "#tab-piwnica", group: "Media" }),
  item("Wine", { tab: "#tab-piwnica", group: "Media server" }),
  item("Śpiwór", { tab: "#tab-piwnica", group: "Łódź" }),
  item("Shop", { kind: "site" }),
];

const context = (down: string[] = ["Lights"], list = items): QueryContext => ({
  items: list,
  tabs: new Map(list.filter((i) => i.kind === "tab").map((i) => [i.url, i.name])),
  groups: groupNames(list, "Apps"),
  unnamed: "Apps",
  statusOf: (i) => (i.statusKey ? (down.includes(i.name) ? "down" : "up") : undefined),
});

const kept = (value: string, ctx = context()) =>
  items.filter(keeps(parseQuery(value), ctx)).map((i) => i.name);

describe("parseQuery", () => {
  it.each([
    ["films", "films", []],
    ["localhost:3000", "localhost:3000", []],
    ["https://group.example.com", "https://group.example.com", []],
    ["status:down", "status:down", []],
    ["xgroup:media", "xgroup:media", []],
    ["is:hidden", "", [["is", "hidden"]]],
    ["IS:Hidden films", "films", [["is", "Hidden"]]],
    ["films Group:Media", "films", [["group", "Media"]]],
    ["group:", "", [["group", ""]]],
    ['group:"Smart home" lights', "lights", [["group", "Smart home"]]],
    ['group:"Smart ho', "", [["group", "Smart ho"]]],
    ["tab:80", "", [["tab", "80"]]],
    ['group:"a"is:down', "", [["group", 'a"is:down']]],
    ['group:"Dad"s apps" films', "films", [["group", 'Dad"s apps']]],
    ['group:"a" "b"', '"b"', [["group", "a"]]],
    [
      "group:media group:radio",
      "",
      [
        ["group", "media"],
        ["group", "radio"],
      ],
    ],
  ])("%j is the text %j and the qualifiers %j", (value, text, qualifiers) => {
    const query = parseQuery(value);
    expect(query.text).toBe(text);
    expect(query.qualifiers.map((q) => [q.key, q.value])).toEqual(qualifiers);
  });

  it("folds a value as search folds the names", () => {
    expect(parseQuery("group:ŁÓDŹ").qualifiers[0]?.folded).toBe("lodz");
  });
});

describe("keeps", () => {
  it.each([
    ["is:hidden", ["Vault"]],
    ["is:down", ["Lights"]],
    ["group:media", ["Films", "Vault", "Radio"]],
    ["group:med", ["Films", "Vault", "Radio", "Wine"]],
    ["group:server", ["Wine"]],
    ["group:home", ["Lights"]],
    ["group:lodz", ["Śpiwór"]],
    ["group:apps", ["Notes"]],
    ["tab:dom", ["Films", "Lights", "Notes", "Vault"]],
    ["tab:piwnica group:media", ["Radio"]],
    ["group:media group:radio", []],
    ["group:media is:hidden", ["Vault"]],
    ["group:nothing", []],
    ["tab:80", []],
    ["group:", ["Films", "Lights", "Notes", "Vault", "Radio", "Wine", "Śpiwór"]],
  ])("%j keeps %j and no tab or site", (value, want) => {
    expect(kept(value)).toEqual(want);
  });

  it("keeps the apps down by their latest status", () => {
    expect(kept("is:down", context(["Films", "Lights"]))).toEqual(["Films", "Lights"]);
    expect(kept("is:down", context([]))).toEqual([]);
  });
});

/** The suggestions at the end of the value, as the rows show them. */
const shown = (value: string, ctx = context()) =>
  suggest(value, value.length, ctx).map(qualifierText);

describe("suggest", () => {
  it.each([
    ["i", []],
    ["is", ["is:hidden", "is:down"]],
    ["IS", ["is:hidden", "is:down"]],
    ["gr", ["group:"]],
    ["grou", ["group:"]],
    ["ta", ["tab:"]],
    ["films ta", ["tab:"]],
    ["tabs", []],
    [
      "group:",
      ["group:Media", 'group:"Smart home"', "group:Apps", 'group:"Media server"', "group:Łódź"],
    ],
    ["group:me", ["group:Media", 'group:"Media server"']],
    ["group:media", ['group:"Media server"']],
    ["group:lo", ["group:Łódź"]],
    ['group:"smart ', ['group:"Smart home"']],
    ["tab:", ["tab:Dom", "tab:Piwnica"]],
    ["tab:dom", []],
    ["is:", ["is:hidden", "is:down"]],
    ["is:hidden", []],
    ["group:xyz", []],
    ["films ", []],
  ])("%j suggests %j", (value, want) => {
    expect(shown(value)).toEqual(want);
  });

  it.each([
    ["no tab: with one tab", "ta", context(["Lights"], items.slice(2))],
    ["no is:down when no app is down", "is:d", context([])],
    ["no is:hidden without apps off the page", "is:h", context(["Lights"], items.slice(0, 5))],
  ])("suggests nothing that keeps nothing: %s", (_, value, ctx) => {
    expect(shown(value, ctx)).toEqual([]);
  });

  it("suggests only the values that keep an app with the other qualifiers", () => {
    expect(shown("tab:piwnica group:")).toEqual([
      "group:Media",
      'group:"Media server"',
      "group:Łódź",
    ]);
    expect(shown("is:hidden tab:")).toEqual(["tab:Dom"]);
  });

  it("suggests for the word that ends at the caret, not the one at the end", () => {
    const value = "gr films";
    expect(suggest(value, 2, context()).map(qualifierText)).toEqual(["group:"]);
    expect(suggest(value, 1, context())).toEqual([]);
  });

  it.each([
    ["gr", false],
    ["is", false],
    ["group:", true],
    ["group:me", true],
    ["group:media", false],
  ])("after %j the first suggestion completes the value: %s", (value, completes) => {
    expect(suggest(value, value.length, context())[0]?.completes).toBe(completes);
  });
});

describe("listing", () => {
  const names = (value: string) =>
    listing(value, value.length, context()).matches.map((m) => m.item.name);

  it.each([
    ["films", ["Films"]],
    ["", ["Films", "Lights", "Notes", "Vault", "Radio", "Wine", "Śpiwór", "Shop"]],
    ["is:hidden", ["Vault"]],
    ["lig tab:dom", ["Lights"]],
  ])("%j lists %j", (value, want) => {
    expect(names(value)).toEqual(want);
  });

  it.each([
    ["localhost:3000", "localhost:3000"],
    ["group:media localhost:3000", ""],
  ])("%j offers the typed rows for %j", (value, typed) => {
    expect(listing(value, value.length, context()).typed).toBe(typed);
  });

  it.each([
    ["group:nothing", true],
    ["group:", false],
    ["is:hidden gr", false], // nothing kept, but a suggestion
    ["nothing", false], // no qualifier: the web search is still offered
  ])("%j says that no app matches: %s", (value, none) => {
    expect(listing(value, value.length, context()).none).toBe(none);
  });

  it.each([
    ["group:media", "group:Media"],
    ["tab:DOM", "tab:Dom"],
    ["is:hidden", "is:hidden"],
    ["group:me", undefined],
    ["media", undefined],
  ])("at the end of %j, Tab without a chosen row would accept %j", (value, want) => {
    const whole = listing(value, value.length, context()).whole;
    expect(whole && qualifierText(whole)).toBe(want);
  });
});

describe("accept", () => {
  const group: Suggestion = { key: "group", completes: false };
  const media: Suggestion = { key: "group", value: "Media", completes: true };
  const smart: Suggestion = { key: "group", value: "Smart home", completes: true };
  const hidden: Suggestion = { key: "is", value: "hidden", completes: false };
  const dad: Suggestion = { key: "group", value: 'Dad"s apps', completes: true };
  const quoted: Suggestion = { key: "group", value: '"Quoted', completes: true };

  it.each([
    ["gr", 2, group, "group:", 6],
    ["films gr", 8, group, "films group:", 12],
    ["group:me", 8, media, "group:Media ", 12],
    ["group:me films", 8, media, "group:Media films", 12],
    ["group:sm", 8, smart, 'group:"Smart home" ', 19],
    ['group:"sm', 9, smart, 'group:"Smart home" ', 19],
    ["is", 2, hidden, "is:hidden ", 10],
    ["", 0, hidden, "is:hidden ", 10],
    ["group:da", 8, dad, 'group:"Dad"s apps" ', 19],
    ["group:qu", 8, quoted, 'group:""Quoted" ', 16],
  ])("%j with the caret at %d becomes %j, the caret at %d", (value, caret, s, want, wantCaret) => {
    expect(accept(value, caret, s)).toEqual({ value: want, caret: wantCaret });
  });

  it.each(['Dad"s apps', '"Quoted', "Smart home"])(
    "an accepted name with quotes or spaces, %j, reads back whole",
    (name) => {
      const accepted = accept("group:", 6, { key: "group", value: name, completes: true });
      expect(parseQuery(accepted.value).qualifiers.map((q) => q.value)).toEqual([name]);
    },
  );
});
