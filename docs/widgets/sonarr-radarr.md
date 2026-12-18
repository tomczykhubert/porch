# Sonarr and Radarr

Shows counts from a Sonarr (TV series) or a Radarr (movies): by default, the downloads in the
queue, the missing items and the entries of the health list. Each app has its own widget type,
`sonarr` and `radarr`, with the same keys.

## Credentials

The key is the app's API key, in *Settings → General → Security → API Key*. Sonarr and Radarr have
one key each, and it can do anything the web interface can, such as changing settings and deleting
series or movies with their files. The other tools you connect (Prowlarr, Seerr, Bazarr) use the
same key, so regenerating it means updating each of them. The API asks for the key even when the
app leaves its login to a proxy (*Authentication: External*).

## Keys

### `sonarr`

<!-- begin generated keys: sonarr; `make generate` writes this table from internal/config; edit the doc and example tags there -->
| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `type` | `sonarr` | **required** | Selects this widget. |
| `url` | [URL](../configuration.md#addresses) | **required** | Sonarr's address as the Porch server reaches it. Example: `http://sonarr:8989` |
| `api_key` | [secret](../configuration.md#secrets) | **required** | Sonarr's API key (Settings → General → Security → API Key); it has full rights in Sonarr. Example: `{ env: SONARR_API_KEY }` |
| `fields` | list of any of `queue`, `missing`, `health`, `unknown`, `cutoff` | `[queue, missing, health]` | Up to three figures, shown in this order: queue (downloads in the queue, unmatched ones included), missing (monitored episodes that have aired and have no file), health (entries in System → Status → Health, notices included; a warning above 0), unknown (queued downloads Sonarr cannot match to a series; a warning above 0) and cutoff (monitored episodes whose file is below the quality cutoff, waiting for an upgrade). |
| `ca` | [secret](../configuration.md#secrets) | — | A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate. Example: `{ file: /run/secrets/ca.pem }` |
| `skip_tls_verify` | boolean | `false` | Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set. |
| `audiences` | [audiences](../configuration.md#audiences) | — | Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile. Example: `[admin]` |

<!-- end generated keys: sonarr -->

### `radarr`

<!-- begin generated keys: radarr; `make generate` writes this table from internal/config; edit the doc and example tags there -->
| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `type` | `radarr` | **required** | Selects this widget. |
| `url` | [URL](../configuration.md#addresses) | **required** | Radarr's address as the Porch server reaches it. Example: `http://radarr:7878` |
| `api_key` | [secret](../configuration.md#secrets) | **required** | Radarr's API key (Settings → General → Security → API Key); it has full rights in Radarr. Example: `{ env: RADARR_API_KEY }` |
| `fields` | list of any of `queue`, `missing`, `health`, `unknown`, `cutoff` | `[queue, missing, health]` | Up to three figures, shown in this order: queue (downloads in the queue, unmatched ones included), missing (monitored movies without a file, released or not; Radarr 5.6 or later), health (entries in System → Status → Health, notices included; a warning above 0), unknown (queued downloads Radarr cannot match to a movie; a warning above 0) and cutoff (monitored movies whose file is below the quality cutoff, waiting for an upgrade; Radarr 5.6 or later). |
| `ca` | [secret](../configuration.md#secrets) | — | A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate. Example: `{ file: /run/secrets/ca.pem }` |
| `skip_tls_verify` | boolean | `false` | Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set. |
| `audiences` | [audiences](../configuration.md#audiences) | — | Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile. Example: `[admin]` |

<!-- end generated keys: radarr -->

## Example

```yaml
widget:
  type: sonarr
  url: http://sonarr:8989           # or http://sonarr:8989/sonarr under a URL base
  api_key: { env: SONARR_API_KEY }
  fields: [queue, unknown, health]  # leave out for queue, missing, health
```

```yaml
widget:
  type: radarr
  url: http://radarr:7878
  api_key: { env: RADARR_API_KEY }
```

## Notes

- The widgets are tested against the answers of Sonarr 4.0 and Radarr 7.0. With the default
  figures they need Sonarr 3 and Radarr 5.6 or later; in Radarr, `queue`, `health` and `unknown`
  work from 3.0.
- The counts cover the whole library, whoever looks at the tile.
- `queue` also counts the releases a delay profile holds back.
- The health list has one entry per kind of problem, so three failing indexers are one entry.
- A download counted in `unknown` usually needs a manual import.
- The widgets only read counts.
