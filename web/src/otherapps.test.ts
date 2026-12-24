import { describe, expect, it } from "vitest";
import { otherAppsQuery } from "./otherapps";

describe("otherAppsQuery", () => {
  it.each([
    { tab: undefined, query: "is:hidden " },
    { tab: "Home", query: "is:hidden tab:Home " },
    { tab: "Smart home", query: 'is:hidden tab:"Smart home" ' },
  ])("gives $query for the tab $tab", ({ tab, query }) => {
    expect(otherAppsQuery(tab)).toBe(query);
  });
});
