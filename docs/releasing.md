# Releasing

What to check by hand before a release is tagged: the parts CI cannot run.

## Before tagging

- **Docs review.** Read `AGENTS.md`, `docs/architecture.md` and `docs/design.md` against the code
  and fix what has drifted.
- **Manual Safari check.** Go through the session scenarios
  ([design §5.2](design.md#52-design)) in Safari: Playwright's WebKit is not Safari. Also, with
  Porch open in one tab, log out in another, then come back to Porch with the back button (a
  back-forward cache restore). It must go to the login. This is the one session case Playwright
  cannot drive (#89).
- **README screenshots.** If the look changed since the last release, run `make screenshots`, look
  at the images in both themes and commit them.
- **Quick start image tag.** On each minor release, bump the image tag in
  `examples/quickstart/compose.yaml` and its copy in the README together (a test fails if only one
  changes; the image workflow checks the tag against the release version on tag pushes).
- **Proxy examples.** Run the examples in `examples/proxies/` as full stacks against the release
  candidate: log in, check audiences per user, log out and come back (it must go to the login), a
  forged direct request to Porch refused with 403, forged groups through the proxy ignored. For a
  first release, run every example; later, the examples whose files or the auth code changed.

## After tagging

- **Quick start on a clean machine**, logged out of GHCR: `docker compose up -d`, open the page,
  `docker compose run --rm porch validate`. This also checks that the image can be pulled.
