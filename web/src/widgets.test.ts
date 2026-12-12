import { describe, expect, it } from "vitest";
import { barWidth } from "./widgets";

describe("barWidth", () => {
  it.each([
    { bar: 0.1205, width: "12.05%" },
    { bar: 0.961, width: "96.10%" },
    { bar: 0, width: "0.00%" },
    { bar: 1, width: "100.00%" },
  ])("$bar fills $width of the bar, as the server writes it", ({ bar, width }) => {
    expect(barWidth(bar)).toBe(width);
  });
});
