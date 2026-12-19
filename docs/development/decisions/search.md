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
- **Enter takes the best match of all groups**, and of two equal matches the one in the higher
  group. So "home" opens the app Home Assistant, not the tab "Smart home", and "ro" the site
  Router, not the app Navidrome.

Accepted trade-off: a word like `readme.md` also offers "Visit URL", with the web search still
below it.

Rejected:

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

## Traps

- **No helper text in the palette, and nothing hidden that a viewer could match by accident.** A
  label listing folded words once matched almost everything.
