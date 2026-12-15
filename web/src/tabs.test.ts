import { describe, expect, it } from "vitest";
import { currentTab, moreNameCut, tabsOnBar } from "./tabs";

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
  // Four tabs of 100 px with gaps of 10 px: 430 px for all of them. More is 80 px with its number,
  // 30 px around a name; names are 50 px, so More with a name (80 px) is no wider than with the
  // number unless a case says otherwise.
  const bar = {
    widths: [100, 100, 100, 100],
    names: [50, 50, 50, 50],
    gap: 10,
    room: 430,
    moreWidth: 80,
    labelFrame: 30,
    nameCap: 160,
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
    // The last tab's name: 30 + 100 = 130 beside 3 tabs is 460 > 420; beside 2, 350.
    {
      name: "keeps room for the name of a tab in the menu",
      bar: { room: 420, names: [50, 50, 50, 100] },
      want: 2,
    },
    // A long name on the bar does not count: More never shows the name of a tab on the bar.
    {
      name: "ignores the names of the tabs that stay on the bar",
      bar: { room: 420, names: [300, 50, 50, 50] },
      want: 3,
    },
    // Room is kept for 60 px of the name: 30 + 60 = 90 beside 3 tabs is 420.
    {
      name: "keeps room for a long name only up to the cap",
      bar: { room: 420, names: [50, 50, 50, 300], nameCap: 60 },
      want: 3,
    },
    { name: "keeps only More when not even one tab fits beside it", bar: { room: 150 }, want: 0 },
    { name: "keeps none in a room of 0", bar: { room: 0 }, want: 0 },
  ];
  for (const c of cases) {
    it(c.name, () => expect(tabsOnBar({ ...bar, ...c.bar })).toBe(c.want));
  }
});

describe("moreNameCut", () => {
  // Two tabs of 100 px with gaps of 10 px: 220 px with the gap before More. More is 30 px around
  // a name, in a room of 400 px; the cap only keeps room when counting tabs.
  const bar = {
    widths: [100, 100, 100],
    names: [],
    gap: 10,
    room: 400,
    moreWidth: 80,
    labelFrame: 30,
    nameCap: 160,
  };
  const cases = [
    {
      name: "keeps a name that fits beside the tabs",
      shown: 2,
      width: 120,
      room: 400,
      want: false,
    },
    // 220 + 30 + 150 = 400: wider than the cap, but there is room for it.
    {
      name: "keeps a name past the cap when the row has room",
      shown: 2,
      width: 150,
      room: 400,
      want: false,
    },
    { name: "cuts a name the row has no room for", shown: 2, width: 151, room: 400, want: true },
    {
      name: "keeps the half pixel the browser rounds",
      shown: 2,
      width: 150,
      room: 399.5,
      want: false,
    },
    // 30 + 120 = 150 with no tab beside it, in a room of 140.
    { name: "cuts a name wider than the whole pill", shown: 0, width: 120, room: 140, want: true },
  ];
  for (const c of cases) {
    it(c.name, () => expect(moreNameCut({ ...bar, room: c.room }, c.shown, c.width)).toBe(c.want));
  }
});
