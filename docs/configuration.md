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
non-zero status if there is one. `porch schema` prints the schema. If the file does not exist, the
server starts with an empty page and, if the file's directory exists, picks the file up when it
appears.

- [Reading the tables](#reading-the-tables)
- [Secrets](#secrets)
- [Addresses](#addresses)
- [Icons](#icons)
- [Apps off the page](#apps-off-the-page)
- [Page background](#page-background)
- [Notifications](#notifications)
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
- The secret is read each time what uses it is shown or fetched. A replaced secret file applies
  without a restart; a changed environment variable needs one, as it is fixed when the process
  starts.
- If the variable is unset or empty, or the file is missing or empty, what uses the secret is left
  out: the tile of a widget shows as a plain tile, and the card of notifications says that the
  source is unavailable. The server logs it once, naming the variable or file and never the value.
- `porch validate` does not read secrets, so it cannot tell that one is missing.
- Values are never logged, never part of an error and never sent to the browser.

## Addresses

Every `url` is an absolute `http://` or `https://` address; without the scheme it is an error
(`add https://`).

- A tile's, link's and site's address is what the browser opens. It may have a query or a
  fragment.
- A monitor's, a widget's and a notification source's address is how the **Porch server** reaches
  the app, which may differ from the address a browser uses: a container name such as
  `http://immich:2283` works.
- A widget's and a notification source's `url` is the app's address only: no `user:pass@`, query or
  fragment. Credentials go in the secret keys.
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
- The page shows the file of the theme it is in, from the first paint. Both files are loaded with
  the page, so a switch of theme needs no download.
- A pair needs both keys: `{ light: a.svg }` alone is an error, as it says no more than `a.svg`.
- If one file of a pair is missing, the other one shows in both themes and the server logs the
  missing one once.
- Without an `icon`, or when its file is missing, a tile or a row of the search shows its initial
  on its colour.
- Porch ships no logos of web search engines.
  [dashboard-icons](https://github.com/homarr-labs/dashboard-icons) has one for each of the
  `search` engine presets. Copy its file (`svg/duckduckgo.svg`, for example) into the icons
  directory and set `icon: duckduckgo.svg`. Where the set has a file per theme, use a pair as
  above; open both files first, as not every pair in the set follows its naming.

## Apps off the page

A tile with `page: false` stays off the page, and search still finds it. To keep a tab's such
apps one click away, give the tab an Other apps button with `other_apps: true`:

```yaml
tabs:
  - name: Home
    other_apps: true
    groups:
      - name: Media
        tiles:
          - { name: Photos, url: "https://photos.example.com" }
          - { name: Music, url: "https://music.example.com", page: false }
```

- The button shows the icons of the tab's apps with `page: false` that the viewer may see, up to
  four, in the order of the file, then "Other apps" and the number of the apps. Any tab can have
  one, and only the current tab's button shows.
- On a computer it stays in the bottom right corner of the window, and the page leaves room below
  its last row for it. On a phone it stands at the end of the tab.
- It opens the palette on the apps (`is:hidden tab:Home`; `is:hidden` when the page has one tab).
  Without the script it is not shown.
- With no app off the page for the viewer, the tab has no button. A tab with nothing on the page
  but its button stays on the tab bar.
- An `other_apps: {}` item among a group's tiles, which placed the entry in the grid, is an error
  that says where to write the key now: on the tab.

## Page background

Behind the tiles, Porch shows its own wallpaper: hills under a night sky in the dark theme and at
dawn in the light one. `background` changes it:

```yaml
background: plain                                          # the theme's colour, no image
background: { image: mountains.jpg }                       # your image, from the icons directory
background: { image: { light: day.jpg, dark: night.jpg } } # one image per theme
background: { image: mountains.jpg, blur: 4, dim: 70 }     # blurred 4 px, under a 70% scrim
```

- The image is fixed to the window and covers it, cropped to fit, and fades into the theme's
  colour at the top and bottom. An image at least as wide as the widest screen it is seen on stays
  sharp; a JPEG or WebP of a few hundred KB is plenty.
- `dim` is how strongly the theme's colour covers the image, the same in both themes. Without it,
  the light theme uses 60% and the dark one 45%.
- Like an icon, the image is loaded with the page, both files of a pair too, and kept for new tabs
  and offline. If one file of a pair is missing, the other shows in both themes; if the image is
  missing, the page is plain.
- **Contrast is yours with your own image.** Porch's colours are checked against its own wallpaper
  only. With your image, check that the text and the status labels stay readable in both themes:
  a busy or bright image needs a higher `dim`, and `blur` calms detail behind the text.

## Notifications

With `notifications`, a card beside the clock shows the newest messages of your
[ntfy](https://ntfy.sh) topics:

```yaml
notifications:
  sources:
    - name: Household
      url: http://ntfy
      topics: [home, backups]
    - name: Servers
      url: http://ntfy
      topics: [servers]
      token: { env: NTFY_TOKEN }
      audiences: [admin]
```

- Each source is read with its own login, a `token` or a `username` and `password`, and shown to its
  own `audiences`. A read-only user is enough: Porch only reads. A topic everyone may read needs no
  login.
- The card shows the newest three messages of all the viewer's sources; on a window with fewer than
  three columns it is a strip under the clock with the newest one. It is there only for a viewer with a
  source.
- Porch keeps no messages. It shows those ntfy still has, 12 hours by default (`cache-duration` in
  ntfy's config), and at most the newest 50 of a source.
- ntfy is asked only while someone has the page open, at most every 30 seconds per source.
- A click on the card opens the full list: whole messages with their date, source, tags and link. A
  message shows as plain text, without its attachments and buttons. Priorities 4 and 5 have a
  warning sign.
- Hide takes a message, and its later updates, off the card and the list in this browser only, until
  the message expires in ntfy. An update with priority 4 or 5 shows again, so give a script's failures
  such a priority. Hiding can't be undone in Porch. In ntfy the message stays, so its own app still
  shows it.
- Messages that ntfy marks as updated, deleted or cleared change on the card too (ntfy 2.16 or
  later).
- Tested with ntfy 2.39.0.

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
and tabs around the header's value are dropped. Porch never logs user names, so take each name from
the login service's admin pages or its log. Use a name its users cannot change themselves
([by login service](reverse-proxy.md#headers-by-login-service)). When a person's account goes,
remove their audience and every `audiences` entry that names it, and check the file with
`porch validate`: a file that still names the audience is not applied, and a new account given the
same name would get the person's items.

On a browser profile that two people share, the first tab after one logs out and the other logs in
can show the previous person's page, kept by the Service Worker, for one round trip through the
proxy before it is replaced ([why](development/decisions/session-and-instant-load.md)). That page holds the
names, descriptions and addresses of the previous person's tiles and links (their widget figures and
notifications are never in it), so nothing private belongs in those.

An entry is an audience's name, or a list of names a viewer must all be in:

```yaml
audiences: [[admin, family], coworkers]   # admins who are also in family, and coworkers
```

`[admin]` and `[[admin]]` mean the same. An entry without names is an error, and so is `everyone`
among several names, where it changes nothing. `auth.anonymous_audiences` grants audiences rather
than testing them, so it is a plain list of names.

A widget may have `audiences` too, for figures meant for fewer viewers than its tile
([example](widgets/README.md#using-a-widget)). A viewer who sees the tile but passes none of the widget's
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
| `background` | `plain` or [`background`](#background) | — | What the page shows behind its content. Default: Porch's wallpaper, hills under a night sky in the dark theme and at dawn in the light one. 'plain' shows the theme's colour; { image: FILE } shows your own image, whose contrast with the text is yours to check. |
| `service_worker` | boolean | `true` | Serve the page and its files from the browser's own cache (a Service Worker), so a new tab opens at once. Browsers allow it only over HTTPS or on localhost. false removes the worker from browsers that have it. |
| `auth` | [`auth`](#auth) | — | How viewers are identified. |
| `audiences` | map of names to [`audiences.<name>`](#audiencesname) | — | Named groups of viewers: the viewers in some of the groups the proxy reports, or some users by name. Each audience has groups or users, not both. A name starts with a lowercase letter, then lowercase letters, digits, - and _. 'everyone' is reserved: every viewer is in that built-in audience. |
| `search` | [`search`](#search) | — | The web search offered as the last search result. |
| `weather` | [`weather`](#weather) | — | Weather on the clock card. Omit to show the clock alone. |
| `notifications` | [`notifications`](#notifications) | — | Messages from ntfy, in a card beside the clock. |
| `tabs` | list of [`tabs[]`](#tabs) | — | Tabs of the page, each with groups of tiles. |
| `sites` | list of [`sites[]`](#sites) | — | Entries never shown on the page, only found by search. |

### `background`

What the page shows behind its content. Default: Porch's wallpaper, hills under a night sky in the dark theme and at dawn in the light one. 'plain' shows the theme's colour; { image: FILE } shows your own image, whose contrast with the text is yours to check.

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `image` | [icon](#icons) | **required** | Image file from the icons directory (svg, png, webp, jpg, jpeg or ico), or { light: FILE, dark: FILE } for one per theme. It covers the window and is cropped to fit. Example: `mountains.jpg` |
| `blur` | integer | `0` | Blur of the image, in px, 0 to 20. |
| `dim` | integer | — | How strongly the theme's colour covers the image, in percent, 0 to 100, in both themes. Default: 60 in the light theme, 45 in the dark one. Example: `70` |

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

### `notifications`

Messages from ntfy, in a card beside the clock.

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `sources` | list of [`notifications.sources[]`](#notificationssources) | — | The ntfy servers and topics to show messages from, together, newest first. |

### `notifications.sources[]`

The ntfy servers and topics to show messages from, together, newest first.

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `name` | string | **required** | Name of the source: the title of its messages that have none, and what the card names when the source cannot be read. Each source has its own. Example: `Backups` |
| `url` | [URL](#addresses) | **required** | The ntfy server's address as the Porch server reaches it, without a topic. Example: `http://ntfy` |
| `topics` | list of strings | **required** | The topics to read, at most 150. Porch never sends a topic's name to the browser and never logs it: on a server open to everyone, such as ntfy.sh, whoever knows the name can read the topic. Example: `[backups, alerts]` |
| `token` | [secret](#secrets) | — | An access token of a user who may read the topics. Not with username and password. Example: `{ env: NTFY_TOKEN }` |
| `username` | [secret](#secrets) | — | A user who may read the topics. Set together with password; not with token. Example: `{ env: NTFY_USER }` |
| `password` | [secret](#secrets) | — | That user's password. Set together with username. Example: `{ file: /run/secrets/ntfy_password }` |
| `ca` | [secret](#secrets) | — | A CA certificate (PEM) to trust besides the system's, for a server with a self-signed certificate. Example: `{ file: /run/secrets/ca.pem }` |
| `skip_tls_verify` | boolean | `false` | Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set. |
| `audiences` | [audiences](#audiences) | — | Only these audiences get the source's messages. Default: everyone. Example: `[admin]` |

### `tabs[]`

Tabs of the page, each with groups of tiles.

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `name` | string | **required** | Name of the tab. It is also the tab's address on the page (#tab-name), so two tabs need names that differ in more than case and punctuation. A long name is shortened on the tab bar, with the whole name as its tooltip; the More menu shows names whole. Example: `Home` |
| `audiences` | [audiences](#audiences) | — | Only these audiences see the tab. Default: everyone. Example: `[admin]` |
| `groups` | list of [`tabs[].groups[]`](#tabsgroups) | — | Groups of tiles in the tab. |
| `other_apps` | boolean | `false` | Show an Other apps button for the tab, with the icons of its apps that have page: false and their number. It stands in the window's bottom right corner on a computer and at the end of the tab on a phone, and opens the apps in the palette. A tab with nothing but its button stays on the tab bar. |

### `tabs[].groups[]`

Groups of tiles in the tab.

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `name` | string | — | Name of the group. Example: `Media` |
| `audiences` | [audiences](#audiences) | — | Only these audiences see the group. Default: everyone. Example: `[admin]` |
| `tiles` | list of [`tabs[].groups[].tiles[]`](#tabsgroupstiles) | — | Apps shown as tiles, in order. |
| `links` | list of [`tabs[].groups[].links[]`](#tabsgroupslinks) | — | Small shortcuts shown in the group. |

### `tabs[].groups[].tiles[]`

Apps shown as tiles, in order.

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `name` | string | **required** | Name of the app. Example: `Photos` |
| `description` | string | — | Short description, also matched by search. Example: `Photo library` |
| `url` | [URL](#addresses) | **required** | Address the tile opens. Example: `https://photos.example.com` |
| `icon` | [icon](#icons) | — | Icon file name in the icons directory (svg, png, webp, jpg, jpeg or ico), or { light: FILE, dark: FILE } for one file per theme. Drawn whole on the tile, without a background; a square image fits best. Example: `photos.svg` |
| `color` | string | — | Tint of the tile, '#rgb' or '#rrggbb' (quote it: a bare # starts a YAML comment). Example: `"#4250af"` |
| `audiences` | [audiences](#audiences) | — | Only these audiences see the tile. Default: everyone. Example: `[admin]` |
| `page` | boolean | `true` | Show the tile on the page. false keeps it off the page, and search still finds it. A group with nothing left on the page (no tile and no link) is not shown, nor is a tab, unless it has an Other apps button (other_apps). |
| `monitor` | `false` or [`tabs[].groups[].tiles[].monitor`](#tabsgroupstilesmonitor) | — | Status check. Default: probe 'url' (any answer below 500 is up). false turns it off; {url: ...} probes another address. |
| `widget` | [widget](#widgets) | — | Live numbers from the app. 'type' selects the widget; ca and skip_tls_verify are the same on every type, audiences on every type but a personal one, whose tile is for one person (docs/widgets/README.md, Personal widgets); the other keys depend on the type. |

### `tabs[].groups[].tiles[].monitor`

Status check. Default: probe 'url' (any answer below 500 is up). false turns it off; {url: ...} probes another address.

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `url` | [URL](#addresses) | — | Address to probe instead of the tile's, such as an internal health endpoint. Example: `http://immich:2283/api/server/ping` |

### Widgets

A tile's `widget` is an object whose `type` selects a widget type. Each type has a page under [`widgets/`](widgets/README.md) with its keys, what it shows and how to create its credentials.

### `tabs[].groups[].links[]`

Small shortcuts shown in the group.

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `name` | string | **required** | Name of the link, also matched by search. Example: `Docs` |
| `url` | [URL](#addresses) | **required** | Address the link opens. Example: `https://docs.example.com` |
| `icon` | [icon](#icons) | — | Icon file name in the icons directory (svg, png, webp, jpg, jpeg or ico), or { light: FILE, dark: FILE } for one file per theme. Example: `docs.svg` |
| `icon_only` | boolean | `false` | Show only the icon; the name becomes the tooltip and the label for screen readers. Needs icon. |
| `audiences` | [audiences](#audiences) | — | Only these audiences see the link. Default: everyone. Example: `[admin]` |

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
