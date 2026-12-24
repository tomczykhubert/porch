# Testing and measurement

## Problem

Speed and session behaviour are requirements, so every change is checked in the browsers people
use, behind a proxy as slow as a real one. CI runners are slow and noisy. A speed check that fails
at random gets ignored, and one that is too loose lets the main promise slip.

The widgets read other projects' APIs, which change without a change here.

## Decision

- **End-to-end tests run behind a forward-auth stand-in** (`tools/authproxy`) that delays every
  request, on Chromium and WebKit. Every
  [session outcome](session-and-instant-load.md#outcomes) is a test.
- **Widget tiles are swept across widths once**, not once per locale, with each text in the
  translation the browser draws widest. The sweep runs again with a very short label: a label too
  wide for three figures in a row widens the columns, which would hide a figure that is too long.
  Checks that hyphenate, or fit several texts in one row, take each locale in turn: they stay at
  one width, so a locale costs little.
- **The speed measurement** opens new tabs behind the stand-in and reports what a person feels:
  when typing opens the palette, measured by a probe that keeps pressing a key, and when the tiles
  are on screen. The targets in [scope](../../scope.md) are printed, not enforced.
- **Regressions are measured against main, side by side.** CI builds the commit's first parent and
  opens alternating tabs of the two builds in one browser. It fails when the median paired
  difference in typing or tiles exceeds an allowance. Only the base's binary and e2e config come
  from the base. The instrument is the checkout's, so changing it can't show up as a difference.
  The allowance still catches one proxy round trip easily. For smaller costs, run
  `make perf PERF_BASE=origin/main` on a laptop.
- **The apps' published OpenAPI specs are checked every week**, apart from pull requests, for the
  paths and keys the widgets read. These are found by experiment: a key is read if a widget's
  figures change when the recorded answer lacks it. A new meaning under an old key goes unnoticed.

Rejected:

- Running the apps in CI to check their APIs: each needs setup and a key.
- A list of the paths and keys to check: it could drift from what the widgets read.
- More tabs on one build: no help when the whole runner is slow.
- Retrying on failure: a real regression becomes a coin toss.
- Raising the allowance or the time budgets: larger regressions would pass. `main.js`'s budget is
  the exception: it stops a sudden jump, and when main has grown to it step by step, it is
  re-derived by its rule in `web/perf/budget.ts`.
- Dropping timing from CI: it is the only check on the main promise.
- One round of each build, two jobs, or stored numbers: the runner drifts within a job, and
  another job is a different machine.
- Element Timing: markup added only for the measurement.
- "Script ready" without key presses: not what a person feels.
- Installing browsers per run instead of using Playwright's image, with a cache, a retry or a
  longer timeout: the slow apt mirror would remain.
- The image tag in the workflow: Dependabot doesn't update job containers.
- `--shard` in place of a job per browser: it splits by file, and the files are uneven.
- `--only-changed`: CSS or server changes can break any scenario.
- More workers in one job: the stand-in has one global logged-in state.

## Traps

- **Check a face by the width it draws**, as `web/e2e/fonts.spec.ts` does. `document.fonts.check`
  returns true while the page draws a fallback.
