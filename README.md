<h1>
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="web/logo/porch-dark.svg">
  <source media="(prefers-color-scheme: light)" srcset="web/logo/porch-light.svg">
  <img src="web/logo/porch-light.svg" alt="Porch" width="280" height="120">
</picture>
</h1>

A fast, typing-first start page and new-tab page for self-hosted apps, behind any forward-auth
proxy or none.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/home-desktop-dark.webp">
  <source media="(prefers-color-scheme: light)" srcset="docs/screenshots/home-desktop-light.webp">
  <img src="docs/screenshots/home-desktop-light.webp" width="100%"
       alt="Porch's Home tab in a desktop browser: a clock with the weather in Berlin, then tiles for Immich, Jellyfin, Navidrome, Seerr, Audiobookshelf, Paperless-ngx, Mealie, Karakeep and Fitness. Two Immich tiles show photos, videos and disk use; one disk, at 96 %, is in orange. Jellyfin shows the streams playing and its movies and episodes. Seerr shows pending and processing requests and open issues. Paperless-ngx shows its documents, those in its inbox and its senders. Fitness shows 2400 kcal eaten, -400 kcal left and a progress of 120 %.">
</picture>

<p>
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/search-desktop-dark.webp">
  <source media="(prefers-color-scheme: light)" srcset="docs/screenshots/search-desktop-light.webp">
  <img src="docs/screenshots/search-desktop-light.webp" width="76.04%"
       alt="The search palette after typing “ro”: apps (Navidrome, Proxmox VE, Proxmox Backup Server and a Cloud backup link), a site (Router) and a DuckDuckGo search, in groups.">
</picture>
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/home-phone-dark.webp">
  <source media="(prefers-color-scheme: light)" srcset="docs/screenshots/home-phone-light.webp">
  <img src="docs/screenshots/home-phone-light.webp" width="21.96%"
       alt="Porch on a phone: the clock card and the tiles, widget tiles across the screen, with the search field at the bottom.">
</picture>
</p>

> Early development. See [`docs/scope.md`](docs/scope.md) for what Porch is and is not.

## Features

- **Type the moment a tab opens.** A key pressed anywhere opens one search over your apps, their
  links and other sites, by name, description or address, with or without diacritics. It also
  opens a typed address, and its last row searches the web (DuckDuckGo, Google, Kagi, SearXNG and
  others, or any URL with `{query}`). [Search](docs/development/decisions/search.md)
- **Opens at once, and logs out correctly.** From the second visit the page comes from the
  browser's own cache (a Service Worker; browsers allow it only over HTTPS or on `localhost`), so
  a new tab does not wait for the proxy. The targets: typing works within about 50 ms of opening a
  new tab and the tiles are on screen within about 100 ms, behind a proxy that adds 200 ms to
  every request ([how it is measured](docs/development/decisions/testing.md)). A cached page
  never outlives the session: after a logout the next tab goes to the login, with no reload loop.
  [How](docs/development/decisions/session-and-instant-load.md)
- **Behind any forward-auth proxy, or none.** Presets for authentik, Authelia and oauth2-proxy,
  or any header names; working setups for Caddy and Traefik. [Reverse proxy](docs/reverse-proxy.md)
- **Each person sees only their own items.** Tabs, tiles and sites can be limited to audiences
  made from the proxy's groups, or to viewers in several at once, and a tile's figures to fewer
  audiences than the tile. The server builds each page, search list and widget answer for the
  viewer, so other audiences' items never reach the browser. [Audiences](docs/configuration.md#audiences)
- **Live status and figures.** Each tile can show whether its app is up, and widgets show up to
  three figures from Immich, Proxmox VE, AdGuard Home, Jellyfin, Alertmanager, Proxmox Backup
  Server, Backrest, Seerr, Sonarr, Radarr, Bazarr, Cleanuparr, Paperless-ngx and SparkyFitness, the
  last eleven chosen from a menu; a figure shows as a warning when it needs attention
  (a disk 90 % full, a firing alert, a backup overdue). A personal widget (SparkyFitness) shows
  each person their own day, with their own key, on a tile for them alone. Credentials stay on the
  server.
  [Widgets](docs/widgets/README.md)
- **No third-party requests from the page.** Icons, fonts and the weather (Open-Meteo, fetched by
  the server) all come from Porch. Icons are your own files, one per theme if a logo needs it.
  [Icons](docs/configuration.md#icons)
- **One YAML file.** A JSON Schema for completion in editors; `porch validate` reports each
  problem with its line and column; edits apply without a restart, and a broken edit keeps the
  last valid config. Secrets come from environment variables or files.
  [Configuration](docs/configuration.md)
- **Light and dark, desktop and phone.** The system theme or a switch; on a phone the search sits
  at the bottom. In English and Polish ([adding a language](CONTRIBUTING.md#adding-a-locale)).
- **Small to run.** One image for amd64 and arm64 (distroless, non-root) that runs read-only with
  no capabilities.

## Quick start

Requirements: Docker with Compose v2.

Create the folders:

```sh
mkdir -p porch/config/icons && cd porch
```

Save this as `compose.yaml`:

```yaml
services:
  porch:
    image: ghcr.io/tomczykhubert/porch:0.2
    restart: unless-stopped
    ports:
      # Open to the whole network. With `auth.mode: none` anyone who can reach this machine
      # can open the page; use "127.0.0.1:7672:7672" to keep it on this machine.
      - "7672:7672"
    volumes:
      - ./config:/config:ro
    read_only: true
    cap_drop: [ALL]
    security_opt: ["no-new-privileges:true"]
```

Save this as `config/porch.yaml`, with your own apps in place of the examples:

```yaml
version: 1

auth:
  mode: none # no login: every visitor sees the items meant for everyone

tabs:
  - name: Home
    groups:
      - name: Apps
        tiles:
          # Replace these with your own apps. Remove `monitor: false` to show on its tile whether
          # an app is up.
          - name: Photos
            description: Photo library
            url: https://photos.example.com
            monitor: false
          - name: Documents
            description: Scanned papers
            url: https://documents.example.com
            monitor: false
```

Every key is in the [configuration reference](docs/configuration.md) and the JSON Schema
[`schema/porch.schema.json`](schema/porch.schema.json); [`examples/porch.yaml`](examples/porch.yaml)
is a fuller example. Icons go in `config/icons/`; a tile names one with `icon: photos.svg`, or one
per theme with `icon: { light: FILE, dark: FILE }` ([icons](docs/configuration.md#icons)).

Start it and open <http://localhost:7672>:

```sh
docker compose up -d
```

If port 7672 is taken, change the left number in `ports`. From another machine the page works
over plain HTTP but opens instantly only over HTTPS (behind a reverse proxy) or on `localhost`.

Edits to `config/porch.yaml` apply without a restart (if a change does not show, because the
file system does not report changes, as with Docker Desktop on Windows and files under `/mnt/c`,
run `docker compose restart`). An invalid edit is logged and the page
keeps the last valid config, so check a change first:

```sh
docker compose run --rm porch validate
```

It prints `/config/porch.yaml: OK`, or each problem with its line and column.

### As the new-tab page

Safari: Settings, General: set "Homepage" to Porch's address and "New tabs open with" to
Homepage (the page then gets keyboard focus, so typing works at once). Chrome and Firefox have
no such setting; use a new-tab extension that can focus the page rather than the address bar
(for example Custom New Tab in Chrome, or New Tab Override in Firefox with its option to focus
the page).

### Behind a forward-auth proxy

To show each person their own items, put Porch behind a reverse proxy with forward auth and
let it read the user and groups from the proxy's headers:

```yaml
auth:
  mode: forward
  preset: authelia # authentik, authelia or oauth2-proxy; or headers: { user: ..., groups: ... }
  trusted_proxies: [172.20.0.10] # the proxy's address as Porch sees it
```

In this mode Porch answers only requests from a trusted proxy that carry a user (others get
403), so name the proxy's own address, not its whole network, and never publish Porch's port.

Working setups for Caddy with authentik, Traefik with Authelia, Caddy with oauth2-proxy, and Caddy
without a login, with the headers each sends and how to give the proxy a fixed address:
[`docs/reverse-proxy.md`](docs/reverse-proxy.md). Who sees which tab or tile:
[Audiences](docs/configuration.md#audiences).

## Development

Requirements: Go 1.27+, Node.js 26 (`.node-version`), make.

```sh
make dev     # the app with examples/porch.yaml behind a forward-auth stand-in: http://localhost:8000
```

Setup, tests, adding a widget or a locale, and the workflow: [`CONTRIBUTING.md`](CONTRIBUTING.md).

## Licence

[MIT](LICENSE), except `examples/icons/` and the app logos in the screenshots in
`docs/screenshots/`: they keep their own licences and owners, listed in
[`examples/icons/NOTICE.md`](examples/icons/NOTICE.md).
