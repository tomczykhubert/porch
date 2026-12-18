# Configuration

Porch reads one YAML file, `/config/porch.yaml` by default (`-config` or `PORCH_CONFIG` sets
another path). [Icons](#icons) are files in an `icons/` directory next to it. Mount the directory
into the container, not the file: a mount of one file keeps showing the old file after it is
replaced on the host ([why](development/decisions/configuration.md)).

For a first file and a Compose setup, see the [quick start](../README.md#quick-start).

For autocomplete and validation in an editor, start the file with the schema line:

```yaml
# yaml-language-server: $schema=https://raw.githubusercontent.com/tomczykhubert/porch/main/schema/porch.schema.json
```

`porch validate` reads the file, prints every problem with its line and column, and exits with a
non-zero status if there is one. It checks the file and the rules between its keys, but not whether
the secrets it refers to can be read. `porch schema` prints the schema. If the file does not exist,
the server starts with an empty page and, if the file's directory exists, picks the file up when it
appears.

- [Reading the tables](#reading-the-tables)
- [Secrets](#secrets)
- [Addresses](#addresses)
- [Icons](#icons)
- [Forward auth](#forward-auth)
- [Audiences](#audiences)
- [Reload](#reload)
- [Keys](#keys)

## Reading the tables

The [keys](#keys) are in one table per object, in the order of the file. A path such as `tabs[]`
means each item of the list `tabs`, and `audiences.<name>` each entry of the map `audiences`.

- **Required** means the key must be present whenever its parent is, and, for a string or a list,
  not empty. `weather` can be left out, but a `weather` without `latitude` is an error.
- A key that is not required takes the value in the Default column when it is left out. A dash
  means there is no default; where the server fills one in at run time, the description says how.
- Unknown keys are errors, with a suggestion when one is close.

## Secrets

Keys whose type is *secret* (API keys, tokens, passwords, certificates) never hold the value. They
refer to where it is, in exactly one of two forms:

```yaml
api_key: { env: IMMICH_API_KEY }                # an environment variable
api_key: { file: /run/secrets/immich_api_key }  # a file, such as a Docker secret
```

A value written in the file is an error (`a secret must be { env: NAME } or { file: PATH }, not a
value`): config files are committed, templated and shared, and the value would travel with them.
Giving both forms, neither, or an empty name (`{ env: "" }`) is an error as well.

- A file's trailing newline is dropped, so `echo` and editors do no harm.
- The secret is read each time the widget is shown or fetched. A replaced secret file applies
  without a restart; a changed environment variable needs one, as it is fixed when the process
  starts.
- If the variable is unset or empty, or the file is missing or empty, what uses the secret is left
  out: the tile of a widget shows as a plain tile. The server logs it once, naming the variable
  or file and never the value.
- `porch validate` does not read secrets, so it cannot tell that one is missing.
- Values are never logged, never part of an error and never sent to the browser.

## Addresses

Every `url` is an absolute `http://` or `https://` address; without the scheme it is an error
(`add https://`).

- A tile's, link's and site's address is what the browser opens. It may have a query or a
  fragment.
- A monitor's and a widget's address is how the **Porch server** reaches the app, which may differ
  from the address a browser uses: a container name such as `http://immich:2283` works.
- A widget's `url` is the app's address only: no `user:pass@`, query or fragment. Credentials go in
  the widget's secret keys.
- Errors never show a password: the user name and password of an address in a message are
  replaced by `***`.
- `search.url` is a template: `{query}` stands where the typed text goes.

## Icons

Icon files go in the `icons/` directory next to the config file: svg, png, webp, jpg, jpeg or ico.
An `icon` key (of a tile, link, site or `search`) names a file there, in one of two forms:

```yaml
icon: photos.svg                                          # one file for both themes
icon: { light: github-black.svg, dark: github-white.svg } # one file per theme
```

- The keys name **Porch's theme**, not the colour of the logo: `light` is the file shown in the
  light theme, `dark` the file shown in the dark theme. Icon sets name their files after the
  logo's colour, so a set's `-light` file (a light logo, made for dark backgrounds) usually goes
  under `dark:`, and its `-dark` file under `light:`.
- The page shows the file of the theme it is in, and follows `theme` and the theme switch,
  including "system", which follows the device's setting. It shows the right file from the first
  paint, and a switch needs no download.
- Both files are loaded with the page, and kept by the browser like any icon.
- A pair needs both keys: `{ light: a.svg }` alone is an error, as it says no more than `a.svg`.
- If one file of a pair is missing, the other one shows in both themes and the server logs the
  missing one once; if both are missing, the initial shows.
- Without an `icon`, or when its file is missing, a tile or a row of the search shows its initial
  on its colour.
- Porch ships no logos of web search engines.
  [dashboard-icons](https://github.com/homarr-labs/dashboard-icons) has one for each of the
  `search` engine presets. Copy its file (`svg/duckduckgo.svg`, for example) into the icons
  directory and set `icon: duckduckgo.svg`. Where the set has a file per theme, use a pair as
  above; open both files first, as not every pair in the set follows its naming.

## Forward auth

With `auth.mode: forward`, Porch reads the user and groups from headers set by a reverse proxy
after a login, and answers only requests from `trusted_proxies`. How to set up the proxy, which
headers each login service sends and why no path may skip the login:
[`reverse-proxy.md`](reverse-proxy.md).

## Audiences

Every viewer is in the built-in audience `everyone` and in each audience in `audiences` that
takes them in: by `groups`, when it lists one of the viewer's groups, or by `users`, when it lists
the viewer's user name.

```yaml
audiences:
  family: { groups: [family] }
  alice: { users: [alice] }   # one person
```

An item (tab, group, tile, link or site) with `audiences` is shown only to viewers one of its
entries lets through, and only if every level above it lets the viewer through too; an item without
`audiences`, or with `[]`, is for everyone.

An audience has `groups` or `users`, not both; for an item meant for a group and for a person, list
both audiences on it (`audiences: [family, alice]`). Audiences of users need a login
(`auth.mode: forward`), and `auth.anonymous_audiences` cannot name one: an anonymous viewer has no
user name.

A user name matches the user header exactly, case included: `Alice` is not `alice`. Only the spaces
and tabs around the header's value are dropped; any other character, a no-break space among them, is
part of the name. Write each name as the login service sends it; Porch never logs user names, so to
see the exact value and case, look at the user in the login service's admin pages (or in its own
log). Use a name its users cannot change themselves
([whether its users can rename themselves](reverse-proxy.md#headers-by-login-service)). When a
person's account goes, remove their audience and every `audiences` entry that names it, and check
the file with `porch validate`: a file that still names the audience is not applied, the old
configuration stays, and a new account given the same name would get the person's items.

On a browser profile that two people share, the first tab after one logs out and the other logs in
can show the previous person's page, kept by the Service Worker, for one round trip through the
proxy before it is replaced ([why](development/decisions/session-and-instant-load.md)). That page holds the
names, descriptions and addresses of the previous person's tiles and links (their widget figures are
never in it), so nothing private belongs in those.

An entry is an audience's name, or a list of names a viewer must all be in:

```yaml
audiences: [[admin, family], coworkers]   # admins who are also in family, and coworkers
```

`[admin]` and `[[admin]]` mean the same. An entry without names is an error, and so is `everyone`
among several names, where it changes nothing. `auth.anonymous_audiences` grants audiences rather
than testing them, so it is a plain list of names.

A widget may have `audiences` too, for figures meant for fewer viewers than its tile
([example](widgets.md#using-a-widget)). A viewer who sees the tile but passes none of the widget's
entries gets a plain tile, without the widget or its figures; without the key, or with `[]`,
everyone who sees the tile gets the figures. Each entry must be able to see the tile, so the
widget's list alone says who gets the figures; one that cannot is an error that names the level
leaving it out, such as
`"family" cannot see this tile: tabs[0].groups[0].tiles[0].audiences leaves it out`.

The filtering happens on the server: a page, search index or widget response never contains items
of an audience the viewer is not in. The reasons are in
[`decisions/auth-and-audiences.md`](development/decisions/auth-and-audiences.md).

## Reload

A change to the file applies without a restart, from the next request. The server watches the
file's directory and reads the file 150 ms after the last change, so a file replaced by rename
(editors, Ansible) or a symlink swap (Kubernetes) is seen as well.

- A file that is invalid is **not applied**: the current configuration stays, the server logs
  `config not reloaded` and then one `config problem` line for each problem. The next restart
  refuses to start with it, so check a file before deploying it with `porch validate`, or with
  `validate:` in Ansible's `template` module.
- A deleted file keeps the current configuration. Icons are read on each request.
- With the Service Worker on, a browser that has the page cached shows a change one load late: the
  first load after the change still shows the cached page while the worker fetches the new one,
  and the next load shows it.
- **Needs a restart**: `-listen` (`PORCH_LISTEN`, default `:7672`), `-config` (`PORCH_CONFIG`) and the environment
  variables that secrets refer to. In a container, change the port with `PORCH_LISTEN`, not with
  `-listen` in `command:`: the image's health check reads the same default and environment variable,
  but not the command's flags, so it would keep probing the default port.
- **May need a restart**: a file system that sends no change events. When the server cannot watch
  the directory (for example it does not exist), it logs `restart to apply changes`. On some
  network file systems the watch succeeds but no events arrive: the server logs nothing, and a
  change is not seen until a restart.

## Keys

<!-- begin generated keys: `make generate` writes this part from internal/config; edit the doc and example tags there -->
### Top level

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `version` | `1` | **required** | Config format version. Must be 1. |
| `locale` | one of `en`, `pl` | `en` | Language of the user interface. |
| `theme` | one of `system`, `dark`, `light` | `system` | Default colour theme. 'system' follows the device; viewers can change it with the theme switch unless theme_switch is false. |
| `theme_switch` | boolean | `true` | Show the theme switch in the top bar; a viewer's choice is remembered in their browser. false hides it and keeps everyone on 'theme'. |
| `service_worker` | boolean | `true` | Serve the page and its files from the browser's own cache (a Service Worker), so a new tab opens at once. Browsers allow it only over HTTPS or on localhost. false removes the worker from browsers that have it. |
| `auth` | [`auth`](#auth) | — | How viewers are identified. |
| `audiences` | map of names to [`audiences.<name>`](#audiencesname) | — | Named groups of viewers: the viewers in some of the groups the proxy reports, or some users by name. Each audience has groups or users, not both. A name starts with a lowercase letter, then lowercase letters, digits, - and _. 'everyone' is reserved: every viewer is in that built-in audience. |
| `search` | [`search`](#search) | — | The web search offered as the last search result. |
| `weather` | [`weather`](#weather) | — | Weather on the clock card. Omit to show the clock alone. |
| `header` | [`header`](#header) | — | The top bar. |
| `tabs` | list of [`tabs[]`](#tabs) | — | Tabs of the page, each with groups of tiles. |
| `sites` | list of [`sites[]`](#sites) | — | Entries never shown on the page, only found by search. |

### `auth`

How viewers are identified.

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `mode` | one of `none`, `forward` | `none` | 'forward': read the user and groups from headers set by a forward-auth proxy. 'none': no login; every viewer is anonymous. |
| `preset` | one of `authentik`, `authelia`, `oauth2-proxy` | — | Fills the header names and the groups separator for a known proxy. Explicit 'headers' and 'groups_separator' take precedence. |
| `headers` | [`auth.headers`](#authheaders) | — | Names of the headers carrying the user and their groups. In 'forward' mode 'user' is required, and 'groups' too when an audience has groups; 'preset' fills both. |
| `groups_separator` | string | — | Separator between groups in the groups header. Default: from the preset, else ','. Example: `"\|"` |
| `trusted_proxies` | list of IP addresses or CIDRs | — | Addresses or CIDRs of the proxy allowed to send the headers. Requests from anywhere else are refused (403). Required in 'forward' mode. Example: `[172.18.0.5]` |
| `anonymous_audiences` | list of strings | — | Audiences granted to anonymous viewers (mode 'none'), besides 'everyone'. Not an audience of users: an anonymous viewer has no user name. Example: `[family]` |

The values `preset` fills in, where `headers` and `groups_separator` do not set them:

| Preset | User header | Groups header | Groups separator |
| --- | --- | --- | --- |
| `authentik` | `X-authentik-username` | `X-authentik-groups` | `\|` |
| `authelia` | `Remote-User` | `Remote-Groups` | `,` |
| `oauth2-proxy` | `X-Auth-Request-User` | `X-Auth-Request-Groups` | `,` |

### `auth.headers`

Names of the headers carrying the user and their groups. In 'forward' mode 'user' is required, and 'groups' too when an audience has groups; 'preset' fills both.

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `user` | string | — | Header with the user name. Example: `Remote-User` |
| `groups` | string | — | Header with the user's groups. Example: `Remote-Groups` |

### `audiences.<name>`

Named groups of viewers: the viewers in some of the groups the proxy reports, or some users by name. Each audience has groups or users, not both. A name starts with a lowercase letter, then lowercase letters, digits, - and _. 'everyone' is reserved: every viewer is in that built-in audience.

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `groups` | list of strings | — | Viewers in any of these proxy groups belong to this audience. Example: `[admins]` |
| `users` | list of strings | — | Viewers with one of these user names belong to this audience. A name matches the user header's value exactly, case included, after the spaces and tabs around the value are dropped. Needs auth.mode forward. Example: `[alice]` |

### `search`

The web search offered as the last search result.

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `engine` | one of `google`, `duckduckgo`, `bing`, `brave`, `startpage`, `kagi`, `ecosia`, `searxng`, `custom` | `duckduckgo` | The web search engine. |
| `url` | string | — | For 'custom': the search URL with {query} where the text goes. For 'searxng': the instance's base URL. Example: `https://search.example.com/?q={query}` |
| `name` | string | — | Name of the engine in the search row. Default: the preset's name; for 'custom', the URL's host. Example: `DuckDuckGo` |
| `icon` | [icon](#icons) | — | Icon file of the search row, from the icons directory (svg, png, webp, jpg, jpeg or ico), or { light: FILE, dark: FILE } for one file per theme. Default: the name's initial. Example: `search.svg` |

### `weather`

Weather on the clock card. Omit to show the clock alone.

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `latitude` | number | **required** | Latitude of the place, -90 to 90. Example: `52.52` |
| `longitude` | number | **required** | Longitude of the place, -180 to 180. Example: `13.40` |
| `units` | one of `metric`, `imperial` | `metric` | Units of temperature: metric (°C) or imperial (°F). |
| `label` | string | — | Name of the place shown with the weather. Example: `Berlin` |

### `header`

The top bar.

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `links` | list of [`header.links[]`](#headerlinks) | — | Small icon links at the right of the top bar. |

### `header.links[]`

The same keys at `header.links[]` and `tabs[].groups[].links[]`.

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `name` | string | **required** | Name of the link, also matched by search. Example: `Docs` |
| `url` | [URL](#addresses) | **required** | Address the link opens. Example: `https://docs.example.com` |
| `icon` | [icon](#icons) | — | Icon file name in the icons directory (svg, png, webp, jpg, jpeg or ico), or { light: FILE, dark: FILE } for one file per theme. Example: `docs.svg` |
| `icon_only` | boolean | `false` | Show only the icon; the name becomes the tooltip and the label for screen readers. Needs icon. |
| `audiences` | [audiences](#audiences) | — | Only these audiences see the link. Default: everyone. Example: `[admin]` |

### `tabs[]`

Tabs of the page, each with groups of tiles.

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `name` | string | **required** | Name of the tab. It is also the tab's address on the page (#tab-name), so two tabs need names that differ in more than case and punctuation. Example: `Home` |
| `audiences` | [audiences](#audiences) | — | Only these audiences see the tab. Default: everyone. Example: `[admin]` |
| `groups` | list of [`tabs[].groups[]`](#tabsgroups) | — | Groups of tiles in the tab. |

### `tabs[].groups[]`

Groups of tiles in the tab.

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `name` | string | — | Name of the group. Example: `Media` |
| `audiences` | [audiences](#audiences) | — | Only these audiences see the group. Default: everyone. Example: `[admin]` |
| `tiles` | list of [`tabs[].groups[].tiles[]`](#tabsgroupstiles) | — | Apps shown as tiles. |
| `links` | list of [`header.links[]`](#headerlinks) | — | Small shortcuts shown in the group. |

### `tabs[].groups[].tiles[]`

Apps shown as tiles.

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `name` | string | **required** | Name of the app. Example: `Photos` |
| `description` | string | — | Short description, also matched by search. Example: `Photo library` |
| `url` | [URL](#addresses) | **required** | Address the tile opens. Example: `https://photos.example.com` |
| `icon` | [icon](#icons) | — | Icon file name in the icons directory (svg, png, webp, jpg, jpeg or ico), or { light: FILE, dark: FILE } for one file per theme. Drawn whole on the tile, without a background; a square image fits best. Example: `photos.svg` |
| `color` | string | — | Tint of the tile, '#rgb' or '#rrggbb' (quote it: a bare # starts a YAML comment). Example: `"#4250af"` |
| `audiences` | [audiences](#audiences) | — | Only these audiences see the tile. Default: everyone. Example: `[admin]` |
| `monitor` | `false` or [`tabs[].groups[].tiles[].monitor`](#tabsgroupstilesmonitor) | — | Status check. Default: probe 'url' (any answer below 500 is up). false turns it off; {url: ...} probes another address. |
| `widget` | [widget](#widgets) | — | Live numbers from the app. 'type' selects the widget; ca and skip_tls_verify are the same on every type, audiences on every type but a personal one, whose tile is for one person (docs/widgets.md, Personal widgets); the other keys depend on the type. |

### `tabs[].groups[].tiles[].monitor`

Status check. Default: probe 'url' (any answer below 500 is up). false turns it off; {url: ...} probes another address.

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `url` | [URL](#addresses) | — | Address to probe instead of the tile's, such as an internal health endpoint. Example: `http://immich:2283/api/server/ping` |

### Widgets

A tile's `widget` is an object whose `type` selects one of the types below. `ca` and `skip_tls_verify` are the same on every type, and so is `audiences` on every type but a personal one, whose tile is for one person ([Personal widgets](widgets.md#personal-widgets)); the other keys depend on the type. What each widget shows and how to create its credentials: [widgets.md](widgets.md).

#### Widget: immich

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `type` | `immich` | **required** | Selects this widget. |
| `url` | [URL](#addresses) | **required** | Immich's address as the Porch server reaches it. Example: `http://immich:2283` |
| `api_key` | [secret](#secrets) | **required** | An API key of an admin account with the permissions server.statistics and server.storage. Example: `{ env: IMMICH_API_KEY }` |
| `ca` | [secret](#secrets) | — | A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate. Example: `{ file: /run/secrets/ca.pem }` |
| `skip_tls_verify` | boolean | `false` | Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set. |
| `audiences` | [audiences](#audiences) | — | Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile. Example: `[admin]` |

#### Widget: proxmox

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `type` | `proxmox` | **required** | Selects this widget. |
| `url` | [URL](#addresses) | **required** | Proxmox's address as the Porch server reaches it. Example: `https://pve.example.com:8006` |
| `token_id` | [secret](#secrets) | **required** | An API token's ID (user@realm!name) with the PVEAuditor role on /. Example: `{ env: PROXMOX_TOKEN_ID }` |
| `token_secret` | [secret](#secrets) | **required** | The API token's secret. Example: `{ file: /run/secrets/proxmox_token }` |
| `ca` | [secret](#secrets) | — | A CA certificate (PEM) to trust besides the system's: for a self-signed Proxmox, its /etc/pve/pve-root-ca.pem. Example: `{ file: /run/secrets/pve-root-ca.pem }` |
| `skip_tls_verify` | boolean | `false` | Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set. |
| `audiences` | [audiences](#audiences) | — | Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile. Example: `[admin]` |

#### Widget: adguard

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `type` | `adguard` | **required** | Selects this widget. |
| `url` | [URL](#addresses) | **required** | AdGuard Home's address as the Porch server reaches it. Example: `http://adguard:3000` |
| `username` | [secret](#secrets) | — | An AdGuard Home user, if its login is on. AdGuard has no read-only users. Set together with password. Example: `{ env: ADGUARD_USER }` |
| `password` | [secret](#secrets) | — | That user's password. Set together with username. Example: `{ file: /run/secrets/adguard_password }` |
| `ca` | [secret](#secrets) | — | A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate. Example: `{ file: /run/secrets/ca.pem }` |
| `skip_tls_verify` | boolean | `false` | Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set. |
| `audiences` | [audiences](#audiences) | — | Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile. Example: `[admin]` |

#### Widget: alertmanager

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `type` | `alertmanager` | **required** | Selects this widget. |
| `url` | [URL](#addresses) | **required** | Alertmanager's address as the Porch server reaches it, with any --web.route-prefix path; or, through Grafana, http://grafana:3000/api/alertmanager/ followed by the Alertmanager data source's UID. Example: `http://alertmanager:9093` |
| `token` | [secret](#secrets) | — | Through Grafana: a service account's token (role Viewer), sent as a bearer token. A Viewer token can also read every dashboard and query every data source. Not with username and password. Example: `{ env: GRAFANA_TOKEN }` |
| `username` | [secret](#secrets) | — | A user of Alertmanager's own basic auth (--web.config.file). Set together with password; not with token. Example: `{ env: ALERTMANAGER_USER }` |
| `password` | [secret](#secrets) | — | That user's password. Set together with username. Example: `{ file: /run/secrets/alertmanager_password }` |
| `filter` | list of strings | — | Matchers in Alertmanager's syntax, one per item: a label name, one of = != =~ !~ and a value in double quotes, in which a backslash escapes only a backslash, a double quote or n (a line break); a regex's backslash is written twice. An alert counts when it matches them all. Default: every alert. Example: `['severity!="none"']` |
| `fields` | list of any of `active`, `silenced`, `inhibited` | `[active, silenced]` | Up to three figures, shown in this order: active (alerts firing, neither silenced nor inhibited, new ones not yet processed included; a warning above 0), silenced (alerts a silence matches) and inhibited (alerts another firing alert inhibits). An alert both silenced and inhibited counts in both. |
| `ca` | [secret](#secrets) | — | A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate. Example: `{ file: /run/secrets/ca.pem }` |
| `skip_tls_verify` | boolean | `false` | Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set. |
| `audiences` | [audiences](#audiences) | — | Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile. Example: `[admin]` |

#### Widget: pbs

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `type` | `pbs` | **required** | Selects this widget. |
| `url` | [URL](#addresses) | **required** | Proxmox Backup Server's address as the Porch server reaches it, by a name its certificate holds. Example: `https://pbs.example.com:8007` |
| `token_id` | [secret](#secrets) | **required** | An API token's ID (user@realm!name) with the Audit role on /. Example: `{ env: PBS_TOKEN_ID }` |
| `token_secret` | [secret](#secrets) | **required** | The API token's secret. Example: `{ file: /run/secrets/pbs_token }` |
| `datastore` | string | **required** | The datastore whose backups and usage the tile shows, by its name in PBS. Only its root namespace is read. Example: `local` |
| `max_age_hours` | integer | `26` | A machine whose newest backup is older than this many hours is overdue; from 1 to 8760 (a year). 26 suits a daily backup, with time for the run and a sync after it. |
| `fields` | list of any of `overdue`, `last_backup`, `usage`, `failed` | `[overdue, last_backup, failed]` | Up to three figures, shown in this order: overdue (machines whose newest backup is older than max_age_hours; a warning above 0), last_backup (how long ago the newest backup was; a warning past max_age_hours), usage (the share of the datastore's disk in use; a warning at 90% or more; not for a datastore on S3; PBS 4.1.6 or later) and failed (backup, verify, sync, prune and garbage collection tasks of the whole server that started in the last 24 hours and failed; a warning above 0). |
| `ca` | [secret](#secrets) | — | A CA certificate (PEM) to trust besides the system's: for PBS's own self-signed certificate, its /etc/proxmox-backup/proxy.pem. Example: `{ file: /run/secrets/pbs-proxy.pem }` |
| `skip_tls_verify` | boolean | `false` | Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set. |
| `audiences` | [audiences](#audiences) | — | Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile. Example: `[admin]` |

#### Widget: backrest

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `type` | `backrest` | **required** | Selects this widget. |
| `url` | [URL](#addresses) | **required** | Backrest's address as the Porch server reaches it, directly rather than through the forward-auth proxy. Example: `http://backrest:9898` |
| `username` | [secret](#secrets) | — | A Backrest user, if its login is on. Backrest's users have no roles: each can do anything in Backrest. Set together with password. Example: `{ env: BACKREST_USER }` |
| `password` | [secret](#secrets) | — | That user's password. Set together with username. Example: `{ file: /run/secrets/backrest_password }` |
| `fields` | list of any of `overdue`, `last_backup`, `failing`, `failed`, `added` | `[overdue, last_backup, failing]` | Up to three figures, shown in this order: overdue (plans Backrest marks overdue today, with no successful backup for 1.25 times their schedule's period; a warning above 0), last_backup (how long ago the newest successful backup of any plan was; a warning when Backrest marks that plan overdue), failing (plans whose last finished backup failed; a warning above 0), failed (backups that failed in the last 30 days, all plans together) and added (the data the backups added in the last 30 days, all plans together). overdue and last_backup need Backrest 1.14 or later. |
| `ca` | [secret](#secrets) | — | A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate. Example: `{ file: /run/secrets/ca.pem }` |
| `skip_tls_verify` | boolean | `false` | Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set. |
| `audiences` | [audiences](#audiences) | — | Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile. Example: `[admin]` |

#### Widget: jellyfin

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `type` | `jellyfin` | **required** | Selects this widget. |
| `url` | [URL](#addresses) | **required** | Jellyfin's address as the Porch server reaches it, with its base URL path if one is set (Dashboard → Networking). Example: `http://jellyfin:8096` |
| `api_key` | [secret](#secrets) | **required** | A Jellyfin API key (Dashboard → API Keys). Every API key has an administrator's rights in Jellyfin. Example: `{ env: JELLYFIN_API_KEY }` |
| `fields` | list of any of `playing`, `paused`, `movies`, `series`, `episodes`, `albums`, `songs`, `books`, `music_videos`, `collections` | `[playing, movies, episodes]` | Up to three figures, shown in this order: playing (streams playing now, paused ones left out; each device playing counts once, whoever watches), paused (streams paused now), and how many of each the server's libraries hold, every library whatever a user may see: movies, series, episodes (missing episodes not counted), albums, songs, books (audiobooks not counted), music_videos and collections. |
| `ca` | [secret](#secrets) | — | A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate. Example: `{ file: /run/secrets/ca.pem }` |
| `skip_tls_verify` | boolean | `false` | Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set. |
| `audiences` | [audiences](#audiences) | — | Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile. Example: `[admin]` |

#### Widget: seerr

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `type` | `seerr` | **required** | Selects this widget. |
| `url` | [URL](#addresses) | **required** | Seerr's address as the Porch server reaches it. Example: `http://seerr:5055` |
| `api_key` | [secret](#secrets) | **required** | Seerr's API key (Settings → General → API Key). Example: `{ env: SEERR_API_KEY }` |
| `fields` | list of any of `pending`, `processing`, `issues`, `approved`, `completed`, `total` | `[pending, processing, issues]` | Up to three figures, shown in this order: pending (requests waiting for approval; a warning above 0), processing (approved, not yet available), issues (open issues; a warning above 0), approved (approved, not yet completed), completed (Seerr 3.0 or later) and total (every request). |
| `ca` | [secret](#secrets) | — | A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate. Example: `{ file: /run/secrets/ca.pem }` |
| `skip_tls_verify` | boolean | `false` | Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set. |
| `audiences` | [audiences](#audiences) | — | Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile. Example: `[admin]` |

#### Widget: sonarr

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `type` | `sonarr` | **required** | Selects this widget. |
| `url` | [URL](#addresses) | **required** | Sonarr's address as the Porch server reaches it. Example: `http://sonarr:8989` |
| `api_key` | [secret](#secrets) | **required** | Sonarr's API key (Settings → General → Security → API Key); it has full rights in Sonarr. Example: `{ env: SONARR_API_KEY }` |
| `fields` | list of any of `queue`, `missing`, `health`, `unknown`, `cutoff` | `[queue, missing, health]` | Up to three figures, shown in this order: queue (downloads in the queue, unmatched ones included), missing (monitored episodes that have aired and have no file), health (entries in System → Status → Health, notices included; a warning above 0), unknown (queued downloads Sonarr cannot match to a series; a warning above 0) and cutoff (monitored episodes whose file is below the quality cutoff, waiting for an upgrade). |
| `ca` | [secret](#secrets) | — | A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate. Example: `{ file: /run/secrets/ca.pem }` |
| `skip_tls_verify` | boolean | `false` | Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set. |
| `audiences` | [audiences](#audiences) | — | Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile. Example: `[admin]` |

#### Widget: radarr

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `type` | `radarr` | **required** | Selects this widget. |
| `url` | [URL](#addresses) | **required** | Radarr's address as the Porch server reaches it. Example: `http://radarr:7878` |
| `api_key` | [secret](#secrets) | **required** | Radarr's API key (Settings → General → Security → API Key); it has full rights in Radarr. Example: `{ env: RADARR_API_KEY }` |
| `fields` | list of any of `queue`, `missing`, `health`, `unknown`, `cutoff` | `[queue, missing, health]` | Up to three figures, shown in this order: queue (downloads in the queue, unmatched ones included), missing (monitored movies without a file, released or not; Radarr 5.6 or later), health (entries in System → Status → Health, notices included; a warning above 0), unknown (queued downloads Radarr cannot match to a movie; a warning above 0) and cutoff (monitored movies whose file is below the quality cutoff, waiting for an upgrade; Radarr 5.6 or later). |
| `ca` | [secret](#secrets) | — | A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate. Example: `{ file: /run/secrets/ca.pem }` |
| `skip_tls_verify` | boolean | `false` | Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set. |
| `audiences` | [audiences](#audiences) | — | Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile. Example: `[admin]` |

#### Widget: bazarr

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `type` | `bazarr` | **required** | Selects this widget. |
| `url` | [URL](#addresses) | **required** | Bazarr's address as the Porch server reaches it. Example: `http://bazarr:6767` |
| `api_key` | [secret](#secrets) | **required** | Bazarr's API key (Settings → Application → General → Security → API Key; Settings → General before 1.6.1); it has full rights in Bazarr. Example: `{ env: BAZARR_API_KEY }` |
| `fields` | list of any of `episode_subtitles`, `movie_subtitles`, `health`, `providers`, `announcements`, `episodes`, `movies` | `[episode_subtitles, movie_subtitles, health]` | Up to three figures, shown in this order: episode_subtitles (subtitles missing from episodes, one for each language the profiles ask for and an episode lacks; Bazarr 1.3 or later), movie_subtitles (the same for movies; Bazarr 1.3 or later), health (entries in System → Status → Health; a warning above 0), providers (subtitle providers Bazarr has paused after errors or limits), announcements (announcements not dismissed), episodes (episodes missing at least one subtitle, each counted once) and movies (movies missing at least one subtitle, each counted once). |
| `ca` | [secret](#secrets) | — | A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate. Example: `{ file: /run/secrets/ca.pem }` |
| `skip_tls_verify` | boolean | `false` | Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set. |
| `audiences` | [audiences](#audiences) | — | Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile. Example: `[admin]` |

#### Widget: paperless

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `type` | `paperless` | **required** | Selects this widget. |
| `url` | [URL](#addresses) | **required** | Paperless-ngx's address as the Porch server reaches it, by a host name Paperless-ngx accepts (PAPERLESS_URL, PAPERLESS_ALLOWED_HOSTS). Example: `http://paperless:8000` |
| `api_key` | [secret](#secrets) | **required** | The API auth token of the Paperless-ngx user Porch counts as (My Profile → API Auth Token); it has all of that user's rights, and the counts cover what that user may see. Example: `{ env: PAPERLESS_API_KEY }` |
| `fields` | list of any of `documents`, `inbox`, `characters`, `tags`, `correspondents`, `document_types`, `storage_paths` | `[documents, correspondents, tags]` | Up to three figures, shown in this order: documents (documents the user may see), inbox (documents with an inbox tag; a warning above 0; needs an inbox tag the user can see, as Paperless-ngx creates none, and without one the widget has no data), characters (characters of text in the documents; Paperless-ngx 1.14 or later, where before 3.0 there is no data while the user sees no documents), tags, correspondents and document_types (how many the user may see; Paperless-ngx 2.0 or later) and storage_paths (the same; Paperless-ngx 2.0 or later). |
| `ca` | [secret](#secrets) | — | A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate. Example: `{ file: /run/secrets/ca.pem }` |
| `skip_tls_verify` | boolean | `false` | Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set. |
| `audiences` | [audiences](#audiences) | — | Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile. Example: `[admin]` |

#### Widget: cleanuparr

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `type` | `cleanuparr` | **required** | Selects this widget. |
| `url` | [URL](#addresses) | **required** | Cleanuparr's address as the Porch server reaches it, with its base path if it has one. Example: `http://cleanuparr:11011` |
| `api_key` | [secret](#secrets) | **required** | Cleanuparr's API key, shown in its account settings; there is one, it is the admin's and it has full rights in Cleanuparr. Example: `{ env: CLEANUPARR_API_KEY }` |
| `fields` | list of any of `removed`, `strikes`, `recovered`, `cleaned`, `searches`, `events` | `[removed, strikes, cleaned]` | Up to three figures, shown in this order, each over the last 7 days: removed (downloads removed from the queues of Sonarr, Radarr and the other *arr apps, malware included), strikes (strikes issued; a download can get several), recovered (downloads that recovered and had their strikes reset, one for each download and kind of strike), cleaned (downloads removed after reaching their seeding goal), searches (searches Cleanuparr started in the *arr apps: for missing items, upgrades and replacements) and events (everything Cleanuparr logged, a removal counting twice). Cleanuparr 2.9.16 or later. |
| `ca` | [secret](#secrets) | — | A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate. Example: `{ file: /run/secrets/ca.pem }` |
| `skip_tls_verify` | boolean | `false` | Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set. |
| `audiences` | [audiences](#audiences) | — | Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile. Example: `[admin]` |

#### Widget: sparkyfitness

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `type` | `sparkyfitness` | **required** | Selects this widget. |
| `url` | [URL](#addresses) | **required** | SparkyFitness's address as the Porch server reaches it: its server, or the front end that passes /api on to it. Example: `http://sparkyfitness-server:3010` |
| `api_key` | [secret](#secrets) | **required** | An API key of the person the tile is for: the figures are that user's own. From SparkyFitness 1.8, make it read-only. Each person's tile needs a key of their own. Example: `{ env: SPARKYFITNESS_KEY_ALICE }` |
| `fields` | list of any of `eaten`, `remaining`, `progress`, `steps`, `burned`, `net` | `[eaten, remaining, progress]` | Up to three figures, shown in this order, all of today in the person's SparkyFitness time zone and in kcal: eaten (food logged), remaining (what is left of the day's goal, as SparkyFitness's Diary shows it; below 0 past the goal), progress (eaten as a share of the day's budget, with a bar; above 100% past it), steps (the steps checked in today), burned (exercise and steps, and the BMR where SparkyFitness counts it) and net (eaten minus burned; below 0 when more was burned). |
| `ca` | [secret](#secrets) | — | A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate. Example: `{ file: /run/secrets/ca.pem }` |
| `skip_tls_verify` | boolean | `false` | Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set. |

### `sites[]`

Entries never shown on the page, only found by search.

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `name` | string | **required** | Name of the site. Example: `Shop` |
| `url` | [URL](#addresses) | **required** | Address of the site. Example: `https://shop.example.com` |
| `description` | string | — | Words the site is also found by. Example: `shop marketplace` |
| `icon` | [icon](#icons) | — | Icon file name in the icons directory (svg, png, webp, jpg, jpeg or ico), or { light: FILE, dark: FILE } for one file per theme. Example: `shop.svg` |
| `audiences` | [audiences](#audiences) | — | Only these audiences find the site. Default: everyone. Example: `[admin]` |

<!-- end generated keys -->
