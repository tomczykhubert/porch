# Porch — architecture

A map of the code for someone opening it for the first time: what each part owns, how data flows
from the config file to the page, and how to make the common changes. *Why* the product works
this way is in [`design.md`](design.md); this document is about *where*.

Keep it current: a PR that moves responsibilities between packages, adds a package or changes a
flow below updates this file.

## Contents

1. [The parts](#1-the-parts)
2. [From config file to page](#2-from-config-file-to-page)
3. [The config package](#3-the-config-package)
4. [Server and client](#4-server-and-client)
5. [Development tools and CI](#5-development-tools-and-ci)
6. [How to…](#6-how-to)
7. [Non-obvious choices](#7-non-obvious-choices)

## 1. The parts

One Go binary serves everything; the client is TypeScript compiled into files embedded in it.

| Path | Owns |
| --- | --- |
| `cmd/porch` | The binary: flags and the commands `serve` (default), `validate`, `schema`, `healthcheck` (`main.go`; the health check in `healthcheck.go`). Wiring only. `defaultport_test.go` keeps the Dockerfile and the examples on the default port. |
| `internal/config` | The config file: its types, reading and validation with positioned errors, defaults, the JSON Schema, secrets, and watching the file for changes. |
| `internal/server` | HTTP routes (`server.go`: every route, `throughProxy` in forward mode, and `scoped`, which gives a handler only the viewer's part of the config): the page (`page.go` builds what it shows from the config, `colors.go` gives tiles without a colour one from Porch's palette, `search.go` lists what the viewer's search finds, `websearch.go` builds the web search row from the engine presets or the config's template, `templates/page.html` renders it), the client assets (`assets.go`: versioned addresses and their cache headers), the Service Worker script (`worker.go`: `/sw.js` with its config line), the session check (`session.go`: `/api/session` with the viewer's opaque id), the tile status (`status.go`: `/api/status`), the weather (`weather.go`: `/api/weather`), the widgets (`widgets.go`: secrets, keys, `/api/widgets` and the page's placeholders; `widgettls.go`: a widget's HTTP client by its TLS options; `widgetformat.go`: figures formatted per locale, and when they are fresh enough to show), `/healthz`. Reads the current config on every request. |
| `internal/icons` | Serves the icon files from the icons directory next to the config file (`/icons/{name}`), with versioned URLs (only the current version is served `immutable`); read on every call, so files added or replaced while running are picked up. |
| `internal/i18n` | The UI's strings: one JSON file per locale in `locales/`, English as the fallback (`T(locale, key)`). A test keeps every locale complete and the config's accepted locales equal to the files. |
| `internal/live` | The shared store of fetched values (`Store[T]`): the last value at once, one background fetch per key when stale, a wait after a failure, and a bounded wait for the fetch running for a key (`Await`). Widgets, the weather and the tile status keep their values in it. |
| `internal/widgets` | The widgets' fetching, one file per app: handwritten (`immich.go`, `proxmox.go`, `adguard.go`, `alertmanager.go`, `pbs.go`, `backrest.go`, `jellyfin.go`; the last four have menus, which `recipe_test.go` checks through `handwrittenMenus`) or a recipe (`seerr.go`, `sonarr.go`, `radarr.go`, `bazarr.go`, `cleanuparr.go`, `paperless.go`, `sparkyfitness.go`), a value that `recipe.go`, the recipe engine, runs: figures read at fixed places of an app's JSON answers, as numbers or as the count of an unpaged list, some with a bar, the key in a header with a fixed prefix where the app wants one, with one table of failures tested for every recipe and a test that checks each recipe against its config and the locale files (`recipe_test.go`); `widgets.go` holds the `Widget` interface and the raw `Field`, whose units include `Age` (an instant, made an age when formatted), `Bytes` (a size) and `Kcal` (energy, formatted as a count with its symbol); `request.go` (`getJSON`, and `getJSONQuery` for a query, from the config or computed, which errors leave out; `postJSON` for an API asked with POST and a constant JSON body; `basicAuth`, and `optionalLogin` for an app whose own login may be off) is the one way a widget asks its app: a path fixed in code, credentials in headers, no redirect followed, errors that name the method and path, never the address or an answer's body, and a size cap. Tests run against answers in `testdata/`: recorded, or made up in a recorded answer's full shape. See [`widgets.md`](widgets.md). |
| `internal/weather` | Fetches the current weather from Open-Meteo for the clock card, kept in `internal/live` (how often: [design §4.7](design.md#47-clock-weather-and-translations)). Maps WMO codes to an icon and an i18n key. |
| `internal/status` | Checks the tiles' addresses for the tile status labels, only when someone looks, kept in `internal/live`: a known state is served at once, a missing or minute-old one is checked by one background request per address; any answer below 500 (a login redirect too) is up. `Key` names an address without revealing it. |
| `internal/viewer` | Who is looking: the viewer's audiences, from the user and the groups in the forward-auth headers; in forward mode a request not from a trusted proxy, or without a user, is an error. |
| `internal/api` | The data shapes the server sends to the client. TypeScript types are generated from them. |
| `internal/assets` | Embeds the client build output (`dist/`, not committed). |
| `web/` | The client: `page.css` (the Bento Glass look, colour tokens for both themes, self-hosted Inter and Space Grotesk), and TypeScript: `main.ts` reads the boot data (`boot.ts`) and mounts each part below, `tabs.ts` marks the current tab link, `theme.ts` wires the theme switch, `clock.ts` keeps the time current, `weather.ts` shows and refreshes the weather, `status.ts` refreshes the tile status labels, `search.ts` folds diacritics, finds and ranks, `palette.ts` runs the search field and palette, `serviceworker.ts` registers the Service Worker, `session.ts` decides when to check the session and what its answer means, `sessioncheck.ts` runs the check on the page, `widgetstate.ts` decides what each answer of `/api/widgets` means for a widget tile, `widgets.ts` asks for the widget figures and draws them, `sw.ts` is the worker itself (type-checked apart, by `tsconfig.sw.json`, as it has a worker's globals) and `worker-rules.ts` its decisions; end-to-end tests in `web/e2e`; the new-tab speed measurement in `web/perf`; the README's screenshots in `web/screenshots`; bundled by esbuild into `internal/assets/dist`. |
| `web/logo` | The logo: the lockup with the name as outlines (`porch-dark.svg` for dark backgrounds, `porch-light.svg` for light ones; the README shows them) and the icons the page's head links, which `build.mjs` copies into the build: `favicon.svg` (follows the browser's colour scheme), `favicon-32.png` and `apple-touch-icon.png`. The two PNGs are rendered from the SVGs of the same name by `render.mjs` (`cd web && node logo/render.mjs`, with Playwright's Chromium). |
| `tools/authproxy` | A forward-auth proxy stand-in for development and tests (`proxy.go`: the proxy; `login.go`: the login page and control API). Not shipped. |
| `tools/fakeapps` | Answers like the apps the widgets read, from the answers in the widgets' `testdata/`, for `make dev`, the e2e tests, the speed measurement and the screenshots: Immich at `/ok`, `/full` (past the threshold), `/down`; Proxmox at `/pve`; AdGuard Home at `/adguard` (stats and their config), without credentials; Alertmanager at `/alertmanager` (the alerts, and with a filter the recorded answer to `severity!="none"`), without credentials; Proxmox Backup Server at `/pbs`, `/pbs-busy` (a machine overdue and failed tasks, past the thresholds), with the backups moved to the present; Backrest at `/backrest`, `/backrest-busy` (a plan failing and overdue, past the thresholds), by POST only and without credentials, with the backups moved to the present; Jellyfin at `/jellyfin` (one stream playing, one paused); Seerr at `/seerr`, `/seerr-busy` (pending requests and an open issue, past the thresholds); Sonarr and Radarr at `/sonarr`, `/radarr` and `/sonarr-busy`, `/radarr-busy` (a busy queue, unmatched downloads and health issues, past the thresholds); Bazarr at `/bazarr`, `/bazarr-busy` (a health issue, past the threshold); Cleanuparr at `/cleanuparr` (a busy week; 400 to an `hours` that is not an integer, 401 with no body to a request without the key in `X-Api-Key`, an `Authorization` header alone included); Paperless-ngx at `/paperless`; SparkyFitness at `/sparkyfitness` (a day with food), `/sparkyfitness-empty` (nothing logged) and `/sparkyfitness-over` (past the goal), with 500 to any query. Not shipped. |
| `tools/configref` | Writes the configuration reference: the part of `docs/configuration.md` between its two markers, from `config.Reference()`. Run by `make generate`. Not shipped. |
| `examples/` | Sample config used by `make dev` and the tests, with app logos in `examples/icons/` (not in the image; sources and licences in `icons/NOTICE.md`, checked by `TestExampleIconsExistAreUsedAndAreCredited`). `examples/quickstart/` is the README's quick start (`compose.yaml` and `config/porch.yaml`), loaded by `TestExamplesAreValid`, compared with the README by `TestReadmeShowsTheQuickStartFilesVerbatim` and started by `image.yml`. `examples/proxies/<proxy>-<login service>/` are the working setups behind a reverse proxy (`compose.yaml`, `config/porch.yaml`, the proxy's own file), shown in [`reverse-proxy.md`](reverse-proxy.md); `proxyexamples_test.go` checks that each trusts only its proxy's fixed address, gives every service on the shared network its own fixed address with IPv6 off, does not publish Porch, copies the headers Porch reads and uses the quick start's image, that the Makefile's validators use the examples' images, and that each section of the page quotes whole lines of its own example's files. |
| `schema/` | The generated JSON Schema of the config file. |
| `docs/screenshots/` | The README's screenshots (WebP, light and dark), written by `make screenshots`; not in the image (`.dockerignore`). |
| `docs/reverse-proxy.md` | Behind a reverse proxy: the rules for any proxy, the headers by login service and one section per example. Its code blocks are excerpts of `examples/proxies/`, checked by `TestReverseProxyPageQuotesTheExampleFiles`. |
| `docs/configuration.md` | The configuration reference: hand-written text (secrets, addresses, audiences, reload) and a generated table of every key. |
| `docs/releasing.md` | How a release happens, and the release checklist: what is checked by hand before and after a release. |
| `.github/` | The CI workflows (see §5), the PR template and the issue forms (`ISSUE_TEMPLATE/`: a bug, a feature, a widget; blank issues stay allowed), `CODEOWNERS` (who is asked to review every pull request) and `FUNDING.yml` (the links behind the "Sponsor" button). How to contribute: [`CONTRIBUTING.md`](../CONTRIBUTING.md). |
| `SECURITY.md` | The supported versions, what is in scope and how to report a vulnerability privately. |
| `release-please-config.json`, `.release-please-manifest.json`, `CHANGELOG.md` | The release settings, the last released version and the changelog, the last two written by release-please in its release PR (see §5). |

Go commands name the packages explicitly (`./cmd/... ./internal/... ./tools/...`, see the
`Makefile`) instead of `./...`, so they never walk `web/node_modules`.

## 2. From config file to page

```text
porch.yaml ──Watcher.Load / file-system event──▶ Parse ──▶ *Config ──Store.Set──▶ Store
                                                  │                                 │
                                       errors with line:column             Current(), per request
                                                                                    ▼
browser ◀── HTML page: tabs, groups, tiles + BootData as JSON ◀── page handler ◀── newPageView(visible config, via scoped)
   │
   └─ web/src/main.ts reads BootData and mounts the theme switch, clock, weather, statuses,
      widgets, search palette, Service Worker and session check
```

1. `main` parses the flags and `runCommand` runs the chosen command; it is the one place that
   turns a command's error into a message and an exit code. `serve` creates a `config.Store`
   and a `config.Watcher`, and calls `Watcher.Load`: a missing file gives `config.Default()`,
   an invalid one stops the start.
2. `serve` starts the HTTP server and `Watcher.Run`, which waits for file-system events on the
   config file's directory and calls `Watcher.Check`; a valid new file replaces the config in the
   `Store`, an invalid one is logged and ignored.
3. Each request reads `Store.Current()` once and renders from it, so a reload applies to the next
   request and a request never sees half of one config and half of another.
4. In forward mode, every route but `/healthz` is behind `throughProxy`: a request that did not
   come from a trusted proxy for a logged-in user gets a 403 (`viewer.ErrUntrustedSource`,
   `viewer.ErrNoUser`). Every route that shows config items is registered through `scoped`: it
   calls `viewer.Audiences` for the viewer's audiences and `Config.ForAudiences` for the part of
   the config they may see (items of other audiences removed, a widget whose audiences leave the
   viewer out removed from its tile, empty groups and tabs dropped), and gives the handler only
   that copy. No handler can reach the unfiltered config, so an item another audience may not see
   never reaches a response.
5. `newPageView` turns the filtered config into what the page shows (the clock card above the
   tabs, tabs, groups, tiles, and shortcuts in groups and the top bar), and the
   template renders it as plain HTML: the page works before and without any script, except
   widget figures (without JavaScript a widget tile is a plain tile, by a `<noscript>` style). It
   also embeds `api.BootData` as JSON in `<script id="porch-boot">` for the client.

## 3. The config package

The Go types in `config.go` are the single source of truth. Struct tags describe each key:

```go
Theme string `yaml:"theme" default:"system" enum:"system,dark,light" doc:"Default colour theme..."`
```

`yaml` is the key, `required`, `default` and `enum` drive validation and defaults, `doc` is the
description and `example` an example value (YAML), both published in the JSON Schema and in the
configuration reference. Everything else is derived from these types:

| File | Does |
| --- | --- |
| `config.go` | The types (an audience's JSON Schema, "groups or users", written beside it), the forward-auth presets and `applyPresets`, `TrimHeaderSpace` (the one rule for the spaces around a user or group in the proxy's headers, used by `internal/viewer` and by the check of configured user names), `Slug`, and `Default()` (what the smallest valid file, `version: 1`, gives). |
| `audience.go` | `ForAudiences`: the config as a viewer in given audiences may see it; `AudienceList.Admits`, the one rule for whether an `audiences` list lets a viewer through; `Overlaps`. |
| `fields.go` | Reads the struct tags (`fieldsOf`) and applies defaults (`applyDefaults`). |
| `load.go` | `Load(path)` and `Parse(name, data)`: YAML → node tree → decode → presets → validate → `*Config` or `*Errors` (sorted by position). |
| `decode.go` | Walks the YAML node tree alongside the Go types (reflection), collecting every error with its position: unknown keys, keys given twice, wrong types, missing required keys, enum values. One function per kind of value (struct, list, map, scalar). Records where each value and map key came from, so later checks can point at them. |
| `types.go` | Types that decode themselves: `AudienceList` (an item's `audiences`: names, or lists of names a viewer must all be in), `URL`, `CIDR`, `Secret`, `Icon` (a file name or `{light, dark}`), `Monitor` (`false` or `{url}`), `Widget` (keeps its YAML for the widget to validate), `WidgetFields` (a widget's choice of up to three figures; the names it may hold and its defaults are the `enum` and `default` tags of its key, which work for a list of text as for text). Each also gives its JSON Schema. |
| `alertfilter.go` | `AlertFilter`, an Alertmanager widget's `filter`: each item checked as one of Alertmanager's matchers, with its position. |
| `widgets.go` | One struct per widget type, in `widgetConfigs` (which also marks the personal types), and what every type answers the server: `Secrets`, `TLS`, `Audiences`, `Address`, `Fields`, `KeyOptions` (the other keys that change what is fetched or shown), `Personal`. |
| `personal.go` | Personal tiles: `Config.Person` (the one user a personal tile is for, which joins its widget key) and their checks, called from `validateTile`: one audience of one user, and no secret reference shared with another person's personal tile. |
| `validate.go` | Only checks, one function per section: forward auth needs header names and trusted proxies, audiences (each of groups or of users, never both; user names that can match, and only in forward mode), audience names and references (each entry of a widget's `audiences` able to see its tile), rules of a widget type's own keys (`validateWidgetKeys`: credentials that go together, a PBS datastore's name and limit), search engine settings, weather ranges, icon names, colours. |
| `schema.go` | Builds the JSON Schema from the types (`porch schema`, `make generate`). |
| `reference.go` | `Reference()`: the keys as Markdown tables, one per object, from the same types; `SpliceReference` puts them between the markers of `docs/configuration.md` (`tools/configref`). |
| `errors.go`, `suggest.go` | The error list and its formatting; "did you mean" suggestions. |
| `secret.go` | Resolving `{ env }` / `{ file }` references; `Redacted`, which never prints its value. |
| `watch.go` | `Store` (the current config) and `Watcher` (load at start, reload on file events). |

Tests: `config_test.go` pins every error to its exact line, column, path and message, and keeps
every name a widget's menu has offered (`publishedFields`);
`schema_test.go` checks the generated schema file is current and agrees with the parser;
`reference_test.go` checks the reference page is current and lists every key of the schema;
`example_test.go` checks that every value key has an example or a default, and that each example fits its key;
`testdata/full.yaml` is a complete example.

## 4. Server and client

- `internal/server.New(Options)` returns the handler for all routes. The page is rendered into a
  buffer first, so a template error becomes a clean 500, and is served `Cache-Control: private`.
  Assets come from the embedded `dist/`; dotfiles are hidden. The page links them by versioned
  addresses (`/assets/main.js?v=<content hash>`, `assetIndex` in `assets.go`, read once at start):
  only an address naming the current content is served `immutable`, any other is `no-cache`.
- Tabs work without JavaScript: each tab is a `<section id="tab-<slug of its name>">`, the tab
  links point at `#tab-…`, and `page.css` shows the panel named in the URL's fragment, else the
  first one (`:target` and `:has`). Ids come from names, so links survive reordering; the config
  rejects two tabs whose names give the same id.
- Shapes shared with the client live in `internal/api`. `make generate` runs tygo to write
  `web/src/generated/api.ts`; CI fails if that file, the schema or `docs/configuration.md` is stale
  (`make check-generated`).
- The client (`web/`) is bundled by `web/build.mjs` (esbuild) into `internal/assets/dist`, which
  `internal/assets` embeds. Go builds work without a client build thanks to `dist/.gitkeep`; the
  page then has no script.

- **Search.** The page carries everything the viewer's search can find in `BootData.Search`
  (`search.go`: tiles, shortcuts and hidden sites, built from the config already limited to the
  viewer's audiences), so the palette needs no request and answers from the first key; the web
  search row comes in `BootData.WebSearch` (`websearch.go`: the engine's address with `{query}`,
  the row's label and icon). An icon with a file per theme carries both addresses (`iconUrl` and
  `iconDarkUrl`); the page's images and the palette's rows then hold two `<img>` marked
  `light-only` and `dark-only`, and `page.css` shows the one of the page's theme. The server
  renders the field and the palette (`<dialog>`) with their words and icons (the "Visit URL"
  link glyph is a sprite symbol, its label in `BootData.Labels`);
  `search.ts` finds and ranks, recognises a typed address and fills the web search address (pure
  functions), `palette.ts` opens the palette on a click or the first typed character, draws the
  rows and handles the keys.
- **Service Worker.** With `service_worker: true` (the default) `main.ts` registers `/sw.js` after
  the page has loaded. `worker.go` serves the built `sw.js` after one line,
  `const PORCH_WORKER = {version, precache, enabled}`. The precache list is every client file but
  the worker. The version changes with the build and the switch, so browsers install a new worker.
  The worker keeps one cache, `porch-<version>`, holding the page, the files and the page's icons;
  it answers the navigation to `/`, versioned files and precached fonts from it, and leaves
  `/api/*`, other origins, unversioned addresses and the script itself to the network. Its rules
  ([design §5.2](design.md#52-design)) are pure functions in `worker-rules.ts`: `iconURLs` reads
  the icons a page links from its text, `storable` and `storablePage` decide what may be stored.

  With `service_worker: false` the page does not register, and the script carries
  `enabled: false`: an installed worker deletes every `porch-*` cache and unregisters itself.
- **Session check.** `sessioncheck.ts` asks `GET /api/session` on load, on `focus` and when the
  page becomes visible, with `redirect: "manual"`. The answer is `{user}` (`session.go`; the id is
  a digest of the name, also in `BootData.user`). `session.ts` decides, as pure functions, when to
  check and what the answer means; leaving deletes the `porch-*` caches, then calls
  `location.replace` once (the rules: [design §5.2](design.md#52-design)).
- **Theme switch.** The server sets `<html data-theme>` from `theme:`; with `theme_switch: true`
  (the default) a small inline script in `<head>` applies the viewer's saved choice
  (`localStorage` key `porch-theme`) before the first paint, and `theme.ts` cycles system → light
  → dark on the button. The button's labels come from the locale files, rendered by the server as
  `data-label-*`.
- **Widgets.** A tile's `widget:` is decoded by type into its struct (`config/widgets.go`).
  `server/widgets.go` (`Widgets`) resolves its secrets (at every fetch), builds its HTTP client from
  its TLS options (`widgettls.go`: also trusting its CA, or checking nothing), keys it
  (`widgetKey`, which also covers the figures chosen with `fields`, the other keys that change
  what is fetched or shown, `KeyOptions`, and a personal tile's person, `Config.Person`), keeps its
  fields in
  `internal/live` and leaves it out when a secret cannot be read; each widget asks its app through
  `widgets/request.go`, which never follows a redirect;
  `widgetformat.go` translates the labels and formats the figures for the locale (an age as of
  the answer, so a kept answer still ages; a size in binary steps) and decides the
  state (`ok` while the figures are younger than the store's TTL, `pending` while a fetch runs,
  `unavailable`). The page never carries figures: it renders placeholders with the last known
  labels (`placeholders`, which starts no fetch), and the template marks them `aria-busy`.
  `GET /api/widgets` (through `scoped`, `no-store`) starts the due fetches, waits up to a second
  for them (`live.Store.Await`) and answers by key. `widgets.ts` asks for it right after load, again
  every 2 s while an answer is `pending` (a round of at most 10 s), then every minute while
  visible, without following redirects; `widgetstate.ts` decides, as pure functions, what each
  answer means ("Offline", "No data", figures kept through a refresh), and `renderWidget` draws
  it. `loneTiles` (`page.go`) marks the plain tiles that span the row where widget tiles take the
  whole row (a phone, and two columns below the span breakpoint in `page.css`). Every breakpoint
  of the grid follows from the figure's width, `--figure-min`; `layout_test.go` does the sums.
- **Tile status.** The page shows each monitored tile's last known state (the page request also
  starts the checks that are due), and `GET /api/status` (through `scoped`, so only the viewer's
  tiles) returns the states by key, never the checked addresses; the client (`status.ts`)
  refreshes them two seconds after load, each minute while the tab is visible, when it is shown
  again and when it is restored from the back-forward cache. The status words the client sets come
  in `BootData.Labels`. On a widget tile the glyph also shows whether a figure is past its
  threshold: `widgets.ts` marks the tile (`tile-warn`), `page.css` shows the warning glyph the
  template put beside the status glyph (or alone, on a widget tile without a status), and
  `showStatusWords` (`status.ts`), called by both scripts, writes the words from the status and the
  mark.
- **Clock and weather.** The clock card's time is set by the browser (`clock.ts`), never by the
  server, so a page served from a cache still shows the right time. The weather comes from
  `GET /api/weather` (registered through `scoped`; 204 without a place, 503 before the first
  reading), kept in `internal/live`, and the page also carries the last reading in
  `BootData.Weather` so it shows at once. Descriptions are translated on the server
  (`internal/i18n`).

## 5. Development tools and CI

- `make dev` runs the app with `examples/porch.yaml` on `127.0.0.1:7672` behind
  `tools/authproxy` on `localhost:8000`, and `tools/fakeapps` on `127.0.0.1:8090`, which the
  example's widget tiles and "Up" checks read. The stand-in delays each request, sets
  `Remote-User`/`Remote-Groups`, and when logged out redirects to its login page on
  `localhost:8001` (or answers 401); after the login it returns only to the stand-in's own
  addresses. Its `/_control/` API lets tests switch user, log out and read
  the request log (see [`CONTRIBUTING.md`](../CONTRIBUTING.md#setup)).
- `make e2e` runs the end-to-end tests (`web/e2e`, Playwright, Chromium and WebKit; `E2E_ARGS`
  passes arguments to Playwright, such as `--project=chromium`) against
  `bin/porch` with `web/e2e/porch.yaml` behind the stand-in, on ports 18080/18000 so they do not
  clash with `make dev`. `PORCH_TEST_PORTS` (default 18000) sets the base of every e2e, perf and
  screenshot port, so runs can go in parallel; `web/e2e/ports.ts` reads it once and both Playwright configs and
  the specs import the addresses from there (a run on another base gets the e2e config with its
  fake-apps address changed, written to `bin/e2e-<base>/porch.yaml` beside a link to the icons).
  That config reaches nothing outside: no weather, status checks only of the fake apps, and the
  tests answer every `*.example.com` address themselves. Its icons are in `web/e2e/icons`.
  `tabs.spec.ts` opens a second Porch on base + 81, without the stand-in (`auth: none`), with
  `web/e2e/tabs/porch-many.yaml`: more tabs than fit, to check the tab bar at several widths.
- `make perf` measures how fast a new tab becomes usable (`web/perf`, Playwright, Chromium only:
  it presses keys over CDP), with the same config behind the stand-in at 200 ms per request, on
  ports 19080/19000 (the e2e base plus 1000), its widgets reading its own `tools/fakeapps` on 19190
  (the e2e config with that address, written to `bin/perf-porch-<port>/porch.yaml` with
  `web/e2e/icons` linked next to it; the start fails if the e2e config no longer names 18090).
  `newtab.perf.ts` drives the browser, `report.ts` computes the medians and the paired
  differences and prints the table (unit-tested with the client tests), `budget.ts` holds the
  limits CI enforces ([CONTRIBUTING](../CONTRIBUTING.md#tests)). `make perf PERF_BASE=<commit>`
  also builds that commit into `bin/perf-base` (`make perf-base`: a `git archive` copy, built with
  its own `make build`) and sets `PERF_BASE_NAME`: `playwright.config.ts` then starts its
  `bin/porch`, with its own e2e config (written to `bin/perf-base-porch-<port>/porch.yaml`, reading
  the same fake apps), behind a second stand-in on 19580/19500, and the test measures both, tab by
  tab, each in its own browser context.
- `make screenshots` takes the README's screenshots (`web/screenshots`, Playwright, the full
  Chromium in new headless mode: the headless shell draws `backdrop-filter` without its blur) into
  `docs/screenshots/`. It runs `examples/porch.yaml` (with its fake-apps address changed by
  `writeConfigWithFakeApps`, written to `bin/shots-porch-<port>/porch.yaml` beside a link to
  `examples/icons`) behind the stand-in as alice, on ports 20080/20000 (the e2e base plus 2000)
  with its fake apps on 20190, and with `HTTPS_PROXY` naming a dead port so the weather never
  leaves the machine. `readme.shot.ts` fixes the clock and answers the page's weather request, waits
  for the figures, statuses and fonts, and re-encodes each capture as WebP in the browser. Not run
  in CI ([design §4.11](design.md#411-neutral-examples)).
- `.github/workflows/check.yml`: the job "lint, test, build" (`make lint`, `make check-generated`,
  `make check-examples`, `make test`, `make build`, and on the release PR only
  `make check-release`, which fails if the quick start's image tag is not the `X.Y` of the
  manifest's version), required to merge, on every PR and push to `main`.
- `.github/workflows/browser.yml`: the jobs "end to end (chromium)" and "end to end (webkit)" (a
  matrix: each runs `make e2e E2E_ARGS=--project=<browser>`; a failed test's Playwright trace is
  uploaded as the artifact `e2e-traces-<browser>`, opened with `npx playwright show-trace`), the
  job "end to end" (`needs` the matrix, `if: always()`, fails unless every browser's job succeeded:
  the one result a PR shows) and the job "speed" (`make perf PERF_BASE=HEAD^1`, with `fetch-depth: 2`: the PR beside the main it would
  merge into, or a push to `main` beside the previous one, there with `PERF_STRICT_BUDGETS=1`; the
  table goes to the log and the job summary), on every push to `main` and on PRs that change more
  than docs, Markdown, `examples/` and other workflows (its `paths` list: everything, then those
  excluded; [design §4.13](design.md#413-repository-automation)). The browser jobs run in
  Playwright's image at the version in `web/package-lock.json`, which the job "playwright version"
  reads ([design §9](design.md#9-testing-and-measurement)).
- `make check-examples` runs `docker compose config` on every compose file in `examples/` (a step of
  the job "lint, test, build"); `.github/workflows/examples.yml` runs `make check-proxy-configs`
  (`caddy adapt --validate` on the Caddyfiles, `authelia validate-config`) only when
  `examples/proxies/**` changes. Starting the full stacks is manual: the
  [release checklist](releasing.md).
- `.github/workflows/image.yml`: builds and smoke-tests the container image, runs the quick start
  against it on pull requests that change what the Dockerfile copies or `examples/quickstart`, and
  publishes it to GHCR (when: [design §4.10](design.md#410-releases-image-quick-start-and-port)).
  The quick start runs before anything is pushed: the job copies `examples/quickstart` out of the
  checkout, tags the built image with the name `compose.yaml` uses, starts it with
  `docker compose up --pull never --wait`, and checks that the page shows the mounted config's tiles
  and that `validate` passes. A published GitHub Release starts it with its tag as `GITHUB_REF`, so
  the version and the semver tags come from the tag. `docker/metadata-action` gives a pre-release
  version only its own tag, and the release's pre-release flag also holds back `X.Y` and `latest`
  (through `with:`).
- `.github/workflows/pr-title.yml`: the job "conventional title", required to merge, fails a PR
  whose title is not `type(scope)!: description` with the types AGENTS.md allows (shell only, no
  token; the title comes in through `env`). The squash title is the commit on `main` and the
  changelog line, so release-please's and Dependabot's own titles must pass too.
- `.github/workflows/release.yml`: on every push to `main`, release-please
  (`googleapis/release-please-action`), with a token of the GitHub App set up in
  [`releasing.md`](releasing.md), keeps the release PR (branch `release-please--branches--main`)
  up to date and, once it is merged, creates the tag and the GitHub Release. Its settings are in
  `release-please-config.json`; the last released version is in `.release-please-manifest.json`.
- In every workflow, the checkout sets `persist-credentials: false` (no job pushes or fetches with
  git afterwards), and values from the event or an earlier step reach a `run:` script through
  `env:`, never as `${{ … }}` inside the script. `uvx zizmor .github/workflows` checks both.
- `make vulncheck` runs govulncheck (`go tool`, listed in `go.mod` beside staticcheck and tygo);
  `.github/workflows/vulncheck.yml` runs it on PRs that change Go code, `go.mod`, `go.sum` or the
  Makefile, on every push to `main` and weekly, on the newest Go patch release (`check-latest`).
  Not a required check ([design §4.13](design.md#413-repository-automation)).
- `.github/dependabot.yml`: monthly version updates for Go, npm (`web/`), Actions and the
  Dockerfile, one grouped PR per ecosystem for minor and patch updates. Their PRs go through the
  same CI as any other.
- `Dockerfile`: Node builds the client, Go cross-compiles the binary, the final image is
  distroless with only `/porch`; its `HEALTHCHECK` runs `porch healthcheck`.

## 6. How to…

**Add a config key.** Add the field with its tags to the right type in `config.go`. If its
validity depends on other values, add the check to `validate.go`. Add error cases to
`config_test.go` (with the exact position) and, if useful, the key to `testdata/full.yaml` and
`examples/porch.yaml`. Give it `doc` and `example` tags that read well in the reference (a test
fails a key that holds text, a number, an address or a secret without an example or a default). Run
`make generate` to update the schema and the reference; commit both.

**Add a type that decodes itself** (a value with its own syntax). Implement `unmarshalNode` and
`jsonSchema` on it in `types.go`, as `URL` does.

**Send new data to the client.** Add it to a type in `internal/api`, run `make generate`, use the
generated TypeScript type in `web/src`.

**Add a command.** Write a function for it that returns an error, call it from a new case in
`runCommand` (`cmd/porch/main.go`), and describe it in the `usage` text.

**Add an end-to-end test.** Add a `*.spec.ts` to `web/e2e` (entries it needs go into
`web/e2e/porch.yaml`, icons it needs into `web/e2e/icons/`) and run `make e2e`. Import `test` and
`expect` from `./test`, not from `@playwright/test`: its `test` waits after each test for the Service
Worker of every page the test opened, so an install that outlives its test cannot add requests to
the next test's count (#148). What the worker, session and font specs share (a visit that installs
the worker, reading its caches) is in `worker.ts`.

**Test behaviour behind forward auth.** Run the app behind `tools/authproxy` (as `make dev`
does) and drive it through `/_control/state`.

## 7. Non-obvious choices

- **A reflection-based decoder** (`decode.go`) instead of plain `yaml.Unmarshal`: the library
  stops at the first error and loses positions; walking the node tree with the types reports
  every problem with its line and column, and lets the schema, defaults and validation come from
  the same struct tags.
- **The watcher watches the directory, not the file** ([design §4.9](design.md#49-config-reload)).
- **`Redacted` keeps the secret behind a pointer**: `fmt` does not call `String()` on unexported
  fields, so a struct printed with `%+v` would otherwise show the value.
- **`Store` is an atomic pointer**: a request reads one complete config, even while a reload
  swaps it.
