<h1>
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="web/logo/porch-dark.svg">
  <source media="(prefers-color-scheme: light)" srcset="web/logo/porch-light.svg">
  <img src="web/logo/porch-light.svg" alt="Porch" width="280" height="120">
</picture>
</h1>

A fast, typing-first start page and new-tab page for self-hosted apps, behind any forward-auth
proxy or none.

> Early development. See [`docs/design.md`](docs/design.md) for what Porch is and how it works.

Porch opens instantly from the second visit on by serving itself from the browser's own cache (a
Service Worker); browsers allow that only over HTTPS or on `localhost`.

Tiles can show live figures from their apps (widgets); see [`docs/widgets.md`](docs/widgets.md).
Every config key, secrets and reload: [`docs/configuration.md`](docs/configuration.md).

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
    image: ghcr.io/tomczykhubert/porch:0.1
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

Every key is described in [`examples/porch.yaml`](examples/porch.yaml) and the JSON Schema
[`schema/porch.schema.json`](schema/porch.schema.json). Icons go in `config/icons/`; a tile names
one with `icon: photos.svg`, or one per theme with `icon: { light: FILE, dark: FILE }`
([icons](docs/configuration.md#icons)).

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

[MIT](LICENSE), except `examples/icons/`: the sample's logos keep their own licences and
owners, listed in [`examples/icons/NOTICE.md`](examples/icons/NOTICE.md).
