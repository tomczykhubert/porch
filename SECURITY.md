# Security policy

## Supported versions

The latest minor release (`X.Y`, the tag the quick start pins) gets security fixes. Older minor
releases do not: update to the latest one.

## Reporting a vulnerability

Report it privately through the repository's Security tab:
[Report a vulnerability](https://github.com/tomczykhubert/porch/security/advisories/new). Please do
not open a public issue or pull request for it.

Include the version or image tag, the configuration that matters (without secrets) and the steps
to reproduce.

## What is in scope

- Trust in the `Remote-User` and `Remote-Groups` headers and in `trusted_proxies`.
- Audience separation: one audience's items or data in another audience's response, including
  items of an audience of users (`users:`) reaching another viewer, and a personal widget's figures
  (SparkyFitness) reaching anyone but the tile's person.
- Secrets or widget credentials reaching the browser, logs or errors.
- The Service Worker serving one user's cached page to another user.

## What is not in scope

- Bugs in the reverse proxy or the identity provider in front of Porch.
- A setup the [reverse proxy rules](docs/reverse-proxy.md#rules-for-every-setup) warn against,
  such as Porch reachable without going through the proxy.

## What to expect

Porch has one maintainer and the response is best effort: a first answer within about 7 days. A
confirmed vulnerability is fixed in a patch release and published as a security advisory that
credits the reporter, unless they prefer not to be named.
