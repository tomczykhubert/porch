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
  nameCap: number; // the widest name More shows; a wider one is cut
}

/**
 * How many tabs, from the first, stay on the bar: all when they fit in `room`; otherwise the most
 * that fit beside More. More is given room for whatever it may show with those tabs on the bar:
 * the number, or the name of any tab in the menu, as that tab may become current. So which tabs
 * are on the bar depends only on the room, never on the current tab. Half a pixel of slack absorbs
 * the browser's rounding of fractional widths.
 */
export function tabsOnBar(bar: BarSizes): number {
  const { widths, names, gap, room, moreWidth } = bar;
  const limit = room + 0.5;
  // Every tab, each followed by a gap: the last one's gap is before More, or not there.
  let used = widths.reduce((sum, width) => sum + width + gap, 0);
  if (used - gap <= limit) return widths.length;
  let widestName = 0;
  for (let k = widths.length - 1; k >= 0; k--) {
    used -= (widths[k] ?? 0) + gap;
    widestName = Math.max(widestName, names[k] ?? 0);
    if (used + Math.max(moreWidth, moreWithName(bar, widestName)) <= limit) return k;
  }
  return 0;
}

/** More's width with a name this wide, which it cuts at its cap. */
function moreWithName(bar: BarSizes, nameWidth: number): number {
  return bar.labelFrame + Math.min(nameWidth, bar.nameCap);
}

/**
 * Whether More cuts a name this wide: past its cap, or when More with it is wider than the pill's
 * room and is squeezed into it (with no tab beside it, on a narrow window or with large text).
 */
export function moreNameCut(bar: BarSizes, nameWidth: number): boolean {
  return nameWidth > bar.nameCap || moreWithName(bar, nameWidth) > bar.room;
}
