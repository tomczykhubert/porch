# Widgets

## Problem

Live figures make a start page worth opening, but every app's API is different, the figures need
credentials, and some of them belong to one person. They must never slow the page, leak a secret
or another audience's data, look current when they are old, or warn about nothing. How a widget
tile looks is in [UI](ui.md), the choices made for each app in [widget apps](widget-apps.md), and
each widget's figures in [`docs/widgets/`](../../widgets/README.md).

## Decision

- **A warning means "act".** A figure warns only past a fixed threshold that marks something a
  viewer should act on. These never warn: work in progress, something the app fixes by itself,
  what the app did on its own, or a state that is on most of the time.
- **A menu of named figures**, with defaults that work on every installation. A figure some
  installations can't answer goes on the menu but is not a default. A figure that older apps
  answer with a false 0 is not offered.
- **Two kinds**, a recipe or handwritten Go ([which](../adding-a-widget.md)). Both return
  raw fields that the server formats for the viewer's locale, so no widget needs client code.
- **A recipe never does** arithmetic, expressions, filters, dates worked out at fetch time, paths
  built from the config, text values, a default for a missing value, a method other than GET, or
  picking the viewer's own row. The engine grows only within these limits, together with the
  recipe that needs the new reading.
- **A missing figure is an error, never 0.** A figure that is missing, `null` or not a number
  fails the whole widget. The error names where it looked, never the value.
- **Figures are never in the page**, and the answer of `/api/widgets` is never stored. The page
  shows placeholders with the last known labels, so nothing moves when the figures arrive.
- **Only fresh figures.** `/api/widgets` sends figures younger than the store's TTL. Otherwise it
  starts a fetch, waits briefly, and answers "pending". Figures a page received long ago give way
  to the placeholder as soon as a refresh starts.
- **A widget off the page is fetched only for the preview pane.** `/api/widgets` leaves out the
  widgets of `page: false` tiles. The pane asks `/api/widgets?key=K` once it rests on such an app
  for a moment, then as a tile does: every minute and when the page is seen again. Holding an
  arrow through hidden apps asks for none of them. The key is looked up among the viewer's own
  widgets, so another audience's key, or another person's, is not found. The search item carries
  the widget's placeholder labels, so the pane doesn't move when the figures come.
- **The preview pane lists the rest of the menu**, below the tile's figures: the figures of the
  widget's menu that its tile doesn't show, in the menu's order, as label and value in two
  columns. The pane asks for them with `/api/widgets?key=K&menu=1`, by the same key, rules and
  timing as a widget off the page, whether its tile is on the page or not. They are kept apart
  from the tile's, for longer (the server's `menuTTL`), as they are seen only there. The list holds
  eight, the first in the menu's order: the app is never asked for a figure nobody would see.
- **The rest of the menu is tolerant.** Each of its figures is fetched as a tile showing it alone
  would be, sharing requests, and one that fails is left out of the list, never shown as 0: these
  are the figures that are not defaults because some installations can't answer them. The tile's
  own figures stay strict. When every figure fails, the list is empty and the log says why once.
- **Personal widgets are a property of the type**, not a config key.
- **A widget's key** is a digest of what it fetches and shows, with secret references but never
  values. `audiences` stay out, so viewers share one fetch. A personal tile's person goes in.

Accepted trade-offs:

- A placeholder shows on every open, for one round trip.
- Without JavaScript, a widget tile is a plain tile.

Rejected:

- Recipe files in YAML or JSON: a second language, checked at start rather than at compile time,
  that becomes a public contract.
- Templates for paths, headers or values: a templated address can carry a secret into an error.
- JSONPath, dotted paths or an expression language (CEL, `expr`): a parser, megabytes, and the
  features the limits forbid.
- Showing the figures that arrived, with gaps: a field has no "missing" state.
- Figures chosen by a path in the config: a name has a tested meaning, unit and threshold.
- Thresholds in the config: keys to keep stable, for a choice few need.
- Formatting in the browser: raw numbers in the page, and figures that change after appearing.
- Figures in the cached page, or sent marked as old: possibly days old, and personal figures left
  for the next user.
- Fetches started by the page request: a cached page makes no request.
- Fetching the widgets off the page with the page's own, every minute: requests to apps nobody
  looks at, for a pane that is seldom open.
- Off-page figures only from the store, with no fetch: the pane would show nothing for a widget
  no page has asked for lately.
- The rest of the menu fetched with the tile's figures: requests for every tile, every minute, for
  a pane that is seldom open, and a tile failing for a figure it doesn't show.
- A tolerant reading written into each widget: a second way to read every app, where fetching each
  figure on its own keeps one.
- The rest of the menu as a grid of small figures: the labels, which name what a figure counts,
  were cut in a quarter of the pane's width.
- A `personal: true` config key: an author could leave it out.
- One tile for all viewers, each with their own key: a key per viewer, and no data for anyone
  without one.
- Comparing resolved secrets at run time, or resolving links at load: `porch validate` can't see
  the values, and the files may not exist where it runs.
- Runtime plugins in place of compiled-in widgets: Go's `plugin` is fragile.

## Traps

Every widget asks its app through `internal/widgets/request.go`, which guards the first three.

- **Go's `url.Error` prints the whole URL**, so credentials go only in headers
  (`TestGetJSONErrorsNeverShowTheAddress`).
- **Following a redirect sends headers, such as an API key, to the new host.** An address behind
  forward auth redirects to its login (`TestGetJSONNeverFollowsARedirect`).
- **An answer's body may echo the request**, or hold anything, so it never goes into an error.
- **Only widget figures and [notifications](notifications.md) are kept out of the cached page**
  (`TestPageNeverCarriesFigures`, `TestPageNeverCarriesNotifications`). Tile status labels and the
  weather keep their cached-page path.
- **A reload can give a personal tile to someone else** while the first person's figures are still
  fresh. The person in the widget's key keeps those figures from reaching them
  (`TestPersonalTileGivenToAnotherPersonNeverShowsTheFirstPersonsFigures`).
