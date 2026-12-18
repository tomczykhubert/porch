# Cleanuparr

Shows what a Cleanuparr, which removes stalled, failed and malicious downloads from the queues of
Sonarr, Radarr and the other *arr apps, did in the last 7 days: by default, the downloads it
removed, the strikes it issued and the downloads it cleaned after seeding.

## Credentials

Cleanuparr has one API key, shown in its account settings. It is the admin's: it can do anything
the API can, including changing settings and regenerating itself, and there is no read-only key.

## Keys

<!-- begin generated keys: cleanuparr; `make generate` writes this table from internal/config; edit the doc and example tags there -->
| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `type` | `cleanuparr` | **required** | Selects this widget. |
| `url` | [URL](../configuration.md#addresses) | **required** | Cleanuparr's address as the Porch server reaches it, with its base path if it has one. Example: `http://cleanuparr:11011` |
| `api_key` | [secret](../configuration.md#secrets) | **required** | Cleanuparr's API key, shown in its account settings; there is one, it is the admin's and it has full rights in Cleanuparr. Example: `{ env: CLEANUPARR_API_KEY }` |
| `fields` | list of any of `removed`, `strikes`, `recovered`, `cleaned`, `searches`, `events` | `[removed, strikes, cleaned]` | Up to three figures, shown in this order, each over the last 7 days: removed (downloads removed from the queues of Sonarr, Radarr and the other *arr apps, malware included), strikes (strikes issued; a download can get several), recovered (downloads that recovered and had their strikes reset, one for each download and kind of strike), cleaned (downloads removed after reaching their seeding goal), searches (searches Cleanuparr started in the *arr apps: for missing items, upgrades and replacements) and events (everything Cleanuparr logged, a removal counting twice). Cleanuparr 2.9.16 or later. |
| `ca` | [secret](../configuration.md#secrets) | — | A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate. Example: `{ file: /run/secrets/ca.pem }` |
| `skip_tls_verify` | boolean | `false` | Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set. |
| `audiences` | [audiences](../configuration.md#audiences) | — | Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile. Example: `[admin]` |

<!-- end generated keys: cleanuparr -->

## Example

```yaml
widget:
  type: cleanuparr
  url: http://cleanuparr:11011           # or http://cleanuparr:11011/cleanuparr under a base path
  api_key: { env: CLEANUPARR_API_KEY }
  fields: [removed, strikes, recovered]   # leave out for removed, strikes, cleaned
```

## Notes

- The 7 days are the 168 hours before the request, not calendar days or a week from Monday.
- The counts cover all of Cleanuparr's activity, whoever looks at the tile.
- `recovered` is not part of `strikes`, and `cleaned` (finished, not failed) is not part of
  `removed`.
- No figure shows as a warning: a high number means Cleanuparr was busy, not that something is
  wrong.
- Cleanuparr's dry-run mode is not counted: a Cleanuparr that only pretends to remove shows zeros.
- Cleanuparr's setting that skips authentication for local addresses does not affect the widget:
  Porch always sends the key, and a wrong one is refused even from a local address.
- The widget is tested against the answers of Cleanuparr 2.11.3.
- The widget only reads the counts.
