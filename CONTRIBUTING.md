# Contributing to Porch

This page is the how-to: setting up, running the tests, and adding a widget or a locale. The rules
every change follows (product rules, code style, workflow) are in [`AGENTS.md`](AGENTS.md).

## Before you start

- Every change starts from an issue. Open one (there are forms for a bug, a feature and a widget),
  or comment on an existing one, before a large PR, so the approach can be agreed first.
- Before proposing a feature, read the goals and non-goals in
  [`docs/design.md` §2](docs/design.md#2-goals-non-goals-anti-goals). The rest of `design.md`
  records each decision with the alternatives rejected; read the part you are changing.
- [`docs/architecture.md`](docs/architecture.md) maps the code: where each part is, how they
  connect, and how to add a config key, a command or a test.

## Setup

Requirements: Go 1.27+, Node.js 26 (`.node-version`) and make. Docker only for `make image`,
`make check-examples` and `make check-proxy-configs`.

```sh
make dev
```

Then open <http://localhost:8000>. `make dev` runs:

- Porch with [`examples/porch.yaml`](examples/porch.yaml) on `127.0.0.1:7672`;
- [`tools/authproxy`](tools/authproxy/main.go) in front of it on `localhost:8000`, a stand-in
  for a forward-auth proxy: every request waits 200 ms (the cost of a real auth check), then is
  forwarded with `Remote-User` / `Remote-Groups`, or, when logged out, redirected to a login page
  on another origin (`localhost:8001`);
- [`tools/fakeapps`](tools/fakeapps/main.go) on `127.0.0.1:8090`, which answers like the apps the
  widgets read, from recorded responses. The example's widget tiles and "Up" checks point at it.

You start logged in as `alice` (group `admins`, who sees every tab).
<http://localhost:8001/logout> logs out, and the login page lets you pick `alice` or `bob`
(group `users`, the Home tab only).

The example's widgets take their credentials from `IMMICH_API_KEY`, `JELLYFIN_API_KEY`,
`PROXMOX_TOKEN_ID`, `PROXMOX_TOKEN_SECRET`, `PBS_TOKEN_ID`, `PBS_TOKEN_SECRET`, `SEERR_API_KEY`,
`SONARR_API_KEY`, `RADARR_API_KEY`, `BAZARR_API_KEY`, `CLEANUPARR_API_KEY`, `PAPERLESS_API_KEY`,
`SPARKYFITNESS_KEY_ALICE` and `SPARKYFITNESS_KEY_BOB`, which default to the ones the fake apps
accept. To see your own apps' figures, set them in the environment and point the widgets' `url` at
your apps.

`make dev` builds the client once, at start: restart it after a change in `web/`.

The tests drive the stand-in through its control API:

```sh
curl -s localhost:8001/_control/state                                    # current state
curl -s -d '{"logged_in": false, "denial": "401"}' localhost:8001/_control/state
curl -s -d '{"user": "bob", "groups": ["users"]}' localhost:8001/_control/state
curl -s localhost:8001/_control/requests                                  # request log
```

## Make targets

| Target | What it does |
|---|---|
| `make dev` | The app with `examples/porch.yaml` behind the stand-in, as above |
| `make test` | Go tests (with `-race`) and the client tests (Vitest) |
| `make e2e` | End-to-end tests in Chromium and WebKit (Playwright, `web/e2e`); `make e2e E2E_ARGS=--project=chromium` runs one browser |
| `make perf` | New-tab speed behind the stand-in: a table of medians (Chromium, `web/perf`); `make perf PERF_BASE=<commit>` measures that commit beside it |
| `make screenshots` | Take the README's screenshots into `docs/screenshots/` (Chromium, `web/screenshots`; not run in CI) |
| `make lint` | gofmt, go vet, staticcheck, Biome and the TypeScript type check |
| `make vulncheck` | govulncheck: known vulnerabilities reachable from Porch's code and the standard library (needs network) |
| `make fmt` | Format Go and client code |
| `make generate` | Regenerate the TypeScript types, the config schema and `docs/configuration.md` |
| `make check-generated` | Fail if a generated file is out of date |
| `make build` | `bin/porch` with the client embedded |
| `make image` | The container image for this machine, as `porch:dev` (Docker) |
| `make check-examples` | Parse every compose file in `examples/` (Docker; pulls nothing) |
| `make check-proxy-configs` | Validate the proxy examples' Caddyfiles and Authelia config (Docker; pulls the images) |
| `make check-release` | Fail if the quick start's image tag is not the `X.Y` of the version in the release manifest (CI runs it on the release PR) |

`make help` lists them all.

## Tests

Before the first `make e2e`, `make perf` or `make screenshots`, download the browsers once:

```sh
cd web && npx playwright install chromium webkit
```

`make screenshots` needs the full Chromium this installs, not only its headless shell
(`--only-shell`): the shell draws the glass of the phone's search field and of the palette without
its blur.

Each run has its own ports, so the tests and the speed measurement run beside `make dev`:

| Run | Stand-in | Login page | Porch | Fake apps |
|---|---|---|---|---|
| `make dev` | 8000 | 8001 | 7672 | 8090 |
| `make e2e` | 18000 | 18001 | 18080 | 18090 |
| `make perf` | 19000 | 19001 | 19080 | 19190 |
| `make perf PERF_BASE=…`, the base's side | 19500 | 19501 | 19580 | (shared) |
| `make screenshots` | 20000 | 20001 | 20080 | 20190 |

To run two at once (two clones or worktrees, or a run while another is going), give each its own
base: `PORCH_TEST_PORTS=41000 make e2e` uses 41000, 41001, 41080 and 41090, and
`PORCH_TEST_PORTS=41000 make perf` the base plus 1000: 42000, 42001, 42080 and, for its fake apps,
42190 (with `PERF_BASE=`, also 42500, 42501 and 42580), and `make screenshots` the base plus 2000:
43000, 43001, 43080 and 43190. The base is a whole number from 1024 to 63345, and two runs need
bases at least 3000 apart.
Without the variable the base is 18000. A run on another base writes its copy of the e2e config
under `bin/` and its traces to `web/test-results-<base>/`.

- The end-to-end tests use their own config, [`web/e2e/porch.yaml`](web/e2e/porch.yaml), which
  reaches nothing outside the machine. Entries a new test needs go there.
- The speed budgets are in [`web/perf/budget.ts`](web/perf/budget.ts). A change that makes the page
  faster lowers them in the same PR
  ([design §9](docs/design.md#9-testing-and-measurement)).
- `make perf PERF_BASE=origin/main` (any commit) builds that commit into `bin/perf-base` and
  measures it tab by tab beside your checkout, the way CI does. A laptop is quieter than a CI
  runner, so it shows smaller costs than CI can: use it to see what a change costs before you
  push. `bin/perf-base` is one per checkout, so two runs with different `PERF_BASE`s need two
  checkouts.
- Generated files (`web/src/generated`, `schema/`, `docs/configuration.md`) come from the Go types:
  run `make generate` and commit the result.
- A bug fix starts with a test that fails without the fix.

CI runs "lint, test, build" (`make lint`, `make check-generated`, `make check-examples`,
`make test`, `make build`) and "conventional title" (the PR title, which becomes the changelog
line) on every PR; both must pass to merge. The others are not required, and run only on a PR that
can affect them ([design §4.13](docs/design.md#413-repository-automation)):

- "end to end" (one job per browser, and a last job that passes when both did) and "speed"
  (`.github/workflows/browser.yml`): unless the PR changes only docs,
  Markdown, `examples/` or other workflows.
- "build image" (`.github/workflows/image.yml`, which builds the image for both platforms and runs
  the quick start against it): when what the Dockerfile copies or `examples/quickstart/` changes.
- "govulncheck" (`.github/workflows/vulncheck.yml`, also weekly): when Go code, `go.mod`,
  `go.sum` or the Makefile changes. Not required because a new advisory in the standard library
  can fail it on a PR that did not cause it.
- "validate proxy configs" (`.github/workflows/examples.yml`): when `examples/proxies/` changes.

On a push to `main`, "end to end", "speed" and "govulncheck" run whatever it changes.

To report a vulnerability, see [`SECURITY.md`](SECURITY.md).

### Reading the speed check

The "speed" job measures the PR beside the `main` it would merge into, in one browser on one
runner, tab by tab (30 pairs), and prints a table in its log and on the run's summary page:

| metric | main | PR | PR − main | allowed | budget |
| --- | ---: | ---: | ---: | ---: | ---: |
| typing opens the palette | 92 ms | 96 ms | +3 ms | +40 ms | 180 ms |

- **main** and **PR**: each side's median over its tabs.
- **PR − main**: for times, the median of the differences between paired tabs, which is not the
  difference of the two medians beside it (those move more with the runner); for requests and
  `main.js`, the plain difference.
- **allowed**: how much slower than main typing and tiles may get; **budget**: the absolute
  limits, a backstop. Both are in [`web/perf/budget.ts`](web/perf/budget.ts). Times are checked as
  printed, in whole milliseconds; requests are the upper median over the tabs.
- A time over its budget fails a PR only when main's side, measured beside it, is within that
  budget. When both are over, the line under the table says "runner over budget on both sides"
  and the run does not fail on it. Requests and `main.js` fail on either side.
- When it fails, the log and the summary end with one line per metric that failed, and by how
  much (or with the side and tab whose measurement failed). Look at
  which metric moved and why before anything else: the allowance is above what identical builds
  differ by on CI, so rerunning until it passes hides a real cost. A change that costs time on
  purpose says so, with the numbers, in its PR description; the job is not required to merge.
- A push to `main` is compared the same way with the previous `main`, which shows what that merge
  cost on its own, and there the time budgets hold even when the previous `main` is over them:
  each PR is compared only with the main before it, so costs that add up over several merges show
  only against the budgets on `main`.

## Workflow

The rules (issues, branches, commits, PRs, docs in the same PR, review, visual checks, new
dependencies) are in [`AGENTS.md`](AGENTS.md): Workflow, Verification and Code style. Beyond them:

- Without write access, work in a fork.
- The PR fills in the template: what changed, what was verified and how (commands and their
  output), and which docs were updated.
- The PR title becomes the commit on `main` and the changelog line, so it must be a Conventional
  Commit (`type(scope): what changed`); the check "conventional title" fails otherwise, and
  editing the title reruns it.
- A change to how the page looks may need new README screenshots: `make screenshots`, then look
  at them in both themes before committing them.

Releases are made by the maintainer: after a checklist of manual checks, they merge the release PR
that release-please keeps open. The steps are in [`docs/releasing.md`](docs/releasing.md).

## Adding a widget

A widget is a config struct and one Go file, with tests against recorded answers of the app: a
recipe, when every figure is a number at a fixed place in the app's JSON answers (or the count of
a list there that the app does not page), or handwritten code. The steps are in
[`docs/widgets.md`](docs/widgets.md#adding-a-widget), and the decisions behind them in
[design §7](docs/design.md#7-widgets):

- a widget shows up to three figures, fixed or chosen from a menu of tested names;
- a figure shows as a warning only past a threshold the viewer should act on;
- credentials stay on the server and never reach the browser.

Recorded answers are anonymised before they are committed
([design §4.11](docs/design.md#411-neutral-examples)). To make `make dev` show the widget, add a
fake-app route and a tile to `examples/porch.yaml` (step 7 in `widgets.md`).

## Adding a locale

1. Copy `internal/i18n/locales/en.json` to `<code>.json`. The code is what `<html lang>` and the
   browser's `Intl` take, e.g. `de`.
2. Translate every value:
   - keep the `{placeholders}` (`{engine}`, `{n}`): the code fills them in;
   - put a no-break space (U+00A0) between a number and its unit (`{n} h`), and before a
     `number.*` suffix that starts with a space, so they never break apart onto two lines;
   - set every `number.*` key: the decimal separator and the compact suffixes (e.g. "K" and "M");
   - there are no plural rules, so choose phrasings that read well with any number (`{n} h`);
   - widget labels are short nouns, read as column headers.
3. Add the code to `enum:"en,pl"` on `Locale` in `internal/config/config.go`.
4. Run `make generate` (the schema and `docs/configuration.md`) and commit both.
5. Run `make test`. Three tests guard the locales: `TestLocalesAreComplete` (every key, none
   empty), `TestLocalesKeepThePlaceholders` and `TestConfigAcceptsExactlyTheLocaleFiles`.
6. Run `make dev` with `locale: <code>` in `examples/porch.yaml` (not committed) and check long
   words and long figures at 1280 and 390 px in both themes before asking for review.

The browser formats the time and the temperature with `Intl`, so the client usually needs no
change. A new language may need letters added to the search's folding table (`letterFolds` in
`web/src/search.ts`, [design §6](docs/design.md#6-search-behaviour), "Folding"). The page's font,
Inter, covers only Latin and Latin Extended, so a locale in another script falls back to the
system font.

## Licence

Porch is under the [MIT licence](LICENSE), and contributions are accepted under it. No CLA or
sign-off is needed. The exception is `examples/icons/` and the app logos in the screenshots in
`docs/screenshots/`: they keep their own licences and owners, listed in
[`examples/icons/NOTICE.md`](examples/icons/NOTICE.md).
