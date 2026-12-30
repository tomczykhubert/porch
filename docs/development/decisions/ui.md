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
- **The page's colour is one plain colour per theme.** iOS Safari paints its bars in that colour.
- **Behind the content is Porch's wallpaper by default**: hills under a night sky in the dark theme
  (no moon, sharp stars) and hills at dawn in the light one (no sun disc, only its glow).
  `background: plain` shows the theme's colour alone; `background: { image, blur, dim }` shows the
  deployer's image, one file or one per theme, served from `icons/` like an icon.
- **The image is one layer fixed to the window**, covering it, that fades out over 64px at its top
  and bottom on every device, so it meets Safari's flat bars and the page's colour without an
  edge. A scrim of the theme's colour lies over it: 60% in the light theme and 45% in the dark one,
  or the deployer's `dim` in both. `blur` is a CSS filter on that layer, drawn once.
- **Cards stay translucent over an image.** A few tokens differ there: the dark card is its plain
  colour at 52% instead of white at 6%, the pills and the dark bars' track are their plain look
  made opaque, and light `--status-up` is a shade darker. The plain page keeps its own tokens.
- **Over an image, the top bar's strip fades out below the pills**, so its edge shows no line
  across the wallpaper.
- **Porch guarantees contrast on its own wallpaper**, checked by `TestWallpaperContrast` on the
  files. With the deployer's image, or a changed `blur` or `dim`, contrast is the deployer's.
- **Where a column can't hold a widget tile showing three large figures, the tile takes the row**;
  from the window where one of two columns holds it, it never has to. The grid goes edge to
  edge: from the window that holds three such columns it has as many as fit, up to four; below it,
  two, because the server pairs plain tiles for exactly two (`row-wide`). The width and both
  breakpoints follow from `--figure-min`. A fifth column, and each further one, comes only where
  all are 35rem wide, on an ultrawide screen. Rejected: as many of the narrowest columns as fit (on
  a 2560 px screen six, so groups of three or four tiles leave a third of the page or more empty);
  four at every width (on an ultrawide screen tiles are mostly empty); a page of fixed width with
  margins on very wide screens (space left empty).
- **A tile with `page: false` is left out of the page and kept in the search index.** A group
  with no tile and no link on the page is not rendered, header included, and a tab with no group
  left leaves the tab bar, the More menu and the tab results, unless it has an Other apps button.
  Such a tab's address (`#tab-name`) names no panel, so it shows the first tab like any unknown
  fragment, and its apps are found with their group only. The grid counts the tiles on the page
  alone, so a hidden tile is no partner in a row. Its figures are not fetched for the page; its
  status is still checked.
- **A tab's Other apps button is one compact button, not a section of the page.** `other_apps:
  true` on a tab shows a stack of up to four icons of the tab's apps with `page: false`, of the
  viewer's audiences only, then "Other apps", their number and a chevron. Any tab can have one,
  and only the current tab's shows. A tab with nothing on the page but its button stays on the tab
  bar, so its apps keep their tab for `tab:` and their address. Its accessible name is its visible
  words with the number as a text, as the translations have no plural forms.
- **On a computer the button stays in the window's bottom right corner; on a phone it stands at
  the end of the tab.** The corner is read after the tiles and takes no row; the page leaves room
  at its bottom only while the current tab has the button, so the last row is not covered. It is
  over the content, on a translucent ground, and under the palette. On a phone the search field
  already holds the bottom of the window, so the button follows the last group, above the space
  the field has.
- **The button opens the palette on `is:hidden tab:<name>`** (`is:hidden` when the page has one tab)
  ([search](search.md#decision)): every app of the tab off the page is listed there, in one order.
  The qualifiers are plain text in the field, to change or remove. The server renders it hidden
  and the script shows it, as the palette needs the script.
- **The page sends a strict Content-Security-Policy** (a header on `/`): everything from its own
  origin, and no script but `main.js` and the theme script, allowed by its hash. Tile colours stay
  `style` attributes (`style-src-attr`): they are free values from the config, and an attribute
  can't run script.

### The look

- **Shapes come from a few radii**: card, control, item, small and pill, and for an initial a
  share of its box, so it keeps one shape at every size. A menu's radius is its items' and its
  padding, so the corners are concentric.
- **Depth has three levels**: an edge (a card's inner highlight), a float (the More menu, the
  phone's search field and the Other apps button on a computer) and a modal (the palette and the
  list of notifications). Their colour follows the theme. What lifts casts a shadow of its own: a
  tile in its colour, an icon-only link in the theme's.
- **Glass is a translucent ground with a 1px edge.** Cards blur nothing; what lies over the page
  does: the modals and the menu (glass), the top bar's strip, the phone's search field and the
  Other apps button on a computer (bar). On a phone that button stands in the page, with no shadow
  and no blur. The page behind an open modal is blurred only slightly, so it stays recognisable.
- **Text is Inter and figures Space Grotesk.** A section heading is uppercase and muted, with one
  letter spacing everywhere.
- **Inter's non-Latin files are stored on first use**, not when the Service Worker installs, so a
  page in Latin script never downloads them. The first view or two draw another script in the
  system font; a later one sometimes does too, as with Latin text, when the file isn't ready at
  once.
- **Colour is always a token**, except white on an app's colour and black in masks. The accent
  marks keyboard focus and nothing else.
- **A button on a modal has a ground of its own** (`--pill-modal`), lighter in the dark theme: there
  the page's pill has nearly the colour of the modal's glass.
- **A modal closes with Esc, a click beside it or its Close button.** The palette shows the button
  only on a phone, where a long list fills the window and there is no Esc. Rejected: a shorter
  palette there, which costs rows and leaves nothing that says how to close it.
- **States follow the kind of element.** A tile lifts on hover and on keyboard focus; an icon-only
  link does the same, less far. A control, pill or button doesn't move: on hover its text turns to
  `--text`, its ground takes a wash of the text colour, and a bordered one gets `--card-edge-hover`.
  The current tab, More and menu item, and Open, are inverted; a chosen palette row has
  `--row-chosen`; More with its menu open looks as on hover. Focus is one ring, drawn above its
  neighbours. Nothing has a pressed or disabled look, so a control that stays on the page after a
  tap has its hover only where a pointer hovers.
- **Only what lifts moves**, over `--duration-hover`. With reduced motion nothing animates.

### Notifications

- **The card takes the rest of the clock's row**, which is empty without it, at the clock's height
  from three columns. Below, it is a strip under the clock with the newest message on one line.
- **The title is in a row that existed**, with a failed source's note and the number of messages
  left out, so it costs no message. It looks like a group's name.
- **From four columns the newest message is large**, with up to three lines of its text, and the next
  two stand beside it. With three columns the card is one column wide, so its three messages are
  equal, with one line of text each. Rejected: three equal messages at every width (a wide card is
  mostly empty while the text is cut); two larger ones (one message fewer, and no more of its text).
- **A text is cut to the lines it has**, and the server renders the card empty, so it has one size in
  every state.
- **One empty button lies over the card and opens the full list**, so a screen reader still meets the
  title as a heading and the messages as a list, once. It has the hover of a control, which doesn't
  lift. Without a message there is no button.
- **The list is a modal like the palette**, with the same ground and place. It is 52rem wide, for
  text to read; at the palette's full width Hide is far from a short message. A refresh while it is
  open moves neither the focus nor the text being read. The page behind doesn't scroll, and keeps
  the room of its scrollbar.
- **Typing in the list opens the palette in its place**, as anywhere on the page.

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
  strip of the page's colour from the window's top edge to below the pills, side to side.
- **A change of tab shows the page from its top**, with or without the script: the panels' scroll
  margin is taller than everything above them.
- **The page reaches the screen's edges** (`viewport-fit=cover`). The bar, the phone's search
  field and the page's sides keep clear of the safe-area insets, which are 0 outside phones.

### Widget tiles

- **Figures never overlap.** Every figure column is as wide as the widest figure the format
  allows, and as its label's widest word. Figures shrink in steps only where a tile is too narrow
  for three.
- **The layout follows the labels**, with no words or widths in the CSS, so nothing moves when
  the figures arrive.
- **A tile's labels line up, and each value sits on its own label.** Where one figure has a bar,
  the others leave its room above their values. CSS can't tell the rows of wrapped figures apart,
  so a row without a bar under one with a bar leaves that room too.
- **A name takes up to two lines and the description stays, in the room the tile already has**, so
  no tile or row gets taller: on a desktop the space above the figures, on a phone a little of the
  gaps around the icon.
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
- An "All apps" button beside the tabs: a click on the search field already browses, and the
  button took the tabs' room. The field shows the `/` key instead.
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
- A `position: fixed` bar: the page would need room reserved under it.
- A script that scrolls back on a change of tab: switching must work without JavaScript.
- Scrolling a new tab's panel to just below the bar: a switch at the page's top would still jump
  past the clock.
- A `theme-color` per theme: Safari 26 ignores it, and tints its bars from the page's background
  and from a sticky or fixed element at the edge.
- `apple-mobile-web-app-status-bar-style: black-translucent`: it only applies on the Home Screen,
  and its white status bar text is unreadable in the light theme.

Notifications:

- Only "+N more" as the button: with three messages or fewer, nothing would open a cut text or a link.
- The messages unfolding in the page: the tiles below would move.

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

- `page: false` on a group or a tab: hiding every tile already hides the group, and a second place
  to say so could disagree with the tiles.
- One Other apps entry for the whole file, placed among a group's tiles: it tied every tab's apps
  to one group, and a cell that spans two columns needed the server to fill the holes it left at
  each column count.
- In place of the button: a card in the grid (it reads as one more app), a section of small tiles
  (heavy for apps kept off the page) and a lone button without icons (no hint of what is in it).
- A "+N" in the last icon's place: when everything fits there is no way into the palette.
- A dock, a row of icons with names at the end of the tab: it takes a whole row for a few icons, and
  with two apps off the page it is mostly empty. The button at the end of the tab on a computer: a
  row for one button. The button in the top bar: crowded on a phone, where tabs already go into
  "More". A tile-shaped card in a group's grid, or the button in a group's heading line: both read
  as part of that group. The bottom left corner: it covers the first column, which is always full.
- The button unfolding the apps in place: the page below would move, and the palette already
  lists, finds and previews apps. Accepting the old `other_apps: {}` item with a warning: two ways
  to say one thing.
- A glow in the page's corners: Safari 26 cuts fixed layers at its bars and paints the bars flat,
  which leaves an edge, and the plain page looks calmer.
- Opaque glass cards over the wallpaper: the dark cards turned almost black and the tiles' tints
  drowned. Opaque cards in their plain colour: the wallpaper no longer shows through.
- A blur under every card (`backdrop-filter`): work on every scrolled frame.
- A wallpaper file blurred in advance: a deployer's image wouldn't get it.
- A scrim strong enough for any image (91–95%): the image disappears. A dark scrim of 70% or more,
  which single stars would need: the night sky goes grey.
- The same tokens on the plain page and over an image: an opaque pill or track would change the
  plain page where it lies on a pill or a tint.
- A tile's colour from its name alone: neighbouring tiles would often match.
- Preloading the fonts: Chromium then delays the first paint of every cached tab.
- `swap` for Space Grotesk: the clock would change face in view.
- `size-adjust`ed fallback faces: fallbacks differ per system, and `local()` can't name SF.
- `optional` for both faces: a first visit almost always drew the fallback.
- A list in `sw.js` of the scripts the config uses, to store their files at install: made from every
  audience's text, it tells a viewer that someone else has an item in another script; made per
  viewer, it reinstalls the worker when the account changes. Either stores the file only about one
  view earlier.
- Hiding a widget tile's description when its name takes two lines: it would come and go with the
  window's width.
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

The look:

- Tokens for font sizes and spacing: `TestRemSteps` reads sizes as written, and the grid test
  copies the tile's gaps and padding.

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
- **The tokens over an image depend on the order of `styles/theme.css`.** The light block over an
  image comes before the dark blocks, which set its tokens again, so in the dark theme they win.
- **`TestWallpaperContrast` measures areas of 4 × 4 of the wallpaper's pixels**, at every offset.
  A widget's bar, 5 px tall, covers at least that while the image is drawn at most 1.25 times its
  size, max(width / 2560, height / 1600). Windows wider than about 3200 px at 16:10, or very tall
  portrait windows, draw it larger, and the bound is lenient there. Single pixels would hold text
  to a star smaller than its stroke.
- **Over an image, a warning is checked on a tile at rest.** Under the pointer, the stronger tint
  puts the warning's glyph (and, in the light theme, its bar) below 3:1 against its circle and
  track on any ground darker than the page's colour. Text on a hovered tile still passes.
- **The wallpaper's files are made by `web/wallpaper/make.mjs`.** A new file needs the contrast
  test again.
- **Icons are never loaded lazily** (`TestPageIconsAreNeverLoadedLazily`), nor the background's
  images (`TestPageBackground`). Lazy images paint after the first paint, and the hidden file of a
  pair never loads, so a theme switch would need a request and fail offline. The Other apps
  button's icons are lazy: the script shows the button after the first paint, and the Service
  Worker stores every icon the page links, lazy or not.
