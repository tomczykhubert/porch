# Seerr

Shows counts of the media requests and issues in a Seerr: by default, the pending requests, the
processing ones and the open issues.

## Credentials

The key is Seerr's API key, in *Settings → General → API Key*. Seerr has one key, and it acts as
the original admin account.

## Keys

<!-- begin generated keys: seerr; `make generate` writes this table from internal/config; edit the doc and example tags there -->
| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `type` | `seerr` | **required** | Selects this widget. |
| `url` | [URL](../configuration.md#addresses) | **required** | Seerr's address as the Porch server reaches it. Example: `http://seerr:5055` |
| `api_key` | [secret](../configuration.md#secrets) | **required** | Seerr's API key (Settings → General → API Key). Example: `{ env: SEERR_API_KEY }` |
| `fields` | list of any of `pending`, `processing`, `issues`, `approved`, `completed`, `total` | `[pending, processing, issues]` | Up to three figures, shown in this order: pending (requests waiting for approval; a warning above 0), processing (approved, not yet available), issues (open issues; a warning above 0), approved (approved, not yet completed), completed (Seerr 3.0 or later) and total (every request). |
| `ca` | [secret](../configuration.md#secrets) | — | A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate. Example: `{ file: /run/secrets/ca.pem }` |
| `skip_tls_verify` | boolean | `false` | Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set. |
| `audiences` | [audiences](../configuration.md#audiences) | — | Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile. Example: `[admin]` |

<!-- end generated keys: seerr -->

## Example

```yaml
widget:
  type: seerr
  url: http://seerr:5055
  api_key: { env: SEERR_API_KEY }
  fields: [pending, approved, issues] # leave out for pending, processing, issues
```

## Notes

- The widget is tested with Seerr 3.5.
- The widget is for Seerr 3.0 or later. Overseerr from 1.30 and Jellyseerr from 1.1.1, the projects
  Seerr continues, answer every name but `completed`; they are not tested.
- The counts cover every user's requests, whoever looks at the tile.
- `approved` holds the processing requests and those already available; `total` includes the
  declined ones.
- The widget only reads the request and issue counts.
