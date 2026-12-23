import { describe, expect, it } from "vitest";
import { fitApps, showAllQuery } from "./dock";

describe("fitApps", () => {
  it.each([
    { apps: 1, columns: 9, rows: 1, shown: 1 },
    { apps: 9, columns: 9, rows: 1, shown: 9 },
    { apps: 10, columns: 9, rows: 1, shown: 9 },
    { apps: 30, columns: 4, rows: 2, shown: 8 },
    { apps: 5, columns: 4, rows: 2, shown: 5 },
    { apps: 0, columns: 4, rows: 2, shown: 0 },
  ])(
    "shows $shown of $apps apps in $columns columns and $rows rows",
    ({ apps, columns, rows, shown }) => {
      expect(fitApps(apps, columns, rows)).toBe(shown);
    },
  );
});

describe("showAllQuery", () => {
  it.each([
    { tab: undefined, query: "is:hidden " },
    { tab: "Home", query: "is:hidden tab:Home " },
    { tab: "Smart home", query: 'is:hidden tab:"Smart home" ' },
  ])("gives $query for the tab $tab", ({ tab, query }) => {
    expect(showAllQuery(tab)).toBe(query);
  });
});
