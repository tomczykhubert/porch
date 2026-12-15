import { describe, expect, it } from "vitest";
import { statusWordsKey } from "./status";

describe("statusWordsKey", () => {
  it.each([
    { state: "up", past: false, key: "status.up" },
    { state: "up", past: true, key: "status.up_attention" },
    { state: "down", past: false, key: "status.down" },
    { state: "down", past: true, key: "status.down" },
    { state: "unknown", past: false, key: "status.unknown" },
    { state: "unknown", past: true, key: "status.unknown" },
  ])("$state with a figure past its threshold $past says $key", ({ state, past, key }) => {
    expect(statusWordsKey(state, past)).toBe(key);
  });
});
