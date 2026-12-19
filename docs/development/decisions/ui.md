# UI

## Problem

Porch has its own look. It must stay readable in both themes, on tiles of many colours and at
every width. A widget tile shows up to three figures in any locale, from a 320 px phone to a wide
screen, and they arrive after the page and may cross a threshold. Nothing may move, flash, overlap
or rely on colour alone.

A tile also shows whether its app answers. Porch is not a monitoring system: it shouldn't work
while nobody looks, make anyone wait, or reveal the internal addresses it checks.

Tiles need their apps' logos. Porch shouldn't call third parties, ship a huge icon set, flash the
wrong file, or recolour marks whose owners forbid it. Many logos exist only as a light and a dark
version.

## Decision

### The page

- **Porch's own identity is the default.** Deployers set only a tile's `color`, the default
  `theme` and whether the theme switch shows.
- **Two first-class themes**, applied before the first paint, with text contrast of at least 4.5:1
  in both.
- **A column is never narrower than a widget tile showing three large figures** above a phone.
  Every breakpoint follows from that width, `--figure-min`.
- **The page sends a strict Content-Security-Policy** (a header on `/`): everything from its own
  origin, and no script but `main.js` and the theme script, allowed by its hash. Tile colours stay
  `style` attributes (`style-src-attr`): they are free values from the config, and an attribute
  can't run script.

### The top bar

- **The top bar is the search field, the tabs and the theme switch**, with no links of its own. A
  link people should see goes in a group's `links`, and one reached by typing in `sites`.
- **It is one row at every width.** Above 40em the search field keeps at least `max(16rem, 25%)`
  and takes whatever room the tabs leave. On a phone the search field is at the bottom, the tabs on
  the left and the theme switch on the right.
- **Tabs that don't fit go into a "More" menu.** The bar shows as many tabs as fit, from the first,
  then More with the number of the others. A tab on the bar is at most 12rem wide.
- **Which tabs are on the bar depends only on the width**, never on the current tab, which isn't
  moved onto the bar. More gets room for the number or for the name of any tab in the menu, up to
  10rem. When the current tab is in the menu, More shows its name, cut only where the row has no
  room for it.
- **The server renders More and a menu of every tab**, and the script only hides them. Until it
  runs, the tabs that don't fit are clipped at the bar's edge, so nothing moves down. Without
  JavaScript the bar scrolls sideways.
- **The menu is a disclosure**, a button and a list of links, not an ARIA menu. Escape and a click
  or focus outside close it.
- **The bar stays at the top while the page scrolls under it** (`position: sticky`), on a blurred
  strip of the page's colour from the window's top edge to below the pills, side to side. The
  strip fades in as the bar sticks, so at the page's top it doesn't cut the corner glow.
- **A change of tab shows the page from its top**, with or without the script: the panels' scroll
  margin is taller than everything above them.
- **The page reaches the screen's edges** (`viewport-fit=cover`). The bar, the phone's search
  field and the page's sides keep clear of the safe-area insets, which are 0 outside phones.
- **In iOS Safari the glow fades out towards the browser's bars.** Safari clips fixed layers to
  the area between its bars and paints the bars one flat colour, so the glow can't reach under
  them; the fade only hides the edge. Added to the Home Screen, the page fills the screen.

### Widget tiles

- **Figures never overlap.** Every figure column is as wide as the widest figure the format
  allows, and as its label's widest word. Figures shrink in steps only where a tile is too narrow
  for three.
- **The layout follows the labels**, with no words or widths in the CSS, so nothing moves when
  the figures arrive.
- **A tile's labels line up, and each value sits on its own label.** Where one figure has a bar,
  the others leave its room above their values. CSS can't tell the rows of wrapped figures apart,
  so a row without a bar under one with a bar leaves that room too.
- **Colour is never the only sign of a warning.** The status glyph shows which tile needs
  attention, and lightness shows which figure. The one warning colour per theme is at least 3:1
  from the other figures and from every ground it sits on.

### Tile status

- **The server checks the tile's address**, in the background and only while someone looks. Any
  answer below 500 counts as up, including forward auth's login redirect.
- **Responses carry a short key per tile**, never the checked address, which may be an internal
  host.
- **Each locale picks words that read naturally**, not word-for-word translations.

### Icons

- **Icons are the deployer's files**, in `icons/` next to the config, and Porch serves them
  itself, so the browser never calls a third party. Icon responses forbid scripts, which an SVG
  can carry.
- **A file per theme** is two images in the page, and CSS hides the one that doesn't match.
- **A logo is drawn whole** on the tile's tint, with no crop or rounded clip. A logo that vanishes
  in one theme gets a file per theme, never a filter.

## Rejected

The top bar:

- Links in the top bar (`header.links`): they took the tabs' room, and on a phone they wrapped
  into a second row. Search finds them anyway.
- Fitting such links in a menu of their own, or in one shared with the tabs: a second group, an
  order and icons in a menu, for what search already does. Icons alone on a phone: the name is
  lost, and the icons still take the tabs' width.
- A sideways-scrolling tab bar: nothing shows that it scrolls, and finding a tab is slower than in
  a menu.
- A tab count in the config: it hides tabs where there is room.
- One button with every tab: two clicks even with two tabs.
- A second row of tabs: where the tiles start would depend on the tab names.
- A sidebar: it takes width from the tiles.
- Moving the current tab onto the bar, or room for More only as wide as the current name: the
  tabs on the bar would change with every change of tab.
- Keeping the search field at its least width while tabs are in the menu, so the tabs never
  shift: a gap before the theme switch, to avoid a shift that is only sideways.
- For the search field: 20rem (too narrow on wide screens with many tabs, or too wide for any tab
  on mid-sized ones), a larger share (hides tabs on common laptop widths), 14rem (cuts the Polish
  placeholder), or a rem cap on the tab bar (hides tabs on wide screens).
- No cap on a tab's name, or 14rem: one long name costs several tabs.
- An opaque strip under the bar, or one shown at the page's top: it cuts the corner glow with an
  edge.
- A `position: fixed` bar: the page would need room reserved under it.
- A script that scrolls back on a change of tab: switching must work without JavaScript.
- Scrolling a new tab's panel to just below the bar: a switch at the page's top would still jump
  past the clock.
- A `theme-color` per theme: Safari 26 ignores it, and tints its bars from the page's background
  and from a sticky or fixed element at the edge.
- On iOS, the glow as the page's own background, which scrolls under Safari's toolbar: the glow
  would leave the corners as the page scrolls, unlike every other browser.
- A fixed glow taller than the window: Safari clips it at its bars anyway.
- `apple-mobile-web-app-status-bar-style: black-translucent`: it only applies on the Home Screen,
  and its white status bar text is unreadable in the light theme.

The policy:

- A nonce for the theme script: the Service Worker's cached page would reuse it.
- The theme script as a file: a blocking request before the first paint.
- Tile colours as classes, a generated `<style>` or per-colour hashes: more code, or a header that
  grows with the tiles, for no gain over an attribute that can't run script.
- `Content-Security-Policy-Report-Only` first: the page is the same in every deployment, so the
  end-to-end tests see every violation, and it needs a route to report to.
- Trusted Types: the page has no HTML sinks.
- A hash for a `<noscript><style>`: a second hash for two rules. Safari 16 lacks
  `@media (scripting: none)`, so only its viewers without JavaScript lose the fallback.
- A `<meta>` tag instead of the header: `frame-ancestors` is ignored there.

The page and widget tiles:

- A tile's colour from its name alone: neighbouring tiles would often match.
- Preloading the fonts: Chromium then delays the first paint of every cached tab.
- `swap` for Space Grotesk: the clock would change face in view.
- `size-adjust`ed fallback faces: fallbacks differ per system, and `local()` can't name SF.
- `optional` for both faces: a first visit almost always drew the fallback.
- Columns sized to the values: the labels would move when the figures arrive.
- Room for a bar under every value: a gap between value and label where there is no bar.
- Labels pushed to the bottom (`margin-top: auto`): a label that wraps puts the others out of line.
- The bar under the label: it parts the bar from its value.
- "kcal" in the labels, or the unit once on the description line: Polish labels would wrap, and
  the line gets cut and fails for mixed units.
- For labels: shorter words, wider fixed columns, smaller type, one figure per row, or
  hyphenation. Each costs every locale, or breaks words that fit.
- `grid-auto-flow: dense` to fill holes in a row: it changes the order.
- Ages as a date and time: wider, and the server doesn't know the viewer's time zone.
- CLDR's relative-time and plural rules: a dependency for forms never shown.
- Rounding ages to the nearest unit: a limit would show as passed before it is.
- Unit symbols in code, or decimal size steps: languages differ (French uses Kio), and apps count
  in 1024s.
- Rates in bits per second: apps show bytes per second, in the steps of their sizes.
- ISO codes after an amount: too wide in Polish ("-888 tys. USD"). Symbols before it in English:
  a figure's unit always follows its value. So an amount shows a short symbol from the locale
  files, or none.
- U+2212 for the minus: every fallback face would need checking.
- 0 for a negative count: it would say a person is at their goal.
- Red for the warning: it reads as "down".
- An icon as a CSS `mask-image`: the CSP would have to allow `data:`.

Tile status:

- A scheduler probing all the time: work when nobody looks.
- Probing from the browser: it can't reach internal hosts and would leak them.
- "Running": Porch only knows the address answered.
- A separate warning icon: the name would lose room on every tile.
- A coloured dot alone: fails WCAG 1.4.1.
- Visible words: they covered names on narrow tiles, mixed styles, and changed shape.
- Showing only problems: a healthy watched tile would look unwatched.

Icons:

- A built-in icon set: tens of MB, a licence to manage, and a release for every new icon.
- Fetching icons by name on the server: it needs internet and a third party.
- `<picture>` with `prefers-color-scheme`, or an SVG with its own: they follow only the device,
  not the theme switch.
- One `<img>` with a script swapping `src`: the wrong file shows first, and offline it fails.
- A CSS `background-image`: the first switch shows a blank square.
- Per-icon loading hints to cut the typing delay: the delay comes from the probe's own key
  presses, not from each icon.
- A CSS filter to recolour: many owners forbid it.

## Traps

- **`--figure-min` is measured on Linux**, where figures are widest. `TestGridFollowsTheFigureWidth`
  recomputes the breakpoints from it: if you change one, change the other.
- **A warning decided at fetch time can disagree with the age shown**, right at the limit.
- **Down wins over any figure.**
- **Two scripts know half each**: `status.ts` the status and `widgets.ts` the figures. The result
  must not depend on which answers first ("the warning and its words follow whichever answer
  comes last" in `web/e2e/widgets.spec.ts`).
- **The right icon file must show from the first paint, without a script.** That works because
  `data-theme` is set before the stylesheet applies.
- **A page that doesn't scroll has no scroll timeline**, so the top bar's strip is hidden unless its
  animation runs. Shown by default, it would cut the glow on every tab that fits the window.
- **Icons are never loaded lazily** (`TestPageIconsAreNeverLoadedLazily`). Lazy icons paint after
  the first paint, and the hidden file of a pair never loads, so a theme switch would need a
  request and fail offline.
