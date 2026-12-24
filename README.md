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
       alt="Porch's Home tab in a desktop browser, first screen: a clock with the weather in Berlin and beside it a card with the newest three notifications, then Media with two rows of four tiles (Immich, Jellyfin, Navidrome, Seerr, Immich archive, Audiobookshelf, Calibre-Web, Lidarr) and the start of Documents (Paperless-ngx, Mealie, Karakeep, Stirling PDF). Two Immich tiles show photos, videos and disk use; one disk, at 96 %, is in orange. Jellyfin shows the streams playing and its movies and episodes. Seerr shows pending and processing requests and open issues. Paperless-ngx shows its documents, those in its inbox and its senders. In the window's bottom right corner, an Other apps button with the icons of four apps kept off the page.">
</picture>

<p>
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/search-desktop-dark.webp">
  <source media="(prefers-color-scheme: light)" srcset="docs/screenshots/search-desktop-light.webp">
  <img src="docs/screenshots/search-desktop-light.webp" width="80.33%"
       alt="The search palette opened by the Other apps button, with “is:hidden tab:Home” in the field: four apps kept off the page, in sections by group (Media, Documents). Radarr 4K is chosen, and its preview on the right shows its figures: 0 queued, 3 missing, 0 issues, and others."">
</picture>
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/home-phone-dark.webp">
  <source media="(prefers-color-scheme: light)" srcset="docs/screenshots/home-phone-light.webp">
  <img src="docs/screenshots/home-phone-light.webp" width="17.67%"
       alt="Porch on a phone: the clock card, a strip with the newest notification under it, and the tiles, widget tiles across the screen, with the search field at the bottom.">
</picture>
</p>

> Early development. Each release's changes are in the [changelog](CHANGELOG.md).

## Features

- **Type the moment a tab opens.** One search over your apps, their links and other sites, with or
  without diacritics; it also opens a typed address and searches the web.
- **Narrow the search as you type.** `is:hidden`, `is:down`, `group:` and `tab:` keep only those
  apps, and suggestions complete them.
- **Opens at once, and logs out correctly.** From the second visit the page comes from the
  browser's own cache, and it never outlives the session: after a logout the next tab goes to the
  login.
- **Behind any forward-auth proxy, or none.** Presets for authentik, Authelia and oauth2-proxy, or
  any header names. [Reverse proxy](docs/reverse-proxy.md)
- **Each person sees only their own items.** Tabs, tiles and sites can be limited to audiences made
  from the proxy's groups and user names, and the server filters them.
  [Audiences](docs/configuration.md#audiences)
- **Keep rarely used apps off the page.** `page: false` keeps a tile out of the grid; search and a
  tab's Other apps button still reach it.
- **Live status and figures.** A tile can show whether its app is up, and widgets show figures from
  Immich, Proxmox VE, AdGuard Home, Jellyfin, Alertmanager, Proxmox Backup Server, Backrest, Seerr,
  Sonarr, Radarr, Bazarr, Cleanuparr, qBittorrent, Aurral, Paperless-ngx, SparkyFitness and Sure,
  with a warning when one needs attention. [Widgets](docs/widgets/README.md)
- **Messages from ntfy.** A card beside the clock shows the newest ones, each topic for the audiences
  you choose; a click opens them all. [Notifications](docs/configuration.md#notifications)
- **No third-party requests from the page.** Icons, fonts and the weather all come from Porch.
  [Icons](docs/configuration.md#icons)
- **One YAML file.** A JSON Schema for editors, `porch validate` for errors with line and column,
  and edits that apply without a restart. [Configuration](docs/configuration.md)
- **Light and dark, desktop and phone**, in English and Polish.
- **Small to run.** One image for amd64 and arm64 (distroless, non-root) that runs read-only with
  no capabilities.

What Porch promises, and what it leaves out, is in [`docs/scope.md`](docs/scope.md).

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
    image: ghcr.io/tomczykhubert/porch:0.4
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

To build, run and test Porch, see [`CONTRIBUTING.md`](CONTRIBUTING.md).

## Licence

[MIT](LICENSE), except `examples/icons/` and the app logos in the screenshots in
`docs/screenshots/`: they keep their own licences and owners, listed in
[`examples/icons/NOTICE.md`](examples/icons/NOTICE.md).
