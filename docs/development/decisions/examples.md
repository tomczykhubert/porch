# Examples

## Problem

Readers see and copy the sample config, the test fixtures, the screenshots and the proxy examples.
These should look real and really work, without naming anyone's deployment, using logos Porch may
not use, or committing a working secret.

## Decision

- **Real app names, but no real deployment.** The sample, the docs and the fixtures may name
  well-known apps, never one deployment's hosts, users, groups or app list. An app's address is
  under `*.example.com` or 192.0.2.0/24.
- **Logos are used unchanged, and only with a published licence or logo terms**, recorded in
  `examples/icons/NOTICE.md`. They are not in the image. A tile whose owner's terms a start page
  can't follow, such as Proxmox's, keeps its initial.
- **Screenshots show the sample**, with fixed figures, clock and weather.
- **One proxy example per pairing of proxy and login service.** A login service that runs as one
  small container with file-based settings goes in the compose file; a larger one is linked.
- **No secret is committed.** The reader creates the secret files: a committed working login would
  sit on a page meant to be exposed.
- **Third-party images are pinned to a minor tag** (a patch tag where there is no minor one), and
  the reason for each setting of a proxy or login service is a comment beside it in the example.

Rejected:

- Invented app names: they looked like no real start page and hid which app a widget reads.
- A copy of authentik's compose file: it would drift with each release.
- Running full stacks with login services in CI: large images, real TLS and DNS, and an OIDC
  provider. They are on the [release checklist](../releasing.md).

## Traps

- **Readers copy the examples as they are**, so an example never leaves out a setting that is
  only safe in its own layout, and never turns a check off for every reader.
- **The docs quote the example files**, and `TestReverseProxyPageQuotesTheExampleFiles` keeps the
  two equal.
