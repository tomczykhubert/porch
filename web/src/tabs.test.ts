import { describe, expect, it } from "vitest";
import { currentTab, scrollToShow } from "./tabs";

describe("currentTab", () => {
  const links = ["#tab-home", "#tab-server"];
  it("is the tab in the URL", () => expect(currentTab(links, "#tab-server")).toBe(1));
  it("is the first tab without a fragment", () => expect(currentTab(links, "")).toBe(0));
  it("is the first tab for an unknown fragment", () => expect(currentTab(links, "#nope")).toBe(0));
});

describe("scrollToShow", () => {
  const bar = { left: 100, right: 300 };
  const cases = [
    { name: "leaves a tab that is fully visible", scroll: 50, tab: [120, 200], want: 50 },
    { name: "leaves a tab flush with both edges", scroll: 50, tab: [100, 300], want: 50 },
    { name: "brings in a tab cut off on the left", scroll: 50, tab: [80, 160], want: 30 },
    { name: "brings in a tab beyond the left edge", scroll: 50, tab: [-100, -20], want: -150 },
    { name: "brings in a tab cut off on the right", scroll: 50, tab: [250, 330], want: 80 },
    { name: "brings in a tab beyond the right edge", scroll: 0, tab: [500, 600], want: 300 },
    { name: "shows a tab wider than the bar from its start", scroll: 0, tab: [150, 450], want: 50 },
  ];
  for (const c of cases) {
    it(c.name, () => {
      const [left, right] = c.tab as [number, number];
      expect(scrollToShow(c.scroll, bar, { left, right })).toBe(c.want);
    });
  }
});
