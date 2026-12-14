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
  names: number[]; // each tab's name, whole, as More would show it
  gap: number; // between two tabs, and between the last tab and More
  room: number; // the width the bar's content may take
  moreWidth: number; // More with the number of the other tabs
  labelFrame: number; // More around a name: its width with an empty one
  nameCap: number; // the widest name room is kept for beside the tabs on the bar
}

/**
 * How many tabs, from the first, stay on the bar: all when they fit in `room`; otherwise the most
 * that fit beside More. More is given room for whatever it may show with those tabs on the bar:
 * the number, or the name of any tab in the menu, as that tab may become current. So which tabs
 * are on the bar depends only on the room, never on the current tab.
 */
export function tabsOnBar(bar: BarSizes): number {
  const { widths, names, gap, room, moreWidth, labelFrame, nameCap } = bar;
  // Every tab, each followed by a gap: the last one's gap is before More, or not there.
  let used = widths.reduce((sum, width) => sum + width + gap, 0);
  if (fits(used - gap, room)) return widths.length;
  let widestName = 0;
  for (let k = widths.length - 1; k >= 0; k--) {
    used -= (widths[k] ?? 0) + gap;
    widestName = Math.max(widestName, names[k] ?? 0);
    // More with the widest name it may show, which it cuts at its cap.
    if (fits(used + Math.max(moreWidth, labelFrame + Math.min(widestName, nameCap)), room))
      return k;
  }
  return 0;
}

/**
 * Whether More cuts a name this wide beside the first `shown` tabs: only when the row has no room
 * for it, as More with a name gives way to the tabs (page.css).
 */
export function moreNameCut(bar: BarSizes, shown: number, nameWidth: number): boolean {
  const tabs = bar.widths.slice(0, shown).reduce((sum, width) => sum + width + bar.gap, 0);
  return !fits(tabs + bar.labelFrame + nameWidth, bar.room);
}

/** Whether a width fits in the room, with half a pixel for the browser's rounding. */
function fits(width: number, room: number): boolean {
  return width <= room + 0.5;
}
