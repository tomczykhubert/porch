import { describe, expect, it } from "vitest";
import { purgeCaches } from "./sessioncheck";

describe("purgeCaches", () => {
  it("deletes Porch's caches and no one else's", async () => {
    const deleted: string[] = [];
    const storage = {
      keys: async () => ["porch-a", "other", "porch-b"],
      delete: async (name: string) => {
        deleted.push(name);
        return true;
      },
    } as unknown as CacheStorage;
    await purgeCaches(storage);
    expect(deleted.sort()).toEqual(["porch-a", "porch-b"]);
  });

  it("does nothing without Cache Storage (an insecure context), so the page can still leave", async () => {
    await expect(purgeCaches(undefined)).resolves.toBeUndefined();
  });
});
