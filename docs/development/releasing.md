# Releasing

release-please keeps one release PR open, and merging it publishes the release. This page is what
CI cannot do: the checks by hand before and after, and the few steps that need care.

## Fixing a changelog line

A line is the squash title of a merged PR. To change it, edit that PR's description and add:

```text
BEGIN_COMMIT_OVERRIDE
fix(ui): the line as it should read (#123)
END_COMMIT_OVERRIDE
```

release-please reads it in place of the squash title, so keep the type and the PR number. To list
two lines for one PR, put both in the block with a blank line between them; a footer such as
`Release-As: 0.2.0` goes on its own line after a blank line. The release PR changes on the Release
workflow's next run, so re-run its latest run (Actions, Release) to see it at once.

## Dependency updates

Dependabot's pull requests are titled `chore(deps): …` and `ci(deps): …`, which the changelog
hides, so routine bumps cut no release. When an update fixes a vulnerability that reaches users (a
Go module, the Go toolchain through the image's `golang` digest, or the font packages), retitle
the PR `fix(deps): …` before merging, so release-please lists it and cuts a patch release.

## A new minor release

The quick start and the proxy examples pin the `X.Y` image tag. When the next release is a new
minor release (`0.1.x` to `0.2.0`):

1. **Open a small PR that changes the tag** in the quick start's `compose.yaml`, its copy in
   `README.md` and the `compose.yaml` of every proxy example; tests keep them equal, and
   `grep -rl 'porch:0.1' README.md examples` lists them. Title it for users, for example
   `chore(release): the quick start and the examples use the 0.2 image`. It is a separate PR, not
   a commit on the release PR, which release-please would overwrite.
2. **Merge it with the version as a footer of its squash commit**, just before the release PR
   (until the release is published, the README names a tag that does not exist):

   ```sh
   gh pr merge <number> --squash --body "Release-As: 0.2.0"
   ```

   In the browser, type `Release-As: 0.2.0` in the merge box's description field, which this
   repository leaves empty. The release PR then says `0.2.0`, and the tag PR's line is listed in
   the changelog under "Other changes", although `chore` is otherwise hidden.
3. **If the footer was forgotten**, release-please leaves the release PR as it was (its changelog
   did not change), still saying `0.1.x`, with its earlier checks green. It is now behind `main`,
   though, so it cannot be merged before "Update branch", which runs "lint, test, build" again,
   and `make check-release` fails. Add the footer under the line in an
   [override](#fixing-a-changelog-line) in the merged tag PR's description, then re-run the
   Release workflow.

## Before merging the release PR

- **The version.** The release PR shows the version you expect, in its title and its changelog
  section, and it is up to date with `main`.
- **The changelog.** Read the release PR's section and [fix the lines](#fixing-a-changelog-line)
  that would not read well to users.
- **A new minor release.** The tag PR is merged ([above](#a-new-minor-release)).
- **Docs review.** Read `AGENTS.md`, `docs/development/architecture.md`, `docs/scope.md` and `docs/development/decisions/`
  against the code and fix what has drifted.
- **Manual Safari check.** Playwright's WebKit is not Safari, so in Safari:
  - Go through the session scenarios ([outcomes](decisions/session-and-instant-load.md#outcomes)).
  - With Porch open in one tab, log out in another, then come back to Porch with the back button
    (a back-forward cache restore). It must go to the login. This is the one session case
    Playwright cannot drive (#89).
  - Follow a tile, then come back with the back button. The restored page must ask for
    `/api/status` again (the Network tab of the Web Inspector), so the tile statuses are current.
    Playwright's WebKit never restores a page from its cache, so the test of this (#156) runs
    only in Chromium.
  - Type a letter that many items match. The palette must show its input and rows, and the rows
    must scroll under the input. Safari 26.5 once showed only the palette's border where
    Playwright's newer WebKit drew it whole (#170).
- **README screenshots.** If the look changed since the last release, run `make screenshots`, look
  at the images in both themes and commit them.
- **Proxy examples.** Run the examples in `examples/proxies/` as full stacks against the release
  candidate: log in, check audiences per user, log out and come back (it must go to the login), a
  forged direct request to Porch refused with 403, forged groups through the proxy ignored. For a
  first release, run every example; later, the examples whose files or the auth code changed.
  The candidate is the newest `:sha-<short>` image, from the Image workflow's latest successful
  run on `main`. The examples name `:X.Y`, so give the candidate that name; Compose then pulls
  only the images it does not have (the proxy, the login service):

  ```sh
  docker pull ghcr.io/tomczykhubert/porch:sha-<short>
  docker tag ghcr.io/tomczykhubert/porch:sha-<short> ghcr.io/tomczykhubert/porch:X.Y
  docker compose up -d --pull missing
  ```

## After the release

- **The image.** The Image workflow's run for the release passed.
  `docker buildx imagetools inspect ghcr.io/tomczykhubert/porch:X.Y.Z` lists `linux/amd64` and
  `linux/arm64`, and `:X.Y` and `:latest` show the same digest.
- **The release page** reads well.
- **Quick start on a clean machine**, logged out of GHCR: `docker compose up -d`, open the page,
  `docker compose run --rm porch validate`. This also checks that the image can be pulled.
