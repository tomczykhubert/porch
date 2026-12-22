import { describe, expect, it } from "vitest";
import { browseMatches, groupNames } from "./browse";
import type { SearchItem } from "./generated/api";
import { type Chip, chipMatches, groupChips, stepChip } from "./groupfilter";
import { search } from "./search";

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
  item("Media", "tab"),
  item("Films", "app", "Media"),
  item("Lights", "app", "House"),
  item("Notes"),
  item("Radio", "app", "Media"), // the group's name again, on another tab
  item("Mediathek", "site"),
];
const chips = groupChips("All", groupNames(items, "Apps"), "Apps");
const kept = (label: string, query: string) => {
  const chip = chips.find((c) => c.label === label);
  if (!chip) throw new Error(`no chip ${label}`);
  const matches = query === "" ? browseMatches(items) : search(items, query);
  return chipMatches(matches, chip).map((m) => m.item.name);
};

describe("groupChips", () => {
  it("is All, then a chip per group, merged by name, in the order the page first shows them", () => {
    expect(chips.map((c) => c.label)).toEqual(["All", "Media", "House", "Apps"]);
  });

  it("is All alone when there are no apps", () => {
    expect(groupChips("All", groupNames([item("Shop", "site")], "Apps"), "Apps")).toHaveLength(1);
  });
});

describe("the Other chip", () => {
  const hidden = { ...item("Vault", "app", "Media"), offPage: true };
  const withHidden = [...items, hidden];
  const other = groupChips("All", groupNames(withHidden, "Apps"), "Apps", "Other");

  it("comes last, after the groups", () => {
    expect(other.map((c) => c.label)).toEqual(["All", "Media", "House", "Apps", "Other"]);
  });

  it("keeps the apps off the page alone, which their group's chip keeps too", () => {
    const keeps = (label: string) =>
      chipMatches(browseMatches(withHidden), other.find((c) => c.label === label) as Chip).map(
        (m) => m.item.name,
      );
    expect(keeps("Other")).toEqual(["Vault"]);
    expect(keeps("Media")).toEqual(["Films", "Radio", "Vault"]);
  });

  it("is left out without its label", () => {
    expect(chips.map((c) => c.label)).not.toContain("Other");
  });

  it("is reached by Tab from the last group, and by Shift+Tab from All", () => {
    expect(stepChip(3, 1, other.length)).toBe(4);
    expect(stepChip(0, -1, other.length)).toBe(4);
  });
});

describe("chipMatches", () => {
  it("keeps every item for All, tabs and sites included", () => {
    expect(kept("All", "media")).toEqual(["Media", "Mediathek", "Films", "Radio"]);
  });

  it("keeps a group's apps, from every tab, and no tab or site", () => {
    expect(kept("Media", "")).toEqual(["Films", "Radio"]);
    expect(kept("Media", "media")).toEqual(["Films", "Radio"]);
  });

  it("keeps the apps in no group under the word for them", () => {
    expect(kept("Apps", "")).toEqual(["Notes"]);
  });

  it("keeps nothing when the group has no match", () => {
    expect(kept("House", "films")).toEqual([]);
  });
});

describe("stepChip", () => {
  it.each([
    { name: "Tab steps to the next chip", index: 0, by: 1, want: 1 },
    { name: "Shift+Tab steps to the previous one", index: 2, by: -1, want: 1 },
    { name: "Tab on the last chip goes round to All", index: 3, by: 1, want: 0 },
    { name: "Shift+Tab on All goes round to the last chip", index: 0, by: -1, want: 3 },
  ])("$name", ({ index, by, want }) => {
    expect(stepChip(index, by, 4)).toBe(want);
  });
});
