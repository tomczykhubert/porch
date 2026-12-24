# Authentication and audiences

## Problem

Porch sits behind a forward-auth proxy that knows the viewer and their groups. Admins should see
servers and consoles, and everyone else should see the apps they use. One audience's data must
never reach another audience's browser, even when Porch's port is exposed by mistake.

How to set up the proxy is in [`reverse-proxy.md`](../../reverse-proxy.md), and how audiences are
written in [`configuration.md`](../../configuration.md#audiences).

## Decision

- **One instance reads the proxy's headers**, and only from the addresses in `trusted_proxies`.
- **In `forward` mode, only the proxy may talk to Porch, and only for a logged-in user.** Any
  other request gets a 403. `/healthz`, which shows nothing, is the one exception. Anonymous
  viewers exist only in `none` mode.
- **Header lines.** Groups lines are joined with the configured separator, not HTTP's comma, and
  then split, so groups sent one per line (Traefik) all count. A second user line gets a 403.
- **Separation happens on the server.** Each request filters the config once
  (`Config.ForAudiences`). The page, the search index, widget data and notifications are built from
  that copy, and routes get only that copy, through one wrapper.

Rejected:

- Treating requests that arrive around the proxy as anonymous: an exposed port would show
  everything meant for everyone, with no login.
- Refusing several groups lines: it breaks Traefik. A visitor's own line gets through only a proxy
  that already breaks [rule 4](../../reverse-proxy.md#rules-for-every-setup).
- One audience per viewer, with the first match winning: every shared item would have to list
  every audience.
- Case-insensitive or normalised user names: "Alice" and "alice" may be two accounts.
- `groups` and `users` in one audience: it would read two ways. Allowing it later breaks nothing,
  but taking it back would.
- Any-of only, with "in both" split across levels: the line that matters wouldn't say who sees the
  item.
- Two tiles per app, one with the widget: they drift, and some viewers see the app twice.
- A widget's `audiences` as one more level: `[family]` under an admins' tile would reach no one,
  while reading as if family saw it.
- Checking audiences in each builder, or hiding items in the client: a new endpoint could forget,
  and hiding is not separation.

## Traps

- **A new route goes through the wrapper**, and a new kind of data is built from the filtered
  copy. `TestAdminDataNeverReachesOtherViewers` covers the page and `/api/notifications`; a new route
  needs its own case.
