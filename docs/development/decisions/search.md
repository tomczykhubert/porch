# Search

## Problem

Typing is the main way into Porch. The palette must answer from the first key, without a request,
and find an item by whatever the viewer remembers, with or without diacritics. It must never
replace what the viewer typed.

## Decision

- **The index comes with the page**, already limited to the viewer's audiences, so no key waits
  for a request.
- **Folding.** Text is decomposed with NFD and stripped of its diacritic marks. Then one table,
  shared by all locales, handles the letters NFD doesn't decompose (`ł → l`, `ß → ss`).
- **The typed text is never rewritten.** Matching ignores diacritics, but the web search gets the
  text exactly as typed.
- **Visit URL** is the first row when the query looks like an address. If an item also matches,
  the item is selected, so a half-typed host never opens the wrong address.
- **Pasting starts a search like typing.** Pasting on the page, outside a field, opens the palette
  with the text. Every run of whitespace in it, line breaks included, becomes one space.
- **Tabs are results**, in a "Tabs" group above the apps, matched by name, like the other results,
  but never by their fragment. The server adds one item per tab the viewer sees, with the tab's
  fragment as its address, and none when there is one tab (no tab bar). Enter or a click follows
  that fragment, as a click on the tab does, and closes the palette.
- **Apps are in sections by the config's groups**, in the order the page first shows them. Groups
  of the same name on different tabs are one section, and apps in no group go under "Apps".
- **Enter takes the best match of all sections**, and of two equal matches the one in the higher
  section: tabs, then the groups, then sites. So "home" opens the app Home Assistant, not the tab
  "Smart home", and "ro" the site Router, not the app Navidrome.
- **An empty field browses.** The palette lists every app and site the viewer may see, from the
  index already on the page, in the same sections and with the first row chosen and shown in the
  pane. Tabs are not listed: the tab bar is one click away. It opens from a click on the search
  field, from `/` pressed outside a field (the key is not typed), and from the "All apps" button
  in the top bar. The button shows the `/` key beside its label where the pointer is fine, so
  the shortcut is learned where it is used. Typing anywhere on the page still opens the palette
  searching. Emptying the field browses again.
- **Chips under the input filter by group**: "All", then one per section of apps, in the same
  order, then "Other apps" for the apps off the page (`page: false`) when the viewer has any,
  named as the Other apps entry ([UI](ui.md#the-page)). Tab and
  Shift+Tab in the input step through them and go round, so the input stays the dialog's only
  focus stop; the arrows still move through the rows and Enter is unchanged. A click presses a
  chip too, without taking the focus. A group's chip lists that group's apps alone, those off the
  page included, with no tabs and no sites, while typing and while browsing; "Visit URL" and the
  web search stay. Each opening presses "All", except "+N", which presses "Other apps". With one
  group and no app off the page there is nothing to choose, so there are no chips. The row
  scrolls sideways when the chips don't fit, and its end fades out. A config group named like a
  fixed chip ("All", "Other apps") keeps both chips.
- **The chips are toggle buttons (`aria-pressed`) in a labelled group**, not a radio group: they
  are not focus stops, so the arrow keys a radio group promises could not reach them. The input
  can't say which chip Tab pressed, so a polite live region says "Group: Media", or "All groups",
  once per Tab or click, and is emptied on opening. A pressed group other than All also describes
  the input, set before the palette opens, so opening from "+N" reads "Group: Other apps" with
  the input: a live region that appears holding its text is not read. Where the hint shows, it
  describes the input too.
- **The pressed chip is filled, the others only outlined**, so it shows by shape and lightness,
  not by hue, and in forced colours it takes the highlight colours. `TestThemeContrast` and
  `TestWallpaperContrast` check the labels and the hint (4.5:1), and the outline of a chip at rest
  and the pressed chip's fill (3:1), on the palette over the page and over tinted tiles.
- **Typing a group's name lists its apps.** An app whose group's name, or a word in it, starts
  with the query matches with the lowest rank, below an address. The query needs three characters
  or the whole name, so "me" doesn't list every app of Media. So "dom" lists the tab "Dom" and the
  app Domoticz first, then the apps of the group Dom.
- **A hint, "Tab changes group", follows the chips** where the pointer is fine, also while
  typing: the palette most often opens with a typed character, and Tab steps through the groups
  then too. It is not in the index. Rejected: showing it only while the field is empty, which
  hid it on the usual way in.
- **A preview pane shows the chosen row** beside the results, one widget tile column wide, so an
  app's figures are its tile's. It shows from the two-column breakpoint and 36.5em of height,
  where it fits whole under the input and the chips, and the palette has that width from the
  moment it opens. Below, the pane isn't built at all. Every
  kind fills the same slots (head, meta, body, menu, address, actions), and a slot it has nothing for
  stays empty, so nothing moves while arrowing. Its actions repeat Enter and Ctrl/⌘+Enter and
  are links outside the Tab order. A pointer moving mostly rightwards keeps the chosen row, so
  it can cross other rows on its way to the pane.
- **The pane copies the app's tile.** It copies its status and figures and follows the tile
  itself with a `MutationObserver`, so it says what the tile says whichever answer comes first.
  Its server-side additions, an app's tab, group and tile keys, come from the viewer's index, which also holds the tiles that are off the page
  ([UI](ui.md#the-page)).
  An app off the page has a stand-in tile outside the document, which `status.ts` keeps with the
  last statuses and `widgets.ts` fills by asking for that widget alone
  ([widgets](widgets.md)).
- **Below the tile's figures, the rest of its widget's menu**, asked for once the pane rests on
  the app ([widgets](widgets.md)). Those two are the pane's only requests. The list has a fixed
  height, four rows of two, and shows only from 46.75em of height, where the pane still fits under
  the input and the chips with it; the pane itself keeps showing from 36.5em. There the results
  column is at least 30.5rem tall for every query, the pane's height, so the palette keeps its
  size while typing. Both heights hold the chip row even where it is hidden, so they don't depend
  on the config's groups.
- **A hidden app's status comes with the page's.** The page request checks tiles off the page
  too, the search item carries the last known state, and `status.ts` asks `/api/status` every
  minute whenever the viewer has a monitored tile, on the page or off it.
- **The pane is not announced.** An arrow key reads only the row, and the pane is a labelled
  section to read with the virtual cursor.

Accepted trade-offs:

- A word like `readme.md` also offers "Visit URL", with the web search still below it.
- A group's name typed for a web search, with no item matching otherwise, opens the group's first
  app on Enter instead of searching. The three characters a match by group needs keep this rare.

Rejected:

- Tabs in the browse list: they are already on the bar, and one more section would push the apps
  down.
- A page of its own for all apps: it would need a request and a second place to keep in step with
  the palette, which already has the list, the keyboard and the preview.
- `/` while a field has the focus: it is a character there.
- A prefix syntax for a group, like `media:`: it must be learnt, and the colon is part of
  addresses.
- A second field for the group: one more focus stop, and the query split in two.
- Chips as Tab stops: Tab would leave the input, and typing with it.
- Leaving the apps off the page out of their group's chip: a group's chip would list fewer apps
  than its section under "All".
- A config error for a group named like a fixed chip: those names come from the locale, which can
  change without the config changing.
- Highlighting the group's name in the section's heading for a match by group: the section is
  already headed by that name.
- The field's placeholder chosen by width, not by pointer: narrow windows have keyboards, and wide
  tablets don't.
- An autofocused input: it can steal focus from the address bar, and browsers differ.
- A folding table per locale: names are mixed across languages, the tables don't conflict, and
  each new locale would need one.
- Stripping every combining mark: some are vowel signs (Devanagari "कु"), so different words would
  match.
- A list of real top-level domains: it is large, it changes, and it misses home network names.
- Listening for Ctrl/⌘+V to start a search: it misses the context menu and other ways of pasting.
- Building the tab results in the client from the tab bar's links: the server already knows which
  tabs the viewer sees, and the boot data is the one index every result comes from.
- Matching a tab's fragment as its address: typing "tab" would find every tab.
- Fetching the engine's favicon: it would report every page view to the engine.
- The pane below the results: it takes room from the results on every window. No pane for typed
  rows: it would come and go while arrowing.
- A live region or `aria-describedby` for the pane: every arrow key would read it.
- Tab stops in the pane: a focused link can't take typing, and the input has both keys.
- Raising the pane's own breakpoint to fit the list: short laptop windows would lose the pane. A
  list that scrolls or clips: the pane has no Tab stops to scroll it with, and clipping hides
  figures at random.
- Heights that drop the chip row's room where it is hidden: a media query can't see the row, and
  the script would have to keep its own copy of each height.
- Asking for a hidden app's status only when the pane shows it: a second way to ask, and the
  checking dots on every first look.
- Copies of the tile's elements that `widgets.ts` and `status.ts` update themselves: the warning
  is on the tile, so the copy's glyph and words disagreed when the figures came after the status.

## Traps

- **Nothing hidden that a viewer could match by accident.** A label listing folded words once
  matched almost everything. The palette had no helper text for that reason; the filter's hint is
  the one exception, because it is not in the index.
