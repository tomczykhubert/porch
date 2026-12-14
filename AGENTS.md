# AGENTS.md

Rules for anyone (people and coding agents) changing this repository.

## The project

Porch is a fast, typing-first start page and new-tab page for self-hosted apps, behind any
forward-auth proxy or none.

Read first:

- [`docs/design.md`](docs/design.md): what Porch is for, every decision with the alternatives
  rejected and why, and the failure modes the tests cover. Read it before changing behaviour.
- [`docs/architecture.md`](docs/architecture.md): where the code is, how the parts connect, and
  how to add a config key, a command or a test.
- [`CONTRIBUTING.md`](CONTRIBUTING.md): how to build, run (`make dev`) and test.

## Product rules

- **Nothing deployment-specific in code**: no hosts, groups, apps, identity provider, language or
  place hard-coded. All of it is configuration or a documented default.
- **Secrets** come only from environment variables or files referenced by the config; never in the
  config file, the repository, logs, errors or responses.
- **Audiences are separated on the server**: a response for one audience never contains another
  audience's items or data.
- **Speed and session behaviour are requirements**, not polish: a change that touches the page,
  the Service Worker or the session check must keep the e2e session scenarios and the speed
  measurement passing.
- **User-facing strings** live in locale files, never in templates or code.

## Language

Code, comments, docs, issues, commit messages and PRs are in English.

## Code style

The aim is code a newcomer can read top to bottom. In practice:

- **Readable over clever.** Write the obvious version first. Use reflection, generics, channels
  or new abstractions only when the obvious version is clearly worse, and say why in a comment.
- **One function, one job**, short enough to read without scrolling (about 40 lines as a guide).
  `main` only parses flags and dispatches; each command is its own function.
- **Files read top-down**: the file's main entry point first, helpers below in the order they
  are used.
- **Names say what a thing is in the product** (tile, audience, session), not how it is built.
- **Comments explain why**, not what the code already says. Every package starts with a comment
  saying what it is for.
- **Docs and comments are for a reader who wasn't there**: no references to things outside the
  repository (mockups, chats); no transient state ("until #N lands", "for now"); no numbers that
  drift (state the rule; evidence goes in [design §9](docs/design.md#9-testing-and-measurement)
  or the PR); and a comment changes in the same commit as the code it describes.
- **Code only with a caller.** No mechanism or option without a user in the same PR; ideas for
  later go into an issue, not into the code.
- **Don't repeat logic**, but don't merge two things only because they look alike today.
- **Standard library first.** A new dependency needs a reason in the PR description.
- **Errors carry context** (`fmt.Errorf("load config: %w", err)`) and are reported in one place,
  at the top: `main` (exit code) or the HTTP handler (status and log line).
- **Logging**: `log/slog` in the server; plain output to stdout/stderr only as the result of a
  CLI command (`validate`, `schema`).
- **Tests** check behaviour through the package's API; cases in tables; test names describe the
  behaviour.
- **Issue numbers in test comments** take one form: "Regression test for #N: <what>" above the
  test that guards that bug, or a trailing "(#N)" where the issue is a reference; never as history.
- **Interfaces** are small and declared where they are used ("accept interfaces, return
  structs").
- **Touch targets**: the clickable area of a link, button or tab is at least 3rem × 3rem (48 px at
  the default size). The visible shape may be smaller if its clickable area extends around it.
- **Sizes in CSS**: font sizes, and the sizes and spacing around text, are in `rem`, in steps of
  0.125rem (2 px at the default 16 px): whole pixels that still follow the reader's font-size
  setting; breakpoints in `em`. Borders, shadows and decoration stay in px.
- **TypeScript**: the same rules; logic (search, folding, ranking) in pure functions, separate
  from code that touches the page.
- **Formatting** only with the repository's tools (`make fmt`: gofmt, and Biome with
  `web/biome.json`); another formatter rewraps lines the change never touched.
- **Before opening a PR**, reread the whole diff as a reviewer would and run a simplification pass
  (agents: `/simplify`); fix what it finds before asking for review.

## Workflow

1. Every change starts from an issue.
2. Branch from `main` as `<type>/<issue>-<short-description>`, e.g. `feat/23-diacritic-folding`.
3. Commits follow [Conventional Commits](https://www.conventionalcommits.org/)
   (`feat`, `fix`, `docs`, `test`, `ci`, `chore`, `refactor`, `perf`), with an optional scope:
   `feat(search): fold diacritics with one table for all locales`. A PR title becomes the squash
   commit and its changelog line, and the squash keeps no body: write the title for users, and
   mark a breaking change with `!` (`feat(config)!: …`).
4. Open a PR that closes the issue and says **what was verified and how** (commands run, their
   output, screenshots for visual changes, measurements for speed changes).
5. Never push to `main`; never merge your own PR. The maintainer reviews and merges.
   Bot PRs (Dependabot, release-please) are exempt from the issue and branch-name rules; the
   maintainer still reviews and merges them.
6. **Keep the docs current in the same PR**: a change of structure updates
   `docs/architecture.md`; a decision (a choice between alternatives) is recorded in
   `docs/design.md` with what was rejected and why; not history, who asked, one deployment's setup
   or measurement logs, which go in the PR.
7. **Turn corrections into rules**: when a review corrects how something was done and the lesson
   applies to anyone working here, add it to this file as one line (details go to `docs/`, with
   a link). Remove rules that no longer apply.

## Verification

- Run it before saying it works: tests, the app, the measurement. Paste the evidence in the PR.
- Bugs: reproduce with a failing test first, then fix.
- Visual changes: screenshots in both themes, desktop and phone width.
