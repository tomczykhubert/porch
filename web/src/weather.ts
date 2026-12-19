import type { Weather } from "./generated/api";

/** "3,6°" in Polish, "3.6°" in English: one decimal at most. */
export function formatTemperature(value: number, locale: string): string {
  return `${new Intl.NumberFormat(locale, { maximumFractionDigits: 1 }).format(value)}°`;
}

/** The line under the temperature. */
export function weatherText(w: Weather): string {
  return w.place ? `${w.place} · ${w.description}` : w.description;
}

export function showWeather(w: Weather, locale: string): void {
  for (const el of document.querySelectorAll<HTMLElement>(".clock .weather")) {
    el.querySelector("use")?.setAttribute("href", `#weather-${w.icon}`);
    const temperature = el.querySelector(".weather-temperature");
    if (temperature) temperature.textContent = formatTemperature(w.temperature, locale);
    const text = el.querySelector(".weather-text");
    if (text) text.textContent = weatherText(w);
    el.hidden = false;
  }
}

const REFRESH_MS = 15 * 60_000;

export function mountWeather(locale: string): void {
  if (!document.querySelector(".clock[data-weather]")) return;
  let last = 0;
  const refresh = async () => {
    last = Date.now();
    try {
      const res = await fetch("/api/weather", { redirect: "manual" });
      if (res.status === 200) showWeather((await res.json()) as Weather, locale);
    } catch {
      // Offline or the server is unreachable: keep what is shown.
    }
  };
  void refresh();
  setInterval(() => {
    if (!document.hidden) void refresh(); // a hidden tab catches up when shown
  }, REFRESH_MS);
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible" && Date.now() - last > REFRESH_MS) void refresh();
  });
}
