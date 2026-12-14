import { describe, expect, it } from "vitest";
import { currentTab, tabsOnBar } from "./tabs";

describe("currentTab", () => {
  const links = ["#tab-home", "#tab-server"];
  it("is the tab in the URL", () => expect(currentTab(links, "#tab-server")).toBe(1));
  it("is the first tab without a fragment", () => expect(currentTab(links, "")).toBe(0));
  it("is the first tab for an unknown fragment", () => expect(currentTab(links, "#nope")).toBe(0));

  const cases = [
    {
      name: "ignores the case of percent-encoding",
      links: ["#a", "#tab-kapit%c3%a4n"],
      hash: "#tab-kapit%C3%A4n",
      want: 1,
    },
    {
      name: "matches a written-out letter to an encoded link",
      links: ["#a", "#tab-kapit%c3%a4n"],
      hash: "#tab-kapitän",
      want: 1,
    },
    {
      name: "matches an encoded fragment to a written-out link",
      links: ["#a", "#tab-kapitän"],
      hash: "#tab-kapit%c3%a4n",
      want: 1,
    },
    {
      name: "compares a malformed fragment as written",
      links: ["#a", "#tab-100%"],
      hash: "#tab-100%",
      want: 1,
    },
    {
      name: "is the first tab for a malformed fragment that matches none",
      links: ["#a", "#b"],
      hash: "#tab-%zz",
      want: 0,
    },
  ];
  for (const c of cases) {
    it(c.name, () => expect(currentTab(c.links, c.hash)).toBe(c.want));
  }
});

describe("tabsOnBar", () => {
  // Four tabs of 100 px with gaps of 10 px: 430 px for all of them.
  const bar = {
    widths: [100, 100, 100, 100],
    gap: 10,
    room: 430,
    moreWidth: 80,
    currentMoreWidth: 80,
    current: 0,
  };
  const cases = [
    { name: "keeps all tabs that fit with room to spare", bar: { room: 500 }, want: 4 },
    { name: "keeps all tabs that fit exactly", bar: {}, want: 4 },
    { name: "keeps all tabs within half a pixel of rounding", bar: { room: 429.5 }, want: 4 },
    // 3 tabs and More: 3 × 110 + 80 = 410.
    { name: "moves one tab when one is too many", bar: { room: 420 }, want: 3 },
    // More is wider than the last tab: 3 × 110 + 120 = 450 > 420, so two tabs go.
    {
      name: "moves two tabs when More is wider than the last",
      bar: { room: 420, moreWidth: 120 },
      want: 2,
    },
    {
      name: "uses the name's width when the current tab goes into the menu",
      bar: { room: 420, current: 3, currentMoreWidth: 150 },
      want: 2, // 2 × 110 + 150 = 370; 3 × 110 + 150 = 480
    },
    {
      name: "uses the number's width when the current tab stays on the bar",
      bar: { room: 420, current: 1, currentMoreWidth: 150 },
      want: 3,
    },
    { name: "keeps only More when not even one tab fits beside it", bar: { room: 150 }, want: 0 },
    { name: "keeps none in a room of 0", bar: { room: 0 }, want: 0 },
  ];
  for (const c of cases) {
    it(c.name, () => expect(tabsOnBar({ ...bar, ...c.bar })).toBe(c.want));
  }
});
