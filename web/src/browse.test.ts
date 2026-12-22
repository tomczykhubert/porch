import { describe, expect, it } from "vitest";
import { appSections, browseMatches, groupNames, sectionPlace } from "./browse";
import type { SearchItem } from "./generated/api";
import { bestMatch, search } from "./search";

const item = (name: string, kind = "app", group = ""): SearchItem => ({
  kind,
  name,
  url: `https://${name.toLowerCase()}.example.com`,
  group,
  initial: name[0] ?? "",
  color: "#4250af",
});

// The page's order: tabs, then each tab's groups, then sites.
const items = [
  item("Home", "tab"),
  item("Films", "app", "Media"),
  item("Photos", "app", "Media"),
  item("Lights", "app", "House"),
  item("Notes"),
  item("Radio", "app", "Media"), // the group's name again, on another tab
  item("Router", "site"),
];

describe("browseMatches", () => {
  it("lists every app and site in page order, and no tab", () => {
    expect(browseMatches(items).map((m) => m.item.name)).toEqual([
      "Films",
      "Photos",
      "Lights",
      "Notes",
      "Radio",
      "Router",
    ]);
  });

  it("highlights nothing", () => {
    expect(browseMatches(items).every((m) => m.start === m.end)).toBe(true);
  });

  it("is empty when there is nothing to list", () => {
    expect(browseMatches([item("Home", "tab")])).toEqual([]);
  });
});

describe("groupNames", () => {
  it("merges groups of the same name, in the order the page first shows them", () => {
    expect(groupNames(items, "Apps")).toEqual(["Media", "House", "Apps"]);
  });

  it("merges an app without a group into a group named like the word for it", () => {
    expect(groupNames([item("Notes"), item("Wiki", "app", "Apps")], "Apps")).toEqual(["Apps"]);
  });
});

describe("appSections", () => {
  const names = groupNames(items, "Apps");
  const sections = (query: string) =>
    appSections(search(items, query), names, "Apps").map((s) => [
      s.name,
      s.matches.map((m) => m.item.name),
    ]);

  it("splits a browse list by group, merged across tabs", () => {
    const all = appSections(browseMatches(items), names, "Apps");
    expect(all.map((s) => [s.name, s.matches.map((m) => m.item.name)])).toEqual([
      ["Media", ["Films", "Photos", "Radio"]],
      ["House", ["Lights"]],
      ["Apps", ["Notes"]],
    ]);
  });

  it("keeps the matches' order inside a group and leaves out a group with none", () => {
    expect(sections("ph")).toEqual([["Media", ["Photos"]]]);
    expect(sections("li")).toEqual([["House", ["Lights"]]]);
  });

  it("leaves sites and tabs to their own groups", () => {
    expect(sections("ra")).toEqual([["Media", ["Radio"]]]);
    expect(sections("ro")).toEqual([]);
    expect(sections("home")).toEqual([]);
  });
});

describe("sectionPlace", () => {
  const place = sectionPlace(groupNames(items, "Apps"), "Apps");
  const placeOf = (name: string) => {
    const m = browseMatches(items).find((m) => m.item.name === name);
    return m ? place(m) : Number.NaN;
  };

  it("orders tabs, then groups in page order, then sites", () => {
    const tab = search(items, "home")[0];
    expect(tab && place(tab)).toBe(0);
    expect(placeOf("Films")).toBe(placeOf("Radio"));
    expect(placeOf("Films")).toBeLessThan(placeOf("Lights"));
    expect(placeOf("Lights")).toBeLessThan(placeOf("Notes"));
    expect(placeOf("Notes")).toBeLessThan(placeOf("Router"));
    expect(0).toBeLessThan(placeOf("Films"));
  });

  it("lets Enter take the earlier group's app when two match equally", () => {
    const tied = [item("Mail", "app", "House"), item("Mail", "app", "Media")];
    const best = bestMatch(search(tied, "mail"), sectionPlace(["Media", "House"], "Apps"));
    expect(best?.item.group).toBe("Media");
  });
});
