import type { BootData } from "./generated/api";

/** The id of the `<script type="application/json">` element the server renders into every page. */
export const BOOT_ELEMENT_ID = "porch-boot";

/** Throws when the boot data is missing or malformed, so a broken page fails loudly. */
export function parseBootData(text: string | null | undefined): BootData {
  if (!text) throw new Error("porch: boot data missing");
  const value: unknown = JSON.parse(text);
  if (!isBootData(value)) throw new Error("porch: boot data malformed");
  return value;
}

function isBootData(value: unknown): value is BootData {
  if (typeof value !== "object" || value === null) return false;
  const v = value as Record<string, unknown>;
  return (
    typeof v.version === "string" &&
    typeof v.locale === "string" &&
    (v.weather === undefined || (typeof v.weather === "object" && v.weather !== null))
  );
}
