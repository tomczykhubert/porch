# AGENTS.md

Rules for anyone (people and coding agents) changing this repository.

## The project

Porch is a fast, typing-first start page and new-tab page for self-hosted apps, behind any
forward-auth proxy or none. Read [`docs/design.md`](docs/design.md) before changing behaviour:
it records the decisions, the rejected alternatives and the failure modes the tests cover.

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

## Workflow

1. Every change starts from an issue.
2. Branch from `main` as `<type>/<issue>-<short-description>`, e.g. `feat/23-diacritic-folding`.
3. Commits follow [Conventional Commits](https://www.conventionalcommits.org/)
   (`feat`, `fix`, `docs`, `test`, `ci`, `chore`, `refactor`, `perf`), with an optional scope:
   `feat(search): fold diacritics with per-locale tables`.
4. Open a PR that closes the issue and says **what was verified and how** (commands run, their
   output, screenshots for visual changes, measurements for speed changes).
5. Never push to `main`; never merge your own PR. The maintainer reviews and merges.

## Verification

- Run it before saying it works: tests, the app, the measurement. Paste the evidence in the PR.
- Bugs: reproduce with a failing test first, then fix.
- Visual changes: screenshots in both themes, desktop and phone width.
