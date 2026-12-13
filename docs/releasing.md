# Releasing

How a release happens, and what is checked by hand before and after it: the parts CI cannot run.
Why it works this way: [design §4.10](design.md#410-releases-image-quick-start-and-port).

## How a release happens

- **The release PR.** On every push to `main`, the Release workflow (`release.yml`, running
  release-please) keeps one PR open, titled `chore: release X.Y.Z`. It holds the next version and
  its section of `CHANGELOG.md`, both from the squash titles merged since the last release, and it
  updates itself as `main` moves. release-please force-pushes its branch, so never commit to it
  by hand. The changelog lists `feat`, `fix` and `perf`; when only other types were merged, there
  is no release PR.
- **The version** (before 1.0). `feat`, `fix` and `perf` bump the patch number. A breaking change
  (`!` in the PR title, as in `feat(config)!: …`) bumps the minor number. A new minor release can
  also be chosen: see [A new minor release](#a-new-minor-release).
- **Merging the release PR** publishes the release. Before merging it, go through
  [the checklist](#before-merging-the-release-pr). The merge makes the Release workflow create
  the tag `vX.Y.Z` and a GitHub Release whose notes are the changelog section. The release starts
  the Image workflow (`image.yml`), which publishes `:X.Y.Z`, `:X.Y` and `:latest`.
- **A broken release** is fixed with a new release. A published tag is never moved or deleted;
  release immutability, a repository setting, enforces it.
- **No draft releases.** `draft` stays unset in `release-please-config.json`: a draft release has
  no tag until it is published, so release-please could not find its last release.
- **Without the bot**, if release-please fails: in a PR, set the version in
  `.release-please-manifest.json` and add its section to `CHANGELOG.md`. Merge it, then run
  `gh release create vX.Y.Z --target main --title vX.Y.Z --notes-file <the section>`. The image
  is published the same way.

## What the Release workflow needs

A GitHub App, installed only on this repository. Its token lets the release PR start CI and the
release start the image build, which `GITHUB_TOKEN` cannot. Its repository permissions:

- Contents: read and write (the tag, the release, the release PR's branch);
- Pull requests: read and write (the release PR);
- Issues: read and write (the release PR's `autorelease:` labels);
- Metadata: read (always on).

In the repository's settings (Secrets and variables, then Actions):

- the variable `RELEASE_APP_ID`: the App's Client ID (its numeric App ID also works);
- the secret `RELEASE_APP_PRIVATE_KEY`: a private key generated for the App (the whole `.pem`).

## Fixing a changelog line

A line is the squash title of a merged PR. To change it, edit that PR's description and add:

```text
BEGIN_COMMIT_OVERRIDE
fix(ui): the line as it should read (#123)
END_COMMIT_OVERRIDE
```

release-please reads it in place of the squash title, so keep the type and the PR number. To list
two lines for one PR, put both in the block with a blank line between them. The release PR changes
on the Release workflow's next run, so re-run its latest run (Actions, Release) to see it at once.

## A new minor release

The quick start and the proxy examples pin the `X.Y` image tag. When the next release is a new
minor release (`0.1.x` to `0.2.0`):

1. **Open a small PR that changes the tag** in six places (tests keep them equal):
   `examples/quickstart/compose.yaml`, its copy in `README.md`, and the `compose.yaml` of each
   example in `examples/proxies/` (`caddy-authentik`, `caddy-none`, `caddy-oauth2-proxy`,
   `traefik-authelia`). Title it for users, for example
   `chore(release): the quick start and the examples use the 0.2 image`. It is a separate PR, not
   a commit on the release PR, which release-please would overwrite.
2. **If the release PR already says `0.2.0`** (a breaking change), merge the tag PR as any other.
   **If not**, set the version as a footer of its squash commit:

   ```sh
   gh pr merge <number> --squash --body "Release-As: 0.2.0"
   ```

   In the browser, type `Release-As: 0.2.0` in the merge box's description field, which this
   repository leaves empty. The squash keeps the PR title. Its line is then listed in the
   changelog, under "Other changes", even though `chore` is otherwise hidden. If the merge went
   without the footer, add it to the merged PR's description instead and re-run the Release
   workflow:

   ```text
   BEGIN_COMMIT_OVERRIDE
   chore(release): the quick start and the examples use the 0.2 image (#123)

   Release-As: 0.2.0
   END_COMMIT_OVERRIDE
   ```

3. **Merge the tag PR just before the release PR**: until the release is published, the README
   names a tag that does not exist. If the release PR says a new minor version and the quick
   start does not name it, the release PR's "lint, test, build" check fails
   (`make check-release`).

## Before merging the release PR

- **The changelog.** Read the release PR's section and [fix the lines](#fixing-a-changelog-line)
  that would not read well to users.
- **A new minor release.** The tag PR is merged ([above](#a-new-minor-release)).
- **Docs review.** Read `AGENTS.md`, `docs/architecture.md` and `docs/design.md` against the code
  and fix what has drifted.
- **Manual Safari check.** Playwright's WebKit is not Safari, so in Safari:
  - Go through the session scenarios ([design §5.2](design.md#52-design)).
  - With Porch open in one tab, log out in another, then come back to Porch with the back button
    (a back-forward cache restore). It must go to the login. This is the one session case
    Playwright cannot drive (#89).
  - Follow a tile, then come back with the back button. The restored page must ask for
    `/api/status` again (the Network tab of the Web Inspector), so the tile statuses are current.
    Playwright's WebKit never restores a page from its cache, so the test of this (#156) runs
    only in Chromium.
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

  While the package is private, log in to GHCR first (`docker login ghcr.io`, with a token that
  can read packages).

## After the release

- **The image.** The Image workflow's run for the release passed.
  `docker buildx imagetools inspect ghcr.io/tomczykhubert/porch:X.Y.Z` lists `linux/amd64` and
  `linux/arm64`, and `:X.Y` and `:latest` show the same digest.
- **The release page** reads well.
- **Quick start on a clean machine**, logged out of GHCR: `docker compose up -d`, open the page,
  `docker compose run --rm porch validate`. This also checks that the image can be pulled.

## The first release (v0.1.0)

v0.1.0 is what is on `main` once #117 is merged. It is released while the repository is private;
the repository and the package become public right after it, in the same session (#54).

1. **Set up the App** ([above](#what-the-release-workflow-needs)), then merge the PR that adds
   the Release workflow.
2. **Dry run.**
   - The Release workflow opens the release PR `chore: release 0.1.0`. Leave it unmerged. Its
     checks run, "The quick start names this release" among them, and its changelog lists the
     features and fixes since the first commit.
   - Publish a pre-release from `main`:

     ```sh
     gh release create v0.1.0-rc.1 --prerelease --target main --title "v0.1.0-rc.1 (dry run)" \
       --notes "Dry run of the release process; deleted after it."
     ```

   - The Image workflow runs on the `release` event and pushes only `:0.1.0-rc.1`: `:0.1` and
     `:latest` must not exist yet (`docker buildx imagetools inspect` reports them not found).
     `docker buildx imagetools inspect ghcr.io/tomczykhubert/porch:0.1.0-rc.1` lists
     `linux/amd64` and `linux/arm64`, and
     `docker run --rm ghcr.io/tomczykhubert/porch:0.1.0-rc.1` logs `version=v0.1.0-rc.1` (stop it
     with Ctrl-C).
   - Delete the pre-release and its tag: `gh release delete v0.1.0-rc.1 --cleanup-tag --yes`.
     The `0.1.0-rc.1` image can be deleted in the package's settings.
   - If something failed, fix it in a PR and repeat with `v0.1.0-rc.2`.
3. **Enable release immutability** (Settings, General, Releases, "Enable release immutability"):
   after the dry run and after deleting its pre-release and tag, before merging the v0.1.0
   release PR. A published release's tag can then not be moved or deleted. Deleting an immutable
   release burns its tag name for good, which is why the pre-release goes first. The other
   settings of the switch to public are in #54.
4. **Release.** Go through [the checklist](#before-merging-the-release-pr) and merge the release
   PR. Check the image and the release page as in [After the release](#after-the-release), logged
   in to GHCR; the logged-out quick start waits for step 6. Add a short introduction at the top of
   the GitHub Release (the changelog keeps only the generated lines):

   ```sh
   gh release view v0.1.0 --json body --jq .body > notes.md
   # Write two lines at the top of notes.md: the first public beta, and the README's feature list.
   gh release edit v0.1.0 --notes-file notes.md
   ```

5. **Make the repository and the GHCR package public** (#54). A public package cannot be made
   private again.
6. **Logged out**: the [quick start on a clean machine](#after-the-release); the JSON Schema
   address in `docs/configuration.md` and the schema's `$id` resolve; the README's links work.
