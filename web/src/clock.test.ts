import { describe, expect, it } from "vitest";
import { formatClock, msUntilNextMinute } from "./clock";

describe("formatClock", () => {
  const friday = new Date(2026, 11, 11, 7, 43, 20);
  it("formats in Polish", () =>
    expect(formatClock(friday, "pl")).toEqual({
      date: "piątek, 11 grudnia",
      time: "07:43",
      period: "",
    }));
  it("formats in English", () =>
    expect(formatClock(friday, "en")).toEqual({
      date: "Friday, December 11",
      time: "7:43",
      period: "AM",
    }));
});

describe("msUntilNextMinute", () => {
  it("counts to the next whole minute", () => {
    expect(msUntilNextMinute(new Date(2026, 0, 1, 7, 43, 20, 500))).toBe(39_500);
    expect(msUntilNextMinute(new Date(2026, 0, 1, 7, 43, 0, 0))).toBe(60_000);
  });
});
