import { describe, expect, it } from "vitest";
import { fitApps } from "./otherapps";

describe("fitApps", () => {
  it.each([
    { apps: 1, places: 18, shown: 1, more: 0 },
    { apps: 18, places: 18, shown: 18, more: 0 },
    { apps: 19, places: 18, shown: 17, more: 2 },
    { apps: 30, places: 8, shown: 7, more: 23 },
    { apps: 3, places: 2, shown: 1, more: 2 },
    { apps: 2, places: 1, shown: 0, more: 2 },
    { apps: 0, places: 8, shown: 0, more: 0 },
  ])(
    "shows $shown of $apps apps in $places places, with +$more",
    ({ apps, places, shown, more }) => {
      expect(fitApps(apps, places)).toEqual({ shown, more });
    },
  );
});
