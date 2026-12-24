# Contributing to Porch

This page covers setup, tests and adding a locale. The rules for code, PRs and the workflow are in
[`AGENTS.md`](AGENTS.md), and they apply to people too. Before proposing a feature, read the
[scope](docs/scope.md).

## AI tools

AI tools and coding agents are welcome; Porch is built with them. You answer for what you submit:
read the diff, run it, and be ready to explain it.

## Setup

You need Go 1.27+, Node.js 26 (`.node-version`) and make. Docker is only needed for `make image`,
`make check-examples` and `make check-proxy-configs`.

```sh
make dev
```

Then open <http://localhost:8000>. Porch runs with [`examples/porch.yaml`](examples/porch.yaml)
behind [`tools/authproxy`](tools/authproxy/main.go), a stand-in for a forward-auth proxy that adds
200 ms to every request, like a real auth check. [`tools/fakeapps`](tools/fakeapps/main.go) answers
like the apps the widgets read, from recorded responses, and like ntfy, so the widgets and the
notifications work without real keys.

You start logged in as `alice`, who sees every tab. <http://localhost:8001/logout> logs out, and
the login page lets you pick `alice` or `bob`, who sees only Home. To see your own apps, set their
keys in the environment (the names are in `examples/porch.yaml`) and point the widgets' `url` at
them.

`make dev` builds the client once, so restart it after a change in `web/`.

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
| `make test` | Go tests (with `-race`) and the client tests (Vitest) |
| `make e2e` | End-to-end tests in Chromium and WebKit; `E2E_ARGS=--project=chromium` runs one browser |
| `make perf` | New-tab speed behind the stand-in; `PERF_BASE=origin/main` measures that commit beside your checkout, as CI does |
| `make lint` | gofmt, go vet, staticcheck, Biome and the TypeScript type check |
| `make generate` | Regenerate the files that come from the Go types: the TypeScript types, the config schema and the key tables in the docs. Commit the result |

`make help` lists the rest.

## Tests

Before the first `make e2e`, `make perf` or `make screenshots`, install the browsers:

```sh
cd web && npx playwright install chromium webkit
```

`make screenshots` needs the full Chromium, not only its headless shell (`--only-shell`), which
draws the glass effects without blur.

Each kind of run uses its own ports, so tests run beside `make dev`; to run two of the same kind at
once, see [`web/e2e/ports.ts`](web/e2e/ports.ts).

- The end-to-end tests use [`web/e2e/porch.yaml`](web/e2e/porch.yaml), which reaches nothing
  outside the machine.
- The speed budgets are in [`web/perf/budget.ts`](web/perf/budget.ts). A change that makes the page
  faster lowers them in the same PR.

CI runs "lint, test, build" and "conventional title" on every PR, and both must pass to merge. The
other checks run only when a PR can affect them and aren't required: "end to end" and "speed"
(skipped for docs-only changes), "build image", "govulncheck" and "validate proxy configs".

### Reading the speed check

The "speed" job measures the PR beside the `main` it would merge into, 30 tabs each, and prints a
table:

| metric | main | PR | PR − main | allowed | budget |
| --- | ---: | ---: | ---: | ---: | ---: |
| typing opens the palette | 92 ms | 96 ms | +3 ms | +40 ms | 180 ms |

- **main** and **PR** are medians over the tabs. **PR − main** is the median of the differences
  between paired tabs, so it can differ from the two medians beside it.
- **allowed** is how much slower than `main` a time may get; **budget** is the absolute limit.
- A time over its budget fails the PR only when `main`, measured beside it, is within that budget.
  Requests and `main.js` size fail on either side.
- When it fails, find which metric moved before rerunning: the allowance is already above runner
  noise. If the cost is intended, say so with the numbers in the PR.

## Pull requests

- Without write access, work in a fork.
- The "conventional title" check fails a PR whose title is not a Conventional Commit
  (`type(scope): what changed`).
- A change to how the page looks may need new README screenshots: run `make screenshots`, check
  them in both themes, and commit them.

To report a vulnerability, see [`SECURITY.md`](SECURITY.md). Releases are described in
[`docs/development/releasing.md`](docs/development/releasing.md).

## Adding a widget

Follow [`docs/development/adding-a-widget.md`](docs/development/adding-a-widget.md).

## Adding a locale

1. Copy `internal/i18n/locales/en.json` to `<code>.json`, where the code is what `<html lang>`
   takes, e.g. `de`.
2. Translate every value:
   - keep the `{placeholders}`;
   - put a no-break space (U+00A0) between a number and its unit (`{n} h`), and before a
     `number.*` suffix that starts with a space;
   - set every `number.*` key: the decimal separator and the compact suffixes ("K", "M");
   - there are no plural rules, so pick phrasings that work with any number;
   - widget labels are short nouns, read as column headers.
3. Add the code to `enum:"en,pl"` on `Locale` in `internal/config/config.go`.
4. Run `make generate` and commit the result.
5. Run `make test`.
6. Run `make dev` with `locale: <code>` in `examples/porch.yaml` (don't commit it) and check long
   words and figures at 1280 and 390 px in both themes.

A new language may need letters added to the search's folding table (`letterFolds` in
`web/src/search.ts`). The page's font, Inter, covers Latin, Cyrillic, Greek and Vietnamese; other
scripts fall back to the system font.

## Licence

Porch is under the [MIT licence](LICENSE), and contributions are accepted under it. No CLA or
sign-off is needed. The exception is `examples/icons/` and the app logos in `docs/screenshots/`,
which keep their own licences, listed in [`examples/icons/NOTICE.md`](examples/icons/NOTICE.md).
