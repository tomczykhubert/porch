# AGENTS.md

Porch is a fast, typing-first start page and new-tab page for self-hosted apps. The server is Go
(`cmd/`, `internal/`), the client TypeScript (`web/`), the test stand-ins are in `tools/`.
[`docs/scope.md`](docs/scope.md) says what Porch is and is not, and
[`docs/development/architecture.md`](docs/development/architecture.md) maps the code. Before changing behaviour, read the
matching file in [`docs/development/decisions/`](docs/development/decisions/README.md).

## Product rules

- Nothing deployment-specific in code. Hosts, groups, apps, identity providers, languages and
  places are configuration or a documented default.
- Secrets come only from environment variables or files named in the config. Never put them in
  the config file, the repository, logs, errors or responses.
- Separate audiences on the server. A response for one audience never holds another audience's
  items or data.
- Speed and session behaviour are requirements. A change to the page, the Service Worker or the
  session check keeps the e2e session scenarios and the speed measurement passing.
- User-facing strings live in locale files.

## Code

- Write the obvious version first. Use reflection, generics, channels or a new abstraction only
  when the obvious version is clearly worse, and say why in a comment.
- One function does one job, in about 40 lines at most. `main` only parses flags and dispatches.
- Order a file top-down: the entry point first, helpers below in the order they are used.
- Name things by what they are in the product (tile, audience, session), not by how they are
  built.
- Add code only with a caller in the same PR.
- Don't repeat logic, but don't merge two things only because they look alike today.
- Prefer the standard library. Give a reason for a new dependency in the PR.
- Wrap errors with context (`fmt.Errorf("load config: %w", err)`) and report them once, in `main`
  or the HTTP handler.
- Log with `log/slog` in the server. Print to stdout or stderr only as a CLI command's output.
- Keep interfaces small and declare them where they are used.
- In TypeScript, keep logic (search, folding, ranking) in pure functions, apart from code that
  touches the page.
- Keep the page free of `<style>` elements and event handlers, and give an inline script its hash through
  `inlineScripts` in `internal/server/server.go`, or the Content-Security-Policy blocks it.
- Make every link, button and tab clickable over at least 3rem × 3rem. The visible shape may be
  smaller.
- In CSS, size text and the space around it in `rem`, in steps of 0.125rem. Breakpoints are in
  `em`; borders, shadows and decoration in px.
- Draw a new element from the scales at the end of `web/src/styles/theme.css` (radius, shadow,
  blur, motion, hover wash, fonts) and give it the states of its kind in
  [`ui.md`](docs/development/decisions/ui.md#the-look); a value the scale lacks changes the scale,
  not one element.
- A component's styles go in its file in `web/src/styles/`, with its phone rules. `page.css` only
  imports those files, in the order the rules must have: a rule that must win comes later.
- Format only with `make fmt`.
- In a workflow, a checkout sets `persist-credentials: false`, and a value from the event or an
  earlier step reaches a `run:` script through `env:`, never as `${{ … }}` inside the script.
  `uvx zizmor .github/workflows` checks both.
- Comment only to explain a workaround or a hidden invariant, in a line or two. Every package
  starts with a comment saying what it is for.

## Tests

- Reproduce a bug with a failing test first, then fix it. Mark that test "Regression test for #N:
  <what>".
- Test behaviour through the package's API, with cases in tables and names that describe the
  behaviour.
- Run it before saying it works: tests, the app, the speed measurement.
- Look at visual changes in both themes, at desktop and phone width, before asking for review.

## Skills

- **Add a config key**: add the field, with `doc` and `example` tags, to its type in
  `internal/config/config.go`. A check that depends on other values goes in `validate.go`. Add
  error cases with positions to `config_test.go`, then run `make generate` and commit the schema
  and the docs it rewrites.
- **Add a type that decodes itself**: implement `unmarshalNode` and `jsonSchema` in
  `internal/config/types.go`, as `URL` does.
- **Send new data to the client**: add it to a type in `internal/api`, run `make generate`, and use
  the generated type in `web/src`.
- **Add a command**: write a function that returns an error, call it from `runCommand` in
  `cmd/porch/main.go`, and add it to `usage`.
- **Add a widget**: follow [`docs/development/adding-a-widget.md`](docs/development/adding-a-widget.md). To change one,
  read the app's section of [`docs/development/decisions/widget-apps.md`](docs/development/decisions/widget-apps.md) first.
- **Add a locale**: follow [`CONTRIBUTING.md`](CONTRIBUTING.md#adding-a-locale).
- **Add an end-to-end test**: add a `*.spec.ts` to `web/e2e` and import `test` and `expect` from
  `./test`, which waits for each page's Service Worker so one test can't add requests to the next.
  Config the test needs goes in `web/e2e/porch.yaml`. Run `make e2e`.
- **Test behind forward auth**: run the app behind `tools/authproxy`, as `make dev` does, and drive
  it through `/_control/state`.

## Workflow

1. Open an issue first for a feature or a larger change, to agree on the approach. A small fix,
   docs or cleanup can go straight to a PR.
2. Branch from `main` as `<type>/<issue>-<short-description>`, e.g. `feat/23-diacritic-folding`,
   or `<type>/<short-description>` without an issue.
3. Title commits and PRs as [Conventional Commits](https://www.conventionalcommits.org/): `feat`,
   `fix`, `docs`, `test`, `ci`, `chore`, `refactor` or `perf`, with an optional scope. The PR
   title becomes the commit and the changelog line, so write it for users. Mark a breaking change
   with `!`.
4. Before opening a PR, reread the diff as a reviewer would and run a simplification pass
   (`/simplify`).
5. Open a PR that closes its issue, if it has one. Never push to `main` or merge your own PR.
6. Update the docs in the same PR: a change of structure in `docs/development/architecture.md`, a decision in
   the matching file in `docs/development/decisions/`, with what was rejected, in a sentence or two.
7. When a review corrects something that applies to everyone, add it here as one line. Remove
   rules that no longer apply.

## Writing

- Write in English, in short, plain sentences. Leave out what the reader can see in the diff or CI.
- A PR gives the problem and the change in one to three sentences under "What". Without an issue,
  the problem is stated there. Under "Tested", say in one to three sentences what was checked by
  hand. Put screenshots of UI changes in `<details>`.
- Agents give the maintainer the full details of their checks in chat, not in the PR.
- An issue gives the problem from the user's side and the proposal, in a few sentences. When it
  records a decision, it says in one sentence what was rejected and why.
- Docs are for a reader who wasn't there: no references outside the repository, no transient
  state ("for now", "until #N"), no numbers that drift.
- In `docs/development/decisions/`, follow the rule at the top of its
  [README](docs/development/decisions/README.md#decisions): what belongs there, and one home for each fact.
- Use backticks only for code, paths and keys.
