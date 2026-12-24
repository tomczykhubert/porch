# Widgets

A widget puts up to three live figures on a tile: what an app holds and what it uses (for Immich:
photos, videos, how full its disk is). The Porch server fetches them, with credentials that never
leave it, and the page shows them a moment after it opens, then refreshes them. Whether the app
answers at all is the tile status's job, not the widget's.

Each page has what the widget shows, how to create its credentials, its keys and an example:

- [AdGuard Home](adguard.md)
- [Alertmanager](alertmanager.md), directly or through Grafana
- [Aurral](aurral.md)
- [Backrest](backrest.md)
- [Bazarr](bazarr.md)
- [Cleanuparr](cleanuparr.md)
- [Immich](immich.md)
- [Jellyfin](jellyfin.md)
- [Paperless-ngx](paperless.md)
- [Proxmox Backup Server](pbs.md)
- [Proxmox VE](proxmox.md)
- [qBittorrent](qbittorrent.md)
- [Seerr](seerr.md)
- [Sonarr and Radarr](sonarr-radarr.md)
- [SparkyFitness](sparkyfitness.md), a [personal widget](#personal-widgets)
- [Sure](sure.md), a [personal widget](#personal-widgets)

Why widgets work this way, and what was rejected, is in
[`decisions/widgets.md`](../development/decisions/widgets.md). To add a widget for another app, see
[Adding a widget](../development/adding-a-widget.md).

## Using a widget

Add `widget:` to a tile in the config, with the keys from the widget's page:

```yaml
tabs:
  - name: Home
    groups:
      - name: Media
        tiles:
          - name: Photos
            url: https://photos.example.com
            widget:
              type: immich
              url: http://immich:2283          # as the Porch server reaches it
              api_key: { env: IMMICH_API_KEY }  # or { file: /run/secrets/immich_api_key }
```

- The widget's `url` is the app's own address as Porch's container reaches it
  ([Addresses](../configuration.md#addresses)), with the app's base path if it has one, not the
  address behind a forward-auth proxy, which would answer with its login. A redirect is never
  followed.
- Credentials are [secrets](../configuration.md#secrets), from an environment variable or a file.
  One that cannot be read leaves the widget out. One the app refuses leaves the tile with no data,
  and the server's log says so. If a widget that worked shows no data after the app was updated,
  [report it](https://github.com/tomczykhubert/porch/issues/new?template=widget-broken.yml) with the
  log line and both versions.
- Where a widget has `fields`, it picks up to three figures, shown in the order given; without it,
  the widget shows its defaults. A name the app's version does not answer leaves the whole widget
  with no data, and the log names what is missing. A name, once offered, keeps working: a rename
  keeps the old name as an alias, with a warning in the log, for at least one release.
- When a figure shows as a warning is fixed for each widget, and its page says when.
- The search palette's preview pane lists the widget's other figures, up to eight of those on its
  `fields` menu that the tile doesn't show, on a window tall enough. They are fetched at most every
  2 minutes per widget. A figure there that the app's version does not answer is left out of the
  list, and the tile is not affected.
- If the app fails, the last figures stay for 5 minutes; after that, and when there were never any,
  the tile says it has no data. An answer larger than 1 MiB counts as a failure.
- A tile's figures are fetched only while someone looks, at most every 30 seconds per widget. Older
  figures are never shown as current: the page shows a placeholder until fresh ones come.
- When the browser cannot reach Porch, the tile says it is offline; figures it showed less than 2
  minutes before stay.
- Widgets need JavaScript: without it, a widget tile shows as a plain tile.
- `audiences` on the widget gives the figures to fewer viewers than the tile. Here everyone sees
  the Requests tile, and only admins get its figures; everyone else gets a plain tile, and the
  server sends them neither the widget nor its figures:

  ```yaml
  - name: Requests
    url: https://requests.example.com
    widget:
      type: seerr
      url: http://seerr:5055
      api_key: { env: SEERR_API_KEY }
      audiences: [admin]
  ```

  Each entry must be able to see the tile: under a tile for `[admin]`, `audiences: [family]` is an
  error. The entries are written as on any item ([Audiences](../configuration.md#audiences)).
- An admin's or superuser's key counts what that account may see, other users' private items
  included. On a tile for everyone, give such a widget's figures to fewer viewers with
  `audiences: [admin]`.

## Personal widgets

Some apps answer with one person's own data, read with a key of that person's: SparkyFitness
shows what they ate today. A widget of such a type is **personal**, and its tile is for that one
person:

- The tile lists exactly one audience, of `users:` with exactly one user name. Anything else is a
  config error.
- The widget has no `audiences` key: there is no one else to give its figures to.
- Each person's tile needs a secret of their own. The same environment variable or file path in
  the personal tiles of two persons is an error. Two tiles of one person may share one. Porch
  compares the references, not what they hold: two links to one file, or two variables holding
  the same key, pass unnoticed.
- Audiences of users need a login (`auth.mode: forward`, [Audiences](../configuration.md#audiences)),
  so a personal tile does too.

```yaml
audiences:
  alice: { users: [alice] }
  bob: { users: [bob] }
tabs:
  - name: Home
    groups:
      - name: Health
        tiles:
          - name: Fitness
            url: https://fitness.example.com
            audiences: [alice]
            widget:
              type: sparkyfitness
              url: http://sparkyfitness-server:3010
              api_key: { env: SPARKYFITNESS_KEY_ALICE }   # alice's own key
          - name: Fitness
            url: https://fitness.example.com
            audiences: [bob]
            widget:
              type: sparkyfitness
              url: http://sparkyfitness-server:3010
              api_key: { env: SPARKYFITNESS_KEY_BOB }     # bob's own key
```

The server sends a person's tile, and its figures, only to the viewer with that user name, and the
browser never stores them.

What Porch cannot check is whose key a variable or file holds: alice's key in
`SPARKYFITNESS_KEY_BOB` shows bob her figures. Name each variable or file after its person, and
make the key read-only where the app can. The user name must be one people cannot change
themselves ([Audiences](../configuration.md#audiences)), or a person could take another's.

## Certificates

A widget checks the app's certificate like a browser does. An app with a certificate from a public
authority (Let's Encrypt, for example), reached by the name on its certificate, needs nothing more.
For an app with a self-signed certificate, which is how Proxmox VE and Proxmox Backup Server
install, each widget takes one of two options:

- `ca: { file: … }` (or `{ env: … }`): a CA certificate in PEM to trust besides the system's. The
  certificate is still checked, against that CA, so the widget's `url` must use a name or address
  the certificate names. The file to use is on the pages of [Proxmox VE](proxmox.md#the-certificate)
  and [Proxmox Backup Server](pbs.md#the-certificate).
- `skip_tls_verify: true`: the connection stays encrypted, but nothing checks who answers, so
  anyone between Porch and the app can pose as the app and read its credentials. The server logs a
  warning for each such widget.

Setting both is a config error. A `ca` that cannot be read, or holds no PEM certificate, leaves the
widget out, with a log line.
