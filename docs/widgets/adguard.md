# AdGuard Home

Shows the DNS queries over the period AdGuard keeps its statistics for, the share it blocked and
the average time it took to answer. The label names the period ("queries, 24 h", "queries, 7
days"), which is set in AdGuard: *Settings → General settings → Statistics*.

## Credentials

AdGuard Home has no read-only users: if its login is on, the widget needs the name and password
of an AdGuard user, who can change its settings. With the login off, as is common behind an SSO
proxy, the widget needs no credentials.

## Keys

<!-- begin generated keys: adguard; `make generate` writes this table from internal/config; edit the doc and example tags there -->
| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `type` | `adguard` | **required** | Selects this widget. |
| `url` | [URL](../configuration.md#addresses) | **required** | AdGuard Home's address as the Porch server reaches it. Example: `http://adguard:3000` |
| `username` | [secret](../configuration.md#secrets) | — | An AdGuard Home user, if its login is on. AdGuard has no read-only users. Set together with password. Example: `{ env: ADGUARD_USER }` |
| `password` | [secret](../configuration.md#secrets) | — | That user's password. Set together with username. Example: `{ file: /run/secrets/adguard_password }` |
| `ca` | [secret](../configuration.md#secrets) | — | A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate. Example: `{ file: /run/secrets/ca.pem }` |
| `skip_tls_verify` | boolean | `false` | Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set. |
| `audiences` | [audiences](../configuration.md#audiences) | — | Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile. Example: `[admin]` |

<!-- end generated keys: adguard -->

## Example

```yaml
widget:
  type: adguard
  url: http://adguard:3000
  username: { env: ADGUARD_USER }                  # leave both out with AdGuard's login off
  password: { file: /run/secrets/adguard_password }
```

## Notes

- The widget is tested with AdGuard Home 1.0.3.
- No figure shows as a warning.
