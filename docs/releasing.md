# Releasing

How a release happens, and what is checked by hand before and after it: the parts CI cannot run.
Why it works this way: [design §4.10](design.md#410-releases-image-quick-start-and-port).

## How a release happens

- **The release PR.** On every push to `main`, the Release workflow (`release.yml`, running
  release-please) keeps one PR open, titled `chore: release X.Y.Z`. It holds the next version and
  its section of `CHANGELOG.md`, both from the squash titles merged since the last release.
  release-please rewrites the PR only when the version or that section changes, so after a merge
  that changes neither (a hidden type, the same day) the PR falls behind `main`. It force-pushes
  its branch, so never commit to it by hand. The changelog lists `feat`, `fix` and `perf`; when
  only other types were merged, there is no release PR.
- **The version**, before 1.0 ([why](design.md#410-releases-image-quick-start-and-port)): a
  breaking change (`!` in the PR title, as in `feat(config)!: …`) bumps the minor number, anything
  else the patch number. A new minor release can also be chosen: see
  [A new minor release](#a-new-minor-release).
- **Merging the release PR** publishes the release. Before merging it, go through
  [the checklist](#before-merging-the-release-pr). The merge makes the Release workflow create
  the tag `vX.Y.Z` and a GitHub Release whose notes are the changelog section. The release starts
  the Image workflow (`image.yml`), which publishes `:X.Y.Z`, `:X.Y` and `:latest`.
- **A broken release** is fixed with a new release. A published tag is never moved or deleted;
  release immutability, a repository setting, enforces it.
- **No draft releases.** `draft` stays unset in `release-please-config.json`: a draft release has
  no tag until it is published, so release-please could not find its last release.
- **Without the bot**, if release-please fails: in a PR, set the version in
  `.release-please-manifest.json` and add its section to `CHANGELOG.md`, and run
  `make check-release` in that PR (CI runs it only on release-please's branch). Merge it, then
  publish the release on its merge commit (not on `main`, which may have moved):

  ```sh
  gh release create vX.Y.Z --target <merge commit SHA> --title vX.Y.Z --notes-file <the section>
  ```

  The image is published the same way.

## Setting up the Release workflow

The Release workflow acts with a GitHub App's token: what it does with that token starts other
workflows (CI on the release PR, the image build on the release), which `GITHUB_TOKEN` cannot.
To set it up, or again:

1. **Create the App**: your account's Settings, Developer settings, GitHub Apps, New GitHub App.
   - Name: any free name, such as `porch-release`. Homepage URL: the repository's address.
   - Webhook: untick "Active".
   - Repository permissions, read and write: Contents (the tag, the release, the release PR's
     branch), Pull requests (the release PR) and Issues (the release PR's `autorelease:`
     labels). Metadata, read-only, is set by itself. No other permission, no account
     permission.
   - Where it can be installed: "Only on this account".
2. **Install it on this repository only**: the App's page, Install App, your account, "Only
   select repositories", `porch`.
3. **Its key**: on the App's settings page (General), copy the **Client ID**, and under "Private
   keys" choose "Generate a private key": a `.pem` file is downloaded.
4. **In the repository's settings**:
   - Environments, New environment `release`; under "Deployment branches and tags" choose
     "Selected branches and tags" and add the branch `main`. Create it before the first run that
     names it: a workflow that names a missing environment creates it with no branch limit and
     no secret.
   - in that environment, the secret `RELEASE_APP_PRIVATE_KEY`: the whole `.pem` file, with its
     BEGIN and END lines. Keep no other copy outside a password manager. It is not a repository
     secret: any workflow run on any branch can read those, and this key can write to the
     repository. Only the release job names the environment, so only a run on `main` gets it.
   - in Secrets and variables, then Actions, the repository variable `RELEASE_APP_ID`: the
     Client ID (the numeric App ID also works). It stays a variable outside the environment: it
     is public, and knowing it gives no access.
5. **The `main` ruleset**: "Require branches to be up to date before merging" stays on. It
   protects releases: a release PR that has fallen behind `main` cannot be merged until "Update
   branch", which runs its checks again, among them the one that the quick start names the
   release ([A new minor release](#a-new-minor-release)).

`release.yml` asks for a token with only those three permissions (`permission-*`), whatever else
the App is given.

- **Rotating the key**: generate a new private key on the App's page, replace the `release`
  environment's secret, re-run the latest Release run, then delete the old key on the App's page.
- **A Release run fails with "refusing to allow a GitHub App to create or update workflow"**
  (release-please updating its branch after `main` changed a file in `.github/workflows/`): give
  the App "Workflows: Read and write", accept the new permission on its installation, add
  `permission-workflows: write` to the token in `release.yml`, and re-run.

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

## A dry run with a pre-release

When the Release or Image workflow changes, try it with a pre-release before the next release.
Release immutability is on, so a published release's tag can never be reused: the pre-release
gets a tag of its own.

1. Publish a pre-release from `main`, with the coming version and `-rc.N`:

   ```sh
   gh release create vX.Y.Z-rc.1 --prerelease --target main --title "vX.Y.Z-rc.1 (dry run)" \
     --notes "Dry run of the release process; deleted after it."
   ```

2. The Image workflow runs on the `release` event and pushes only `:X.Y.Z-rc.1`:
   - `docker buildx imagetools inspect ghcr.io/tomczykhubert/porch:X.Y.Z-rc.1` lists
     `linux/amd64` and `linux/arm64`, and `:X.Y` and `:latest` still show the last release;
   - `docker run --rm ghcr.io/tomczykhubert/porch:X.Y.Z-rc.1` logs `version=vX.Y.Z-rc.1` (stop it
     with Ctrl-C).
3. Delete the pre-release (`gh release delete vX.Y.Z-rc.1 --yes`) and its image in the
   package's settings. Its tag name cannot be used again, so if something failed, fix it in a PR
   and repeat with `-rc.2`.
