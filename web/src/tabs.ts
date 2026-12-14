/**
 * The index of the current tab link: the one whose fragment is in the URL, else the first. CSS
 * switches the tabs and compares the decoded id, so fragments are compared decoded too: a URL may
 * spell the same name with other percent-encoding. One that does not decode compares as written.
 */
export function currentTab(linkHashes: string[], urlHash: string): number {
  const wanted = decodeFragment(urlHash);
  return Math.max(
    linkHashes.findIndex((hash) => decodeFragment(hash) === wanted),
    0,
  );
}

function decodeFragment(hash: string): string {
  try {
    return decodeURIComponent(hash);
  } catch {
    return hash;
  }
}

/** The widths the tab bar is fitted by, in px, as the page lays them out. */
export interface BarSizes {
  widths: number[]; // each tab's width on the bar, in order
  gap: number; // between two tabs, and between the last tab and More
  room: number; // the width the bar's content may take
  moreWidth: number; // More with the number of the other tabs
  currentMoreWidth: number; // More with the current tab's name, used when that tab is not on the bar
  current: number; // the current tab's index
}

/**
 * How many tabs, from the first, stay on the bar: all when they fit in `room`; otherwise the most
 * that fit beside the More button, which shows the current tab's name when that tab is among the
 * rest. Half a pixel of slack absorbs the browser's rounding of fractional widths.
 */
export function tabsOnBar(bar: BarSizes): number {
  const { widths, gap, room, moreWidth, currentMoreWidth, current } = bar;
  const limit = room + 0.5;
  // The first k tabs, each followed by a gap: the last one's gap is before More, or not there.
  let shown = 0;
  let used = 0;
  for (const [k, width] of widths.entries()) {
    if (used + (current >= k ? currentMoreWidth : moreWidth) <= limit) shown = k;
    used += width + gap;
  }
  return used - gap <= limit ? widths.length : shown;
}
