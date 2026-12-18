# Backrest

Shows the backup plans of a [Backrest](https://github.com/garethgeorge/backrest), a web UI and
scheduler for restic: by default, the plans Backrest marks overdue, how long ago the newest backup
was, and the plans whose last backup failed.

## Credentials

With Backrest's login off (*Settings → Authentication → Disable Authentication*), as is usual
behind an SSO proxy, the widget needs no credentials. With the login on, it needs a Backrest
user's name and password. Backrest's users have no roles: whoever has the password can do anything
in Backrest.

## Keys

<!-- begin generated keys: backrest; `make generate` writes this table from internal/config; edit the doc and example tags there -->
| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `type` | `backrest` | **required** | Selects this widget. |
| `url` | [URL](../configuration.md#addresses) | **required** | Backrest's address as the Porch server reaches it, directly rather than through the forward-auth proxy. Example: `http://backrest:9898` |
| `username` | [secret](../configuration.md#secrets) | — | A Backrest user, if its login is on. Backrest's users have no roles: each can do anything in Backrest. Set together with password. Example: `{ env: BACKREST_USER }` |
| `password` | [secret](../configuration.md#secrets) | — | That user's password. Set together with username. Example: `{ file: /run/secrets/backrest_password }` |
| `fields` | list of any of `overdue`, `last_backup`, `failing`, `failed`, `added` | `[overdue, last_backup, failing]` | Up to three figures, shown in this order: overdue (plans Backrest marks overdue today, with no successful backup for 1.25 times their schedule's period; a warning above 0), last_backup (how long ago the newest successful backup of any plan was; a warning when Backrest marks that plan overdue), failing (plans whose last finished backup failed; a warning above 0), failed (backups that failed in the last 30 days, all plans together) and added (the data the backups added in the last 30 days, all plans together). overdue and last_backup need Backrest 1.14 or later. |
| `ca` | [secret](../configuration.md#secrets) | — | A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate. Example: `{ file: /run/secrets/ca.pem }` |
| `skip_tls_verify` | boolean | `false` | Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set. |
| `audiences` | [audiences](../configuration.md#audiences) | — | Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile. Example: `[admin]` |

<!-- end generated keys: backrest -->

## Example

```yaml
widget:
  type: backrest
  url: http://backrest:9898
  username: { env: BACKREST_USER }                  # leave both out with Backrest's login off
  password: { file: /run/secrets/backrest_password }
  fields: [overdue, failing, added]                 # leave out for overdue, last_backup, failing
```

## Notes

- The widget is for Backrest 1.14 or later, and is tested against the answers of Backrest 1.15.0.
  `failing`, `failed` and `added` work from 1.6.
- Every figure counts plans, never repositories.
- A plan is overdue by Backrest's own measure, the mark on today in its dashboard, so Porch has no
  limit to set. A plan without a schedule is never overdue, nor is one that never had a successful
  backup. A paused plan turns overdue once its period has passed.
- A backup that ended with warnings is a success. A plan is failing while its last backup that
  finished failed: one still running and one cancelled leave it as it was. A backup running when
  Backrest restarted ends as a failure.
- A dry run (*Dry Run Backup* in a plan's menu) is no backup for `overdue`, but counts as one for
  the other figures: a successful dry run shows as the newest backup and clears a failure.
- `failing` and `last_backup` read each plan's newest 60 backups (before 1.15, only those of the
  last 30 days), so a plan whose last success is older shows only in `overdue`. When no plan has a
  successful backup among them, a tile showing `last_backup` has no data.
- `failed` counts every failure of the 30 days, also those a later backup made good, so it does not
  warn: `failing` is the figure to act on.
- `added` is what deduplication left to store, before compression.
- From 1.15, a plan also counts the snapshots Backrest found in its repository with the plan's tag
  and no backup of its own in Backrest's log, each as a successful backup.
- A Backrest with no plans leaves the tile with no data.
- The widget asks only for the summaries of Backrest's dashboard, never for its configuration,
  which holds the paths, the repositories' addresses and the hooks.
