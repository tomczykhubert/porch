# qBittorrent

Shows a qBittorrent's speeds and torrents: by default, the download and upload speeds and the
torrents not yet complete.

## Credentials

The widget needs qBittorrent 5.2 or later and its API key. Generate the key in qBittorrent's
options, under *WebUI → API Key*. There is one key per qBittorrent, and no read-only key. The key
can do anything the WebUI can, such as deleting torrents or changing the WebUI's password. It can
also set a program for qBittorrent to run, which runs as qBittorrent's user. If another tool
already uses the key, give Porch the same one: a new key replaces the old one for every tool.

Porch sends the key on every request, so the address whitelist (*Bypass authentication for clients
in whitelisted IP subnets*) is not needed and does not apply: a wrong key is refused from a
whitelisted address too.

Before 5.2, the widget does not work: qBittorrent ignores the key and answers 403. Putting Porch's
address on the whitelist makes it answer, but then every request starts a WebUI session that
lasts an hour by default, and from 5.3, at qBittorrent's limit, the oldest are logged out.

## Keys

<!-- begin generated keys: qbittorrent; `make generate` writes this table from internal/config; edit the doc and example tags there -->
| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `type` | `qbittorrent` | **required** | Selects this widget. |
| `url` | [URL](../configuration.md#addresses) | **required** | qBittorrent's WebUI address as the Porch server reaches it, with the port qBittorrent itself listens on, not one Docker maps to it. Example: `http://qbittorrent:8080` |
| `api_key` | [secret](../configuration.md#secrets) | **required** | qBittorrent's API key (Options → WebUI → API Key; qBittorrent 5.2 or later); there is one, and it has every right of the WebUI, running programs as qBittorrent's user included. Example: `{ env: QBITTORRENT_API_KEY }` |
| `fields` | list of any of `download`, `upload`, `unfinished`, `errored` | `[download, upload, unfinished]` | Up to three figures, shown in this order: download and upload (the speeds when the figures were fetched, in bytes per second), unfinished (torrents not yet complete, as qBittorrent's Downloading filter counts them: stopped, queued and stalled ones included) and errored (torrents in error or with missing files; a warning above 0). |
| `ca` | [secret](../configuration.md#secrets) | — | A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate. Example: `{ file: /run/secrets/ca.pem }` |
| `skip_tls_verify` | boolean | `false` | Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set. |
| `audiences` | [audiences](../configuration.md#audiences) | — | Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile. Example: `[admin]` |

<!-- end generated keys: qbittorrent -->

## Example

```yaml
widget:
  type: qbittorrent
  url: http://qbittorrent:8080           # the port qBittorrent itself listens on
  api_key: { env: QBITTORRENT_API_KEY }
  fields: [download, upload, errored]    # leave out for download, upload, unfinished
```

## Notes

- The widget is tested against the answers of qBittorrent 5.3.1.
- qBittorrent checks the host name and port in each request (*Enable Host header validation*, on
  by default). It refuses a port that Docker maps to another one, such as 8081 in
  `-p 8081:8080`, and a host name that *Server domains* doesn't match. Porch's log then says
  `401 Unauthorized`.
- When qBittorrent shares the network of a VPN container, such as gluetun, use that container's
  name: `http://gluetun:8080`.
- `403 Forbidden` in the log means qBittorrent refused the key: it is wrong or was deleted, or
  qBittorrent is older than 5.2.
- The speeds are those of qBittorrent's status bar: the torrents' data, without the protocol's
  overhead.
- An unfinished torrent in error or with missing files counts in `errored`, not in `unfinished`,
  and one being moved counts in neither.
- Each count reads the list of the torrents it counts. A torrent takes 1.5 KB or more, more with
  many trackers, so past a few hundred torrents in one count the answer is over 1 MiB and the tile
  has no data.
- When the download folder is lost, for example a mount missing at boot, every torrent counts as
  `errored`. Past that limit, the tile then shows no data instead of a warning.
- The figures cover all of qBittorrent's torrents, whoever looks at the tile.
- The widget only reads the speeds and counts.
