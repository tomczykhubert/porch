import { describe, expect, it } from "vitest";
import { currentTab } from "./tabs";

describe("currentTab", () => {
  const links = ["#tab-home", "#tab-server"];
  it("is the tab in the URL", () => expect(currentTab(links, "#tab-server")).toBe(1));
  it("is the first tab without a fragment", () => expect(currentTab(links, "")).toBe(0));
  it("is the first tab for an unknown fragment", () => expect(currentTab(links, "#nope")).toBe(0));
});
