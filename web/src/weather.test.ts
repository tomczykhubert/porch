import { describe, expect, it } from "vitest";
import { formatTemperature, weatherText } from "./weather";

describe("weather text", () => {
  it("formats the temperature for the locale", () => {
    expect(formatTemperature(3.6, "pl")).toBe("3,6°");
    expect(formatTemperature(3.6, "en")).toBe("3.6°");
    expect(formatTemperature(-2, "en")).toBe("-2°");
  });
  it("puts the place before the description", () => {
    const w = { temperature: 1, icon: "rain", description: "Rain", place: "Berlin" };
    expect(weatherText(w)).toBe("Berlin · Rain");
    expect(weatherText({ ...w, place: "" })).toBe("Rain");
  });
});
