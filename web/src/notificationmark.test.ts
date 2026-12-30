import { describe, expect, it } from "vitest";
import { markOf } from "./notificationmark";

describe("markOf", () => {
  it.each([
    { name: "no emoji", title: "Hello", priority: 3, kind: "note", rest: "Hello" },
    { name: "a warning", title: "⚠️ Disk full", priority: 3, kind: "warn", rest: "Disk full" },
    { name: "without U+FE0F", title: "⚠ Disk full", priority: 3, kind: "warn", rest: "Disk full" },
    { name: "an alarm", title: "🚨Smoke", priority: 3, kind: "warn", rest: "Smoke" },
    { name: "a success", title: "✅ Backup", priority: 3, kind: "up", rest: "Backup" },
    { name: "a failure", title: "❌ Backup", priority: 3, kind: "down", rest: "Backup" },
    { name: "a high priority", title: "Hello", priority: 4, kind: "warn", rest: "Hello" },
    { name: "an urgent failure", title: "❌ Backup", priority: 5, kind: "down", rest: "Backup" },
    { name: "an urgent success", title: "✅ Backup", priority: 5, kind: "warn", rest: "Backup" },
    { name: "another emoji", title: "🎉 Party", priority: 3, kind: "note", rest: "🎉 Party" },
    { name: "an emoji later", title: "Disk ⚠️", priority: 3, kind: "note", rest: "Disk ⚠️" },
    { name: "an emoji alone", title: "⚠️", priority: 3, kind: "note", rest: "⚠️" },
  ])("$name", ({ title, priority, kind, rest }) => {
    const mark = markOf({ title, priority });
    expect(mark).toMatchObject({ kind, title: rest });
    expect(mark.emoji + mark.title).toBe(title);
  });
});
