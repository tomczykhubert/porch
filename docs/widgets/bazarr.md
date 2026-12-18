# Bazarr

Shows counts from a Bazarr (subtitles for the shows and movies Sonarr and Radarr manage): by
default, the subtitles missing from episodes and from movies, and the entries of the health list.

## Credentials

The key is Bazarr's API key. Bazarr has one key, and it can do anything its API can: change
settings, download and delete subtitles, and read every setting, including the API keys of the
Sonarr and Radarr it connects to and the subtitle providers' passwords. The API asks for the key
whatever Bazarr's own login is.

From Bazarr 1.6.3, a filled-in *Settings → Application → General → Host → Allowed hosts* list must
include the host name in the widget's `url` (`bazarr` in `http://bazarr:6767`): Bazarr answers
other names with 400, and the tile has no data. An empty list accepts any name.

## Keys

<!-- begin generated keys: bazarr; `make generate` writes this table from internal/config; edit the doc and example tags there -->
| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `type` | `bazarr` | **required** | Selects this widget. |
| `url` | [URL](../configuration.md#addresses) | **required** | Bazarr's address as the Porch server reaches it. Example: `http://bazarr:6767` |
| `api_key` | [secret](../configuration.md#secrets) | **required** | Bazarr's API key (Settings → Application → General → Security → API Key; Settings → General before 1.6.1); it has full rights in Bazarr. Example: `{ env: BAZARR_API_KEY }` |
| `fields` | list of any of `episode_subtitles`, `movie_subtitles`, `health`, `providers`, `announcements`, `episodes`, `movies` | `[episode_subtitles, movie_subtitles, health]` | Up to three figures, shown in this order: episode_subtitles (subtitles missing from episodes, one for each language the profiles ask for and an episode lacks; Bazarr 1.3 or later), movie_subtitles (the same for movies; Bazarr 1.3 or later), health (entries in System → Status → Health; a warning above 0), providers (subtitle providers Bazarr has paused after errors or limits), announcements (announcements not dismissed), episodes (episodes missing at least one subtitle, each counted once) and movies (movies missing at least one subtitle, each counted once). |
| `ca` | [secret](../configuration.md#secrets) | — | A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate. Example: `{ file: /run/secrets/ca.pem }` |
| `skip_tls_verify` | boolean | `false` | Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set. |
| `audiences` | [audiences](../configuration.md#audiences) | — | Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile. Example: `[admin]` |

<!-- end generated keys: bazarr -->

## Example

```yaml
widget:
  type: bazarr
  url: http://bazarr:6767           # or http://bazarr:6767/bazarr under a URL base
  api_key: { env: BAZARR_API_KEY }
  fields: [episode_subtitles, health, providers] # leave out for episode_subtitles, movie_subtitles, health
```

## Notes

- The widget is tested against the answers of Bazarr 1.6. The names without a version in the table
  work from Bazarr 1.2.
- The counts cover the whole library, whoever looks at the tile.
- `episode_subtitles` and `movie_subtitles` are the numbers on *Wanted → Episodes* and *Wanted →
  Movies* in Bazarr's menu. They count subtitles, forced and hearing-impaired variants apart: an
  episode missing English and Polish counts 2. They follow Bazarr's own exclusions (excluded tags,
  series types and season 0, and monitored items only where those settings are on).
- Bazarr 1.6.3 adds two health entries: an *Allowed hosts* list that is empty or holds only `*`
  (the default is empty), so the tile warns until the list names hosts; and Socket.IO handshakes
  refused for a scheme mismatch behind a proxy, which stays until Bazarr restarts.
- The widget only reads counts.
