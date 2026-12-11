import { describe, expect, it } from "vitest";
import { parseBootData } from "./boot";

describe("parseBootData", () => {
  it("returns the boot data", () => {
    expect(parseBootData('{"version":"v0.1.0","locale":"en"}')).toEqual({
      version: "v0.1.0",
      locale: "en",
    });
  });

  it("throws when missing", () => {
    expect(() => parseBootData(null)).toThrow("boot data missing");
    expect(() => parseBootData("")).toThrow("boot data missing");
  });

  it("throws when malformed", () => {
    expect(() => parseBootData('{"version":1,"locale":"en"}')).toThrow("boot data malformed");
    expect(() => parseBootData("[]")).toThrow("boot data malformed");
    expect(() => parseBootData("{")).toThrow(SyntaxError);
  });
});
