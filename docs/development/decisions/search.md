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
- **The typed text is never rewritten**, except by accepting a suggested qualifier. Matching
  ignores diacritics, but the web search gets the text exactly as typed.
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
  field and from `/` pressed outside a field (the key is not typed). The field shows the `/` key
  at its end where the pointer is fine, so the shortcut is learned where it is used. Typing
  anywhere on the page still opens the palette searching. Emptying the field browses again.
- **Qualifiers in the field keep only some apps**: `is:hidden` (apps with `page: false`),
  `is:down` (apps whose monitor reports them down), `group:<name>` and `tab:<name>`. Only these
  keywords count, case-insensitive, at the start of a word, so `localhost:3000` and `https://…`
  stay text; the keywords are English in every locale. `group:` with no value is already a
  qualifier, so the address and web rows don't flicker while the value is typed.
- **A value is folded like the search**, and matches the names it equals, else every name it
  starts or starts a word in. A value with spaces goes in quotes (`group:"Smart home"`). The
  quote closes only before whitespace or the end, so a `"` inside a name stays in it, and an
  unclosed quote runs to the end. Groups of the same name on different tabs are one, as in the
  sections.
- **Qualifiers keep apps only**, never tabs or sites, and every one must keep the app, the same key
  twice too. The rest of the text is searched among the apps kept; with no text they are browsed,
  in sections. The list then has no "Visit URL" and no web search.
- **An unknown value keeps nothing**, and when nothing is suggested either, a visible
  `role="status"` element outside the list says "No apps match". It is in the page from the start,
  empty and without room, so its words are read when they appear, and they are set only when they
  change, so they are read once.
- **Suggestions are rows of a "Filters" section** at the top of the list, for the word that ends at
  the caret: `is:hidden` and `is:down` from "is", `group:` from "gr", `tab:` from "ta", and after
  the colon the values, in page order. None that would keep no app with the other qualifiers (no
  `tab:` without a tab bar, no `is:down` while no app is down), and none already typed whole.
- **Tab accepts the chosen suggestion**, else a value already typed whole (`group:media` becomes
  `group:Media `), else the first suggestion; with none, Tab is the browser's. Enter or a click on
  a suggestion accepts it too, and the focus stays in the input. A suggestion replaces the word
  the rows were made for, at the caret as it was then. A keyword inserts itself with its colon
  (`group:`), so its values follow; a value or an `is:` qualifier comes with a space after it.
  Before the colon the best app stays chosen, so Enter still opens it, and with no app the first
  row after the suggestions, so "tab" typed for the web still searches it; after the colon, until
  the value is whole, the first suggestion is, so Enter completes it. Where the pointer is fine,
  the chosen suggestion shows the `Tab` key. In the preview pane a suggestion shows its words and
  what it keeps, without actions.
- **Typing a group's name lists its apps.** An app whose group's name, or a word in it, starts
  with the query matches with the lowest rank, below an address. The query needs three characters
  or the whole name, so "me" doesn't list every app of Media. So "dom" lists the tab "Dom" and the
  app Domoticz first, then the apps of the group Dom.
- **A preview pane shows the chosen row** beside the results, one widget tile column wide, so an
  app's figures are its tile's. It shows from the width where a column first holds a widget tile,
  and 34em of height, where it fits whole under the input, and the palette has that width from the
  moment it opens. Below, the pane isn't built at all. Every kind fills the same slots (head,
  meta, body, menu, address, actions), and a slot it has nothing for stays empty, so nothing moves
  while arrowing. Its actions repeat Enter and Ctrl/⌘+Enter and are links outside the Tab order. A
  pointer moving mostly rightwards keeps the chosen row, so it can cross other rows on its way to
  the pane.
- **The pane copies the app's tile.** It copies its status and figures and follows the tile
  itself with a `MutationObserver`, so it says what the tile says whichever answer comes first.
  Its server-side additions, an app's tab, group and tile keys, come from the viewer's index,
  which also holds the tiles that are off the page ([UI](ui.md#the-page)).
  An app off the page has a stand-in tile outside the document, which `status.ts` keeps with the
  last statuses and `widgets.ts` fills by asking for that widget alone
  ([widgets](widgets.md)).
- **Below the tile's figures, the rest of its widget's menu**, asked for once the pane rests on
  the app ([widgets](widgets.md)). Those two are the pane's only requests. The list has a fixed
  height, four rows of two, and shows only from 44.25em of height, where the pane still fits under
  the input with it; the pane itself keeps showing from 34em. There the results column is at least
  30.5rem tall for every query, the pane's height, so the palette keeps its size while typing.
- **A hidden app's status comes with the page's.** The page request checks tiles off the page
  too, the search item carries the last known state, and `status.ts` asks `/api/status` every
  minute whenever the viewer has a monitored tile, on the page or off it.
- **The pane is not announced.** An arrow key reads only the row, and the pane is a labelled
  section to read with the virtual cursor.

Accepted trade-offs:

- A word like `readme.md` also offers "Visit URL", with the web search still below it.
- A group's name typed for a web search, with no item matching otherwise, opens the group's first
  app on Enter instead of searching. The three characters a match by group needs keep this rare.
- `tab:80` or `group:8080` is a qualifier, so it never offers "Visit URL": an address that starts
  like a keyword is typed with `http://`.

Rejected:

- Tabs in the browse list: they are already on the bar, and one more section would push the apps
  down.
- A page of its own for all apps: it would need a request and a second place to keep in step with
  the palette, which already has the list, the keyboard and the preview.
- `/` while a field has the focus: it is a character there.
- Chips under the input, one per group: they don't scale with the number of groups, and they
  filter by group alone.
- Any `word:value` as a qualifier, or a group's name as the key (`media:`): it breaks typed
  addresses.
- Falling back to the text search for an unknown value: it hides typos.
- Filtering inside `search()`: it mixes filtering into ranking.
- Slugs as values: the names are what the viewer sees.
- Enter always taking the best item: after a colon it would open an app instead of completing the
  value.
- Qualifiers drawn as tokens or pills: they need an overlay or `contenteditable`, lose the native
  undo and cost bytes.
- A second field for the group: one more focus stop, and the query split in two.
- Highlighting the group's name in the section's heading for a match by group: the section is
  already headed by that name.
- The field's placeholder chosen by width, not by pointer: narrow windows have keyboards, and wide
  tablets don't.
- An autofocused input: it can steal focus from the address bar, and browsers differ.
- An inline script that keeps keys typed before `main.js` runs: the page is visible but not
  listening for a few hundredths of a second at most, and Chrome and Firefox themselves discard
  keys typed before that.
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
- Asking for a hidden app's status only when the pane shows it: a second way to ask, and the
  checking dots on every first look.
- Copies of the tile's elements that `widgets.ts` and `status.ts` update themselves: the warning
  is on the tile, so the copy's glyph and words disagreed when the figures came after the status.

## Traps

- **Nothing hidden that a viewer could match by accident.** A label listing folded words once
  matched almost everything, so the palette has no helper text in the index.
