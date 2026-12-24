# Architecture

A map of the code for someone opening it for the first time: what each part owns and how a request
flows. It names where to look, and the code and its comments say the rest. Why Porch works this way
is in [`decisions/`](decisions/README.md), how to make the common changes is under "Skills" in
[`AGENTS.md`](../../AGENTS.md), and how to build, run and test is in
[`CONTRIBUTING.md`](../../CONTRIBUTING.md).

## The parts

One Go binary serves everything. The client is TypeScript, compiled into files the binary embeds.
Every Go package starts with a comment saying what it is for.

| Path | Owns |
| --- | --- |
| `cmd/porch` | The binary: flags and commands. Wiring only. |
| `internal/config` | The config file: its types, reading and validation with positioned errors, defaults, secrets, the part of it an audience may see, reloading when the file changes, and the generated schema and reference. |
| `internal/server` | Every HTTP route: the page, the JSON API the page calls, the Service Worker script and the client's files. |
| `internal/viewer` | Who is looking: the viewer's audiences, from the user and groups in the proxy's headers. |
| `internal/api` | The data shapes the server sends to the client. The client's TypeScript types are generated from them. |
| `internal/live` | The store of values fetched from elsewhere: the last value at once, one background refresh per key. Widgets, notifications, the weather and the tile status keep their values in it. |
| `internal/widgets` | Fetching the widgets' figures, one file per app, and the one way a widget asks its app. |
| `internal/status` | Checking whether the apps behind the tiles answer. |
| `internal/notifications` | Reading the messages ntfy keeps, for the card beside the clock. |
| `internal/appclient` | The HTTP client for the deployer's apps, shared by widgets and notifications: each app's TLS options, no redirects, errors without addresses. |
| `internal/weather` | Fetching the weather for the clock card. |
| `internal/icons` | Serving the deployer's icon files. |
| `internal/i18n` | The UI's strings, one file per locale. |
| `internal/assets` | Embedding the client's build output. |
| `web/src` | The client: `page.css`, which only imports the styles in `styles/`, one file per part of the page in the order the built `page.css` has them, and one TypeScript module per part of the page, mounted by `main.ts`. `sw.ts` is the Service Worker. Decisions are pure functions in modules of their own (`search.ts`, `browse.ts`, `query.ts`, `preview.ts`, `session.ts`, `tabs.ts`, `widgetstate.ts`, `worker-rules.ts`), apart from the modules that touch the page. |
| `web/e2e`, `web/perf`, `web/screenshots` | Playwright: the end-to-end tests, the new-tab speed measurement and the README's screenshots. |
| `web/logo` | The logo and the icons the page's head links. |
| `web/wallpaper` | Porch's built-in wallpapers and the script that draws them. |
| `tools/` | Stand-ins and generators for development and tests, [below](#tools-and-ci). Not shipped. |
| `examples/` | The sample config `make dev` runs, the README's quick start, and working setups behind a reverse proxy. Go tests load them and compare the docs that quote them. |
| `schema/` | The generated JSON Schema of the config file. |

## From config file to page

```text
porch.yaml ──load at start / file-system event──▶ Parse ──▶ *Config ──▶ Store
                                                    │                     │
                                         errors with line:column   Current(), once per request
                                                                          ▼
browser ◀── HTML page + boot data as JSON ◀── page handler ◀── the viewer's part of the config
   │
   └─ main.ts reads the boot data and mounts each part of the page
```

1. `main` parses the flags and `runCommand` (`cmd/porch/main.go`) runs the chosen command. `serve`
   loads the config into a `config.Store`: a missing file gives `config.Default()`, an invalid one
   stops the start.
2. A `config.Watcher` reloads the file when it changes. A valid file replaces the config in the
   store; an invalid one is logged and ignored.
3. Each request reads `Store.Current()` once and renders from it, so a reload applies to the next
   request and no request sees parts of two configs.
4. In forward mode every route but `/healthz` is behind `throughProxy`, which answers 403 unless
   the request came from a trusted proxy for a logged-in user. Every route that shows config items
   is registered through `scoped` (both in `internal/server/server.go`): it asks `viewer.Audiences`
   who is looking and gives the handler only the copy `Config.ForAudiences` returns. No handler can
   reach the unfiltered config ([auth and audiences](decisions/auth-and-audiences.md)).
5. `newPageView` (`internal/server/page.go`) turns that copy into what the page shows, and the
   template renders it as plain HTML, so the page works before and without any script.
   `placeInGrid` (`internal/server/grid.go`) marks the plain tile that has no partner where widget
   tiles take the row, so no row of a group's grid has a hole. A tab with `other_apps: true` gets an
   Other apps button for its apps off the page (`newOtherAppsView`). The page also embeds
   `api.BootData` as JSON for the client: the viewer's search index, the labels the client sets,
   the last weather reading and the viewer's opaque id.
6. `main.ts` mounts each part of the page from the boot data. `mountPalette` returns what other
   parts may open the palette for (`Palette`): the Other apps button (`otherapps.ts`) opens it on
   the tab's apps off the page, with `is:hidden tab:<name>` in the field (`query.ts`).

## The config package

The Go types in `internal/config/config.go` are the single source of truth, and struct tags
describe each key:

```go
Theme string `yaml:"theme" default:"system" enum:"system,dark,light" doc:"Default colour theme..."`
```

The decoder, the defaults, the validation, the JSON Schema in `schema/` and the key tables in
`docs/configuration.md` and `docs/widgets/` are all derived from these tags; the package comment
lists them. The decoder walks the YAML node tree alongside the types, so every error carries its
line and column. Checks that depend on other values are plain functions in `validate.go`.
`make generate` rewrites the schema, the key tables and the client's types, and CI fails when one
is stale ([configuration](decisions/configuration.md)).

## Flows across server and client

These cross several files on both sides. The rules behind each are in the linked decisions.

### Service Worker

The client's files are built by `web/build.mjs` into `internal/assets/dist` and linked from the
page by versioned addresses (`internal/server/assets.go`). `internal/server/worker.go` serves
`/sw.js`: the built `sw.ts` after one line of config naming the version, the files to store and
whether the worker is enabled. A new build or a change of the `service_worker` key changes that
line, which is how browsers notice a new worker.

The worker keeps one cache per version. It answers the navigation to `/`, versioned files and
fonts from it, and leaves `/api/*` and everything else to the network. What it may store and serve
is decided by the pure functions in `worker-rules.ts`. With the key off, the page does not
register a worker, and an installed one deletes its caches and unregisters itself
([session and instant load](decisions/session-and-instant-load.md)).

### Session check

The page carries the viewer's opaque id in its boot data. `sessioncheck.ts` asks
`GET /api/session` (`internal/server/session.go`) when the viewer comes to the page or back to it,
without following redirects. `session.ts` decides, as pure functions, when to check and what the
answer means. When the session is gone, the page deletes the worker's caches and then navigates
once, so the proxy sends the browser to its login
([session and instant load](decisions/session-and-instant-load.md#traps)).

### Widgets

1. A tile's `widget:` is decoded by its type into that type's struct
   (`internal/config/widgets.go`).
2. `internal/server/widgets.go` resolves the widget's secrets, builds its HTTP client and its key,
   and keeps what it fetches in `internal/live`.
3. The widget (`internal/widgets`, a recipe or handwritten Go) asks its app through `request.go`
   and returns raw fields.
4. `internal/server/widgetformat.go` translates the labels, formats the figures for the locale and
   decides the state: fresh, pending or unavailable.
5. The page never carries figures. It renders placeholders with the last known labels, and
   `widgets.ts` asks `GET /api/widgets`, which starts the due fetches, waits briefly and answers by
   key. `widgetstate.ts` decides what each answer means for a tile, and `widgets.ts` draws it.
6. A tile off the page has no element to draw into. The palette's preview pane builds a stand-in
   of it (`standin.ts`) and asks `GET /api/widgets?key=K` for that widget alone, through the
   same rounds. The route looks the key up among the viewer's widgets and answers 404 otherwise.
7. The pane also lists the rest of a widget's menu (`menu.ts`), from `GET /api/widgets?key=K&menu=1`.
   `widgets.NewMenu` fetches each of those figures as its own widget, over one client that makes a
   request they share once, and leaves out the ones that fail. The server keeps them in a store of
   their own.

The rules are in [widgets](decisions/widgets.md), and the steps for a new one in
[`adding-a-widget.md`](adding-a-widget.md).

### Notifications

1. The page has an empty card of a fixed size when the viewer has a source, so nothing moves and the
   cached page holds no message.
2. `notifications.ts` asks `GET /api/notifications` (`internal/server/notifications.go`) in the same
   rounds as the widgets (`rounds.ts`).
3. `internal/notifications` starts the reads that are due, one per set of topics and login, and
   answers with the messages of the viewer's own sources. `history.go` applies ntfy's lines to what
   is known.
4. A click on the card opens the full list (`allnotifications.ts`), a dialog that draws the same
   answer. `hiding.ts` keeps in localStorage which messages this browser hides, and the card and the
   list both show the rest.

The rules are in [notifications](decisions/notifications.md).

### Tile status

The page shows each monitored tile's last known state, and the page request starts the checks
that are due (`internal/status`, kept in `internal/live`). `status.ts` refreshes the labels from
`GET /api/status`, which answers by key and never names the checked addresses. On a widget tile
the same glyph also warns when a figure is past its threshold: `widgets.ts` marks the tile and
`status.ts` writes the words for both ([UI](decisions/ui.md#tile-status)). Tiles off the page are
checked too; `status.ts` keeps the last answer for the preview pane's stand-ins.

The weather takes the same path: the last reading in the boot data, then `GET /api/weather`. The
clock's time is set by the browser, so a cached page still shows the right time.

## Tools and CI

- `tools/authproxy` stands in for a forward-auth proxy: it delays each request, sets the user and
  groups headers, and sends a logged-out browser to its own login page. Its control API lets tests
  switch user, log out and read the request log.
- `tools/fakeapps` answers like the apps the widgets read, from the recorded answers in
  `internal/widgets/testdata`, and like ntfy, from the messages in `internal/notifications/testdata`.
  Its tests also compare the apps' published OpenAPI specs with what the widgets read from it
  (`make check-apis`).
- `tools/configref` writes the generated key tables into the pages under `docs/`.

`make dev`, the end-to-end tests, the speed measurement and the screenshots each run Porch behind
the stand-in, with the fake apps beside it. The targets and how to run them are in
[`CONTRIBUTING.md`](../../CONTRIBUTING.md#make-targets), each Playwright config starts with a
comment saying what it starts and why, and the reasons are in [testing](decisions/testing.md).

Each file in `.github/workflows/` starts with a comment saying what it runs, when and why.

## Why Go, and why no UI framework

- **Go was not chosen for speed.** The new-tab targets are met by the Service Worker serving from
  the browser's cache, which the server takes no part in
  ([session and instant load](decisions/session-and-instant-load.md)).
- **No UI framework on the client.** The server renders the page, which works without script, and
  the client only adds behaviour to it. A framework's runtime would count against the JS budget
  and render again what the server already drew.
