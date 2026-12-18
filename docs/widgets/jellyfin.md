# Jellyfin

Shows a [Jellyfin](https://jellyfin.org) server: by default, the streams playing now and how many
movies and episodes its libraries hold.

## Credentials

In Jellyfin, *Dashboard → API Keys*, add a key (named, for example, Porch). Every Jellyfin API key
has an administrator's rights: whoever holds it can do anything on the server.

## Keys

<!-- begin generated keys: jellyfin; `make generate` writes this table from internal/config; edit the doc and example tags there -->
| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `type` | `jellyfin` | **required** | Selects this widget. |
| `url` | [URL](../configuration.md#addresses) | **required** | Jellyfin's address as the Porch server reaches it, with its base URL path if one is set (Dashboard → Networking). Example: `http://jellyfin:8096` |
| `api_key` | [secret](../configuration.md#secrets) | **required** | A Jellyfin API key (Dashboard → API Keys). Every API key has an administrator's rights in Jellyfin. Example: `{ env: JELLYFIN_API_KEY }` |
| `fields` | list of any of `playing`, `paused`, `movies`, `series`, `episodes`, `albums`, `songs`, `books`, `music_videos`, `collections` | `[playing, movies, episodes]` | Up to three figures, shown in this order: playing (streams playing now, paused ones left out; each device playing counts once, whoever watches), paused (streams paused now), and how many of each the server's libraries hold, every library whatever a user may see: movies, series, episodes (missing episodes not counted), albums, songs, books (audiobooks not counted), music_videos and collections. |
| `ca` | [secret](../configuration.md#secrets) | — | A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate. Example: `{ file: /run/secrets/ca.pem }` |
| `skip_tls_verify` | boolean | `false` | Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set. |
| `audiences` | [audiences](../configuration.md#audiences) | — | Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile. Example: `[admin]` |

<!-- end generated keys: jellyfin -->

## Example

```yaml
widget:
  type: jellyfin
  url: http://jellyfin:8096
  api_key: { env: JELLYFIN_API_KEY }   # or { file: /run/secrets/jellyfin_api_key }
  fields: [playing, paused, songs]     # leave out for playing, movies, episodes
```

## Notes

- The widget needs Jellyfin 10.7 or later, and is tested against the answers of Jellyfin 12.4.
- A stream is a device with something on: two people at one screen are one stream, and one person
  on a phone and a laptop are two. Video, music and live TV all count.
- Jellyfin ends a stream within about ten minutes of its client no longer reporting (it crashed, or
  lost the network), so it may count until then. A client left on pause keeps reporting, so its
  stream shows in `paused` for as long as the client stays on. From Jellyfin 10.9 the
  `InactiveSessionThreshold` setting in Jellyfin's `system.xml` (minutes; 0, the default, is off)
  ends a paused stream sooner.
- No figure shows as a warning.
- With a great many clients connected at once, Jellyfin's answer can pass 1 MiB, and then the tile
  has no data.
- The widget reads only the library counts and, of each session, whether something is on and
  whether it is paused: no user, device or title reaches the page.
