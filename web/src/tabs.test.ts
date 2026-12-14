import { describe, expect, it } from "vitest";
import { currentTab, scrollToShow, sidewaysWheelDistance } from "./tabs";

describe("currentTab", () => {
  const links = ["#tab-home", "#tab-server"];
  it("is the tab in the URL", () => expect(currentTab(links, "#tab-server")).toBe(1));
  it("is the first tab without a fragment", () => expect(currentTab(links, "")).toBe(0));
  it("is the first tab for an unknown fragment", () => expect(currentTab(links, "#nope")).toBe(0));

  const cases = [
    {
      name: "ignores the case of percent-encoding",
      hash: "#tab-kapit%C3%A4n",
      want: 1,
    },
    {
      name: "matches a written-out letter to an encoded link",
      hash: "#tab-kapitän",
      want: 1,
    },
    {
      name: "matches an encoded fragment to a written-out link",
      hash: "#tab-kapit%c3%a4n",
      want: 2,
      links: ["#tab-home", "#tab-x", "#tab-kapitän"],
    },
    {
      name: "compares a malformed fragment as written",
      hash: "#tab-100%",
      want: 2,
      links: ["#tab-home", "#tab-x", "#tab-100%"],
    },
    {
      name: "falls back to the first tab for a malformed fragment that matches none",
      hash: "#tab-%zz",
      want: 0,
    },
  ];
  for (const c of cases) {
    it(c.name, () => {
      const l = c.links ?? ["#tab-home", "#tab-kapit%c3%a4n"];
      expect(currentTab(l, c.hash)).toBe(c.want);
    });
  }
});

describe("scrollToShow", () => {
  const bar = { left: 100, right: 300 };
  const cases = [
    {
      name: "leaves a tab that is fully visible",
      scroll: 50,
      tab: [120, 200],
      want: 50,
    },
    {
      name: "leaves a tab flush with both edges",
      scroll: 50,
      tab: [100, 300],
      want: 50,
    },
    {
      name: "brings in a tab cut off on the left",
      scroll: 50,
      tab: [80, 160],
      want: 30,
    },
    {
      name: "brings in a tab beyond the left edge",
      scroll: 300,
      tab: [-100, -20],
      want: 100,
    },
    {
      name: "brings in a tab cut off on the right",
      scroll: 50,
      tab: [250, 330],
      want: 80,
    },
    {
      name: "brings in a tab beyond the right edge",
      scroll: 0,
      tab: [500, 600],
      want: 300,
    },
    {
      name: "shows a tab wider than the bar from its start",
      scroll: 0,
      tab: [150, 450],
      want: 50,
    },
    {
      name: "shows a wider tab that starts left of the bar from its start",
      scroll: 90,
      tab: [60, 400],
      want: 50,
    },
  ];
  for (const c of cases) {
    it(c.name, () => {
      const [left, right] = c.tab as [number, number];
      expect(scrollToShow(c.scroll, bar, { left, right })).toBe(c.want);
    });
  }
});

describe("sidewaysWheelDistance", () => {
  const cases = [
    {
      name: "turns a vertical wheel into its distance",
      dx: 0,
      dy: 100,
      want: 100,
    },
    {
      name: "keeps the direction of an upward wheel",
      dx: 0,
      dy: -40,
      want: -40,
    },
    { name: "leaves a sideways swipe to the browser", dx: 80, dy: 5, want: 0 },
    {
      name: "leaves a diagonal swipe that is mostly sideways",
      dx: 30,
      dy: 20,
      want: 0,
    },
    { name: "ignores no movement", dx: 0, dy: 0, want: 0 },
  ];
  for (const c of cases) {
    it(c.name, () => expect(sidewaysWheelDistance(c.dx, c.dy)).toBe(c.want));
  }
});
