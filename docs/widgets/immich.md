# Immich

Shows the photos, the videos and how full the library's disk is in Immich.

## Credentials

The key must belong to an **admin** account (Immich serves the statistics to admins only) and hold
two permissions: `server.statistics` and `server.storage`. In Immich: *Account settings → API keys
→ New API key*, and choose those two permissions.

## Keys

<!-- begin generated keys: immich; `make generate` writes this table from internal/config; edit the doc and example tags there -->
| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `type` | `immich` | **required** | Selects this widget. |
| `url` | [URL](../configuration.md#addresses) | **required** | Immich's address as the Porch server reaches it. Example: `http://immich:2283` |
| `api_key` | [secret](../configuration.md#secrets) | **required** | An API key of an admin account with the permissions server.statistics and server.storage. Example: `{ env: IMMICH_API_KEY }` |
| `ca` | [secret](../configuration.md#secrets) | — | A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate. Example: `{ file: /run/secrets/ca.pem }` |
| `skip_tls_verify` | boolean | `false` | Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set. |
| `audiences` | [audiences](../configuration.md#audiences) | — | Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile. Example: `[admin]` |

<!-- end generated keys: immich -->

## Example

```yaml
widget:
  type: immich
  url: http://immich:2283
  api_key: { env: IMMICH_API_KEY }   # or { file: /run/secrets/immich_api_key }
```

## Notes

- The widget is tested with Immich 4.0.1.
- The disk shows as a warning at 90%.
- The counts cover every user's photos and videos, whoever looks at the tile.
