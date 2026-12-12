/**
 * The clock card's text, formatted for the page's locale: the date, the time, and the day period
 * ("AM"/"PM") of a 12-hour locale, shown smaller beside the digits; "" in a 24-hour locale. A
 * 24-hour locale pads the hour ("07:43", as the mockups show); a 12-hour one does not ("7:43").
 */
export function formatClock(
  now: Date,
  locale: string,
): { date: string; time: string; period: string } {
  const cycle = new Intl.DateTimeFormat(locale, { hour: "numeric" }).resolvedOptions().hourCycle;
  const hour = cycle === "h23" || cycle === "h24" ? "2-digit" : "numeric";
  const parts = new Intl.DateTimeFormat(locale, { hour, minute: "2-digit" }).formatToParts(now);
  const dayPeriod = parts.find((p) => p.type === "dayPeriod");
  const timeParts = dayPeriod ? parts.slice(0, parts.indexOf(dayPeriod)) : parts;
  return {
    date: new Intl.DateTimeFormat(locale, {
      weekday: "long",
      day: "numeric",
      month: "long",
    }).format(now),
    time: timeParts
      .map((p) => p.value)
      .join("")
      .trim(),
    period: dayPeriod?.value ?? "",
  };
}

/** Milliseconds until the next minute starts, so the clock turns over on time. */
export function msUntilNextMinute(now: Date): number {
  return 60_000 - (now.getSeconds() * 1000 + now.getMilliseconds());
}

/**
 * Keeps every clock card on the page current: now, at each new minute, and when the tab comes
 * back into view (timers are slowed while it is hidden). The time comes from the browser, not the
 * server, so a page served from a cache still shows the right time.
 */
export function mountClock(locale: string): void {
  const update = () => {
    const { date, time, period } = formatClock(new Date(), locale);
    for (const el of document.querySelectorAll(".clock-date")) el.textContent = date;
    for (const el of document.querySelectorAll(".clock-digits")) el.textContent = time;
    for (const el of document.querySelectorAll(".clock-period")) el.textContent = period;
  };
  const tick = () => {
    if (!document.hidden) update(); // a hidden tab catches up when shown
    setTimeout(tick, msUntilNextMinute(new Date()));
  };
  tick();
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible") update();
  });
}
