import { afterEach, describe, expect, it, vi } from "vitest";
import { askSession, purgeCaches } from "./sessioncheck";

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

  it("does not fail when Cache Storage refuses (a private window), so the page can still leave", async () => {
    const refusing = {
      keys: async () => {
        throw new DOMException("denied", "SecurityError");
      },
    } as unknown as CacheStorage;
    await expect(purgeCaches(refusing)).resolves.toBeUndefined();
  });

  it("does nothing without Cache Storage (an insecure context), so the page can still leave", async () => {
    await expect(purgeCaches(undefined)).resolves.toBeUndefined();
  });
});

describe("askSession", () => {
  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("gives up after 10 s and counts it as offline, so a hung request blocks no later check", async () => {
    vi.useFakeTimers();
    vi.stubGlobal(
      "fetch",
      (_url: string, init: RequestInit) =>
        new Promise((_resolve, reject) => {
          init.signal?.addEventListener("abort", () =>
            reject(new DOMException("timeout", "AbortError")),
          );
        }),
    );
    const answer = askSession();
    await vi.advanceTimersByTimeAsync(10_000);
    expect(await answer).toEqual({ kind: "network-error" });
  });
});
