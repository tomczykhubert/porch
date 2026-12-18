# Widgets

A widget puts live figures on a tile: what an app holds and what it uses (for Immich: photos,
videos, how full its disk is). The Porch server fetches them, with credentials that never leave
it, and the page asks for them as it opens and shows them a moment later, then refreshes them.
Whether the app answers at all is the tile status's job, not the widget's.

Why it works this way, and what was rejected, is in [`decisions/widgets.md`](development/decisions/widgets.md).

## Using a widget

Add `widget:` to a tile in the config. Every key of each type is in the
[configuration reference](configuration.md#widgets). Secrets come from an environment variable or a
file, never from the config file itself:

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

- A widget shows up to three figures. Where a widget offers a menu (Jellyfin, Alertmanager, Proxmox
  Backup Server, Backrest, Seerr, Sonarr, Radarr, Bazarr, Cleanuparr, Paperless-ngx, SparkyFitness),
  `fields` picks up to three of its names, shown in the order given; without `fields`, the widget
  shows its defaults. A name, once offered, keeps working: a rename keeps the old name as an alias,
  with a warning in the log, for at least one release. Each figure's threshold is fixed: the config
  holds where the app is, its credentials and, where offered, the figures. The one exception is how
  old a backup may be on a Proxmox Backup Server, which PBS cannot know (`max_age_hours`); Backrest
  knows its own schedules, so it needs none.
- The widget's `url` and the secret forms follow the rules in the reference's
  [Addresses](configuration.md#addresses) and [Secrets](configuration.md#secrets) sections: a
  secret that cannot be read leaves the widget out.
- If the app fails, the last figures stay for 5 minutes; after that, and when there were never any,
  the tile says it has no data.
- Figures are fetched only while someone looks, at most every 30 seconds per widget. Figures
  older than that are never shown as current: the page shows a placeholder until fresh ones come
  (the 5-minute keep after a failure is the one exception). The page itself, which the browser
  keeps for instant new tabs, never holds figures.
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
  error. The entries are written as on any item
  ([Audiences](configuration.md#audiences)). A [personal widget](#personal-widgets) has no
  `audiences`: its tile is for one person.
- An admin's or superuser's key on a tile for everyone counts what that account may see, other
  users' private items included (Immich's photos, Paperless-ngx's documents); for such a key, give
  the figures to fewer viewers with `audiences: [admin]`.

## Personal widgets

Some apps answer with one person's own data, read with a key of that person's: SparkyFitness
shows what they ate today. A widget of such a type is **personal**, and its tile is for that one
person. Porch holds it to that:

- The tile lists exactly one audience, of `users:` with exactly one user name. Anything else is a
  config error with its position: no `audiences`, `everyone`, two audiences, an entry of several
  (`[[alice, family]]`), an audience of groups, an audience of several users.
- The widget has no `audiences` key: its figures are the tile's person's, so there is no one else
  to give them to.
- Each person's tile needs a secret of their own. The same environment variable, or the same file
  path however it is written (relative or absolute, `/run/secrets/fit` and `/run/secrets/./fit`),
  in personal tiles of two persons is an error, reported at the second one. Two tiles of one person
  may share one. Porch compares the references, not what they hold: two links to one file, or two
  variables holding the same key, pass unnoticed.
- Audiences of users need a login (`auth.mode: forward`, [Audiences](configuration.md#audiences)),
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

The server sends a person's tile, and its figures, only to the viewer with that user name, as for
any audience of users. The figures are never in the page the browser keeps, and the answer that
carries them is never stored by the browser. The server keeps them for each person apart: a
reload that gives a tile to someone else, even with the same secret file now holding their key,
starts from nothing for them.

What Porch cannot check is whose key a variable or file holds: alice's key in
`SPARKYFITNESS_KEY_BOB` shows bob her figures. Name each variable or file after its person, and
make the key read-only where the app can. The user name must be one people cannot change
themselves ([Audiences](configuration.md#audiences)), or a person could take another's.

## Immich

Shows photos, videos and how full the library's disk is; the disk shows as a warning at 90%.

The key must belong to an **admin** account (Immich serves the statistics to admins only) and hold
two permissions: `server.statistics` and `server.storage`. In Immich: *Account settings → API keys
→ New API key*, choose those two permissions, and give the key to Porch as a secret.

## Jellyfin

Shows a [Jellyfin](https://jellyfin.org) server: by default, the streams playing now and how many
movies and episodes its libraries hold. `fields` picks up to three of:

| Name | Shows | Default |
| --- | --- | --- |
| `playing` | streams playing now; paused ones are left out (below) | yes |
| `paused` | streams paused now | |
| `movies` | movies | yes |
| `series` | series | |
| `episodes` | episodes with a file; missing episodes are not counted | yes |
| `albums` | music albums | |
| `songs` | songs | |
| `books` | books; audiobooks are not counted | |
| `music_videos` | music videos | |
| `collections` | collections of movies or series | |

No figure has a threshold: what plays and what the libraries hold never needs anyone to act. The
widget is for Jellyfin 10.7 or later, where every name answers, and is tested against the answers
of Jellyfin 12.4.

**What is counted.**
- A stream is a device with something on, whoever watches: two people at one screen are one
  stream, and one person on a phone and a laptop are two. Video, music and live TV all count.
- `playing` leaves paused streams out, and `paused` counts them. Jellyfin stops a stream, playing
  or paused, within about ten minutes of its client no longer reporting (it crashed, or lost the
  network), so it may count until then. A client left on pause keeps reporting, so its stream
  shows in `paused` for as long as the client stays on. From Jellyfin 10.9 the
  `InactiveSessionThreshold` setting in Jellyfin's `system.xml` (minutes; 0, the default, is off)
  ends a paused stream sooner; the dashboard has no field for it.
- The library figures count every library on the server, whatever a user may see in Jellyfin. If
  some viewers should not see them, give the widget `audiences`.
- Artists, trailers and programs are not on the menu: Jellyfin before 12.0 always answers 0 for
  them, which would show as a true figure.
- Jellyfin lists every connected client among its sessions, each with what it plays; with a great
  many at once, the answer can pass Porch's 1 MiB cap, and then the tile has no data.

**Reaching it.** Point `url` at Jellyfin on the internal network, as Porch's container reaches it
(`http://jellyfin:8096`), with Jellyfin's base URL if one is set (*Dashboard → Networking → Base
URL*; for example `http://jellyfin:8096/jellyfin`), not through the forward-auth proxy, which
would answer with its login (a redirect is never followed). The widget asks `GET /Sessions` and
`GET /Items/Counts`, only those the shown figures need, and nothing else. Of the sessions it reads
only whether each has something on and whether it is paused: no user, device or title reaches the
page.

**The key.** In Jellyfin, *Dashboard → API Keys*, add a key (named, for example, Porch) and give it
to Porch as a secret. Every Jellyfin API key has an administrator's rights: whoever holds it can
do anything on the server, so keep it in a secret. From 10.9 a user who is not an administrator
sees only their own streams, and an administrator's login token belongs to a signed-in device and
stops working when that device signs out, so an API key is the credential to use. The widget sends
it in the `Authorization` header, as `MediaBrowser Token="…"`, the one form every Jellyfin from
10.7 accepts with its default settings, never in the address. A wrong key is refused (401), and the
log says so.

```yaml
widget:
  type: jellyfin
  url: http://jellyfin:8096
  api_key: { env: JELLYFIN_API_KEY }   # or { file: /run/secrets/jellyfin_api_key }
  fields: [playing, paused, songs]     # leave out for playing, movies, episodes
```

## Proxmox VE

Shows how many guests are running out of all of them (virtual machines and containers together;
templates are not counted), and CPU and memory in use. Neither has a threshold: CPU peaks briefly
all the time, and memory is usually full by design (ZFS keeps its cache in it). In a cluster the
figures cover all online nodes together. Per-node figures are not shown: the three figures describe
the cluster as a whole; a node that is down shows only as its guests not running.

The widget needs an API token that may read the cluster's resources: the `PVEAuditor` role on `/`
is enough. On the Proxmox host, a user for Porch and a token with privilege separation, so the token
holds only the role given to it:

```sh
pveum user add porch@pve
pveum acl modify / --users porch@pve --roles PVEAuditor
pveum user token add porch@pve dash --privsep 1
pveum acl modify / --tokens 'porch@pve!dash' --roles PVEAuditor
```

`token add` prints the token's secret once. The token ID is `porch@pve!dash`. A token's rights are
those both it and its user hold, so the user needs the role too.

```yaml
widget:
  type: proxmox
  url: https://pve.example.com:8006
  token_id: { env: PROXMOX_TOKEN_ID }
  token_secret: { file: /run/secrets/proxmox_token }
```

## Proxmox Backup Server

Shows one datastore of a Proxmox Backup Server: by default, the machines whose backup is overdue,
how long ago the newest backup was, and the failed tasks of the last 24 hours. For several
datastores, add a tile for each. `fields` picks up to three of:

| Name | Shows | Warning | Default | Oldest version |
| --- | --- | --- | --- | --- |
| `overdue` | machines (backup groups: a virtual machine, a container or a host) whose newest backup is older than `max_age_hours` | above 0 | yes | 1.0 |
| `last_backup` | how long ago the datastore's newest backup was: minutes below an hour, hours below two days, then days | older than `max_age_hours` | yes | 1.0 |
| `usage` | the share of the datastore's disk in use, with a bar; filesystem datastores only (below) | 90% or more | | 4.1.6 |
| `failed` | backup, verify, sync, prune and garbage collection tasks of the whole server that started in the last 24 hours and failed | above 0 | yes | 1.0 |

The widget is tested against the answers of PBS 4.2. The last column is the first release whose
source answers each name.

**How old a backup may be.** PBS does not know when backups are due: the schedules live in Proxmox
VE, or in whatever sends the backups. So `max_age_hours` (a whole number of hours from 1 to 8760,
a year; default 26) says how old a machine's newest backup may be; older is overdue. 26 suits a
daily backup: a day, the time the run takes, and a sync to a second datastore after it, whose
copies are as old as the backups they copy until the next sync ends. For a weekly backup,
something like 170.

**What is counted.**
- Only the datastore's root namespace is read: backups in other namespaces are not counted, and a
  datastore with no backups in its root namespace leaves the tile with no data.
- A machine removed from Proxmox VE keeps its backup group in PBS, so it stays overdue until its
  group is removed in PBS.
- `failed` covers the whole server, every datastore and every user: a task that ended with
  anything but OK or warnings, "unknown" included. A task still running is not counted, nor are
  the server's other tasks, such as a restore's reader (which fails whenever a client goes away),
  tape jobs and updates. More than 500 unsuccessful tasks in 24 hours, warnings and readers
  included, leave the tile with no data rather than a count too low.
- `usage` is for a datastore on a filesystem. On an S3 datastore PBS's used and total describe its
  local cache, not the bucket, so a tile showing `usage` has no data; and before 4.1.6 PBS does
  not say whether a datastore is on S3, so `usage` needs 4.1.6. That is why it is not a default.
  PBS answers the usage of every datastore at once, each with a month of history, so with a few
  dozen datastores the answer passes Porch's 1 MiB cap and `usage` has no data. A datastore
  without figures has no data too, and the log says why: not mounted, not readable by PBS, or not
  auditable by the token.

**The token.** The widget needs an API token with the Audit role on `/`, which reads statuses,
lists backups (never their contents) and changes nothing. On the PBS host, a user for Porch and a
token, each with the role:

```sh
proxmox-backup-manager user create porch@pbs
proxmox-backup-manager acl update / Audit --auth-id porch@pbs
proxmox-backup-manager user generate-token porch@pbs dash
proxmox-backup-manager acl update / Audit --auth-id 'porch@pbs!dash'
```

`generate-token` prints the token's secret (`value`) once. The token ID is `porch@pbs!dash`. A
token's rights are those both it and its user hold, so the user needs the role too. With the role
on less than `/`, the figures cover only what the token may see: its own backups and tasks. A wrong
token is refused (401), and the log says so.

**The certificate.** PBS installs with a self-signed certificate, `/etc/proxmox-backup/proxy.pem`:
copy that file (never `proxy.key` beside it) into Porch's container and give it as `ca`. It names
the host's names, `localhost` and the loopback addresses, not the address the host has on your
network (`proxmox-backup-manager cert info` lists its names and fingerprint). So `url` uses a name
the certificate holds, on port 8007, and Porch's container must resolve that name: in Compose with
`extra_hosts: ["pbs.example.com:192.0.2.10"]`, in Kubernetes with `hostAliases`. Copy the file
again after the certificate is renewed or the host renamed. A certificate from a public authority
(ACME) needs no `ca`; `skip_tls_verify` is the fallback ([Certificates](#certificates)).

```yaml
widget:
  type: pbs
  url: https://pbs.example.com:8007          # a name its certificate holds
  token_id: { env: PBS_TOKEN_ID }
  token_secret: { file: /run/secrets/pbs_token }
  ca: { file: /run/secrets/pbs-proxy.pem }   # the host's /etc/proxmox-backup/proxy.pem
  datastore: local
  max_age_hours: 26                          # the default
  fields: [overdue, usage, failed]           # leave out for overdue, last_backup, failed
```

## Backrest

Shows the backup plans of a [Backrest](https://github.com/garethgeorge/backrest), a web UI and
scheduler for restic: by default, the plans Backrest marks overdue, how long ago the newest backup
was, and the plans whose last backup failed. `fields` picks up to three of:

| Name | Shows | Warning | Default | Oldest version |
| --- | --- | --- | --- | --- |
| `overdue` | plans Backrest marks overdue today | above 0 | yes | 1.14 |
| `last_backup` | how long ago the newest successful backup of any plan was (one with warnings counts): minutes below an hour, hours below two days, then days | when Backrest marks that backup's plan overdue | yes | 1.14 |
| `failing` | plans whose last finished backup failed | above 0 | yes | 1.6 |
| `failed` | backups that failed in the last 30 days, all plans together | — | | 1.6 |
| `added` | the data the backups added to their repositories in the last 30 days, all plans together: in bytes below 1000 ("0 B"), then in KiB, MiB, GiB or TiB (steps of 1024, as Backrest shows sizes) | — | | 1.6 |

The widget is for Backrest 1.14 or later, and is tested against the answers of Backrest 1.15.0.
The last column is the first release whose source answers each name. Before 1.14 a tile showing
`overdue` or `last_backup` has no data, and the log names 1.14; `failing`, `failed` and `added`
work from 1.6.

**What is counted.** Every figure comes from one answer, the summaries of Backrest's own dashboard,
and counts plans, never repositories: a repository is overdue only once its slowest plan is, and
every backup belongs to one plan and one repository, so counting both would count it twice.
- A plan is overdue by Backrest's own measure, the mark on today in its dashboard: no successful
  backup today, and none for 1.25 times its schedule's period. So Porch has no limit to set. A
  plan without a schedule is never overdue, nor is one that never had a successful backup. The
  summaries leave pauses out, so a paused plan turns overdue once its period has passed.
- A backup that ended with warnings is a success, as Backrest counts it. A plan is failing while
  its last backup that finished (with success, warnings or an error) failed: one still running and
  one cancelled leave it as it was. A backup running when Backrest restarted ends as a failure.
- A dry run (*Dry Run Backup* in a plan's menu) is no backup for `overdue`, which Backrest
  decides, but its summary lists it among the recent backups like any other, with no mark: so it
  counts for `last_backup` (a successful dry run shows as the newest backup) and for `failing` (a
  successful one clears a failure, a failed one makes one), and Backrest counts it in `failed` and
  `added` too.
- `failing` and `last_backup` read each plan's newest 60 backups (before 1.15, only those of the
  last 30 days), so a plan whose last success is older shows only in `overdue`; a Backrest where no
  plan has a successful backup among them leaves a tile showing `last_backup` with no data.
- `failed` counts every failure of the 30 days, also those a later backup made good, so it has no
  warning: `failing` is the figure to act on. `added` is restic's data added: what deduplication
  left to store, before compression.
- From 1.15, a plan also counts the snapshots Backrest found in its repository with the plan's
  tag and no backup of its own in Backrest's log, each as a successful backup: such a snapshot
  feeds `last_backup` and, being the newest, clears `failing`.
- A Backrest with no plans leaves the tile with no data. The answer passes Porch's 1 MiB cap only
  with about a hundred plans and repositories together.

**Reaching it.** Point `url` at Backrest on the internal network, as Porch's container reaches it
(`http://backrest:9898`), not through the forward-auth proxy, which would answer with its login (a
redirect is never followed). The widget asks `POST /v1.Backrest/GetSummaryDashboard` and nothing
else; it never asks for Backrest's configuration, which holds the paths, the repositories'
addresses and the hooks.

**The login.** With Backrest's login off (*Settings → Authentication → Disable Authentication*),
as is usual behind an SSO proxy, the widget needs no credentials, and anyone who reaches Backrest's
port can control it. With the login on, the widget needs a Backrest user's name and password, sent
as basic auth on each refresh (Backrest checks the password with bcrypt, at most once every 30
seconds per widget). Backrest's users have no roles: whoever has the password can do anything in
Backrest, so keep it in a secret. A wrong login is refused (401), and the log says so.

```yaml
widget:
  type: backrest
  url: http://backrest:9898
  username: { env: BACKREST_USER }                  # leave both out with Backrest's login off
  password: { file: /run/secrets/backrest_password }
  fields: [overdue, failing, added]                 # leave out for overdue, last_backup, failing
```

## AdGuard Home

Shows the DNS queries over the period AdGuard keeps its statistics for, the share it blocked (with a
bar), and the average time it took to answer. The label names the period: "queries, 24 h" for a
day, "queries, 7 days" for whole days, and hours for a custom period that is not ("queries, 36 h").
The period is set in AdGuard: *Settings → General settings → Statistics*.

AdGuard Home has no read-only users: if its login is on, the widget needs an AdGuard user's name
and password, which can change its settings. Behind an SSO proxy, AdGuard's own login is often off,
and Porch, reaching it directly, needs no credentials:

```yaml
widget:
  type: adguard
  url: http://adguard:3000
```

With the login on, both are set (one without the other is an error):

```yaml
widget:
  type: adguard
  url: http://adguard:3000
  username: { env: ADGUARD_USER }
  password: { file: /run/secrets/adguard_password }
```

## Alertmanager

Shows how many of an Alertmanager's alerts are firing: by default the active alerts and the
silenced ones. It reads Alertmanager directly, or through Grafana's proxy for an Alertmanager data
source. `fields` picks up to three of:

| Name | Counts | Warning | Default | Oldest version |
| --- | --- | --- | --- | --- |
| `active` | alerts Alertmanager notifies about: firing, neither silenced nor inhibited, and new ones it has not processed yet | above 0 | yes | 0.17 |
| `silenced` | alerts a silence matches | — | yes | 0.17 |
| `inhibited` | alerts another firing alert inhibits | — | | 0.17 |

The counts come from one answer, `/api/v2/alerts`, which lists every alert that has not resolved:
a resolved alert is not counted. An alert both silenced and inhibited counts in both, as the
checkboxes of Alertmanager's own page show it. An alert muted by a time interval
(`mute_time_intervals`) is still active for Alertmanager, so it counts as active. There is no
"muted" figure: the alerts endpoint leaves `mutedBy` empty, so it would always be 0. Only `active`
shows as a warning: a firing alert is something to act on, and silencing it is the act; a silenced or
inhibited alert has been dealt with already, or its cause shows on its own.

The widget is for Alertmanager 0.17 or later, and is tested against the answers of Alertmanager
0.35, directly and through Grafana 13.4. The API it reads dates from 0.16, but before 0.17 an
alert's state, silences and inhibitions in the answer were not kept current.

**The filter.** `filter` narrows what is counted, with Alertmanager's own matchers, one per item;
an alert counts when it matches them all. Each is a label name, one of `=`, `!=`, `=~` and `!~`
with no spaces around it, and the value in double quotes: `severity!="none"`,
`alertname=~"Disk.*|Ssd.*"`. A regex matches the whole value, as in Alertmanager. Porch checks
each matcher when it reads the config, and the error says where and what is wrong. Write the list
as a block, with each item in single quotes, so YAML leaves the double quotes alone; a flow list
(`[...]`) splits an item at a comma inside its value. Inside the value, a backslash starts one of
three escapes: `\\` for a backslash, `\"` for a double quote and `\n` for a line break, the only
ones every Alertmanager reads the same way. A regex's backslash is written `\\`, as in
`instance=~"host\\d+"`; Porch refuses `\d` and any other escape, which Alertmanager's default mode
would take as the text it is (`\x41` as those four characters, not `A`), quietly counting other
alerts.

Many setups have an alert that always fires, a dead man's switch (`Watchdog`, often with
`severity: none`), which proves the alerting works. Without a filter it keeps a warning on the tile all
the time; leave it out with `severity!="none"`, or by name with `alertname!~"Watchdog|…"`.

**Directly.** Point `url` at Alertmanager on the internal network, as Porch's container reaches it
(`http://alertmanager:9093`), not through the forward-auth proxy, which would answer with its login
(a redirect is never followed). With `--web.route-prefix`, the prefix goes in `url`. Alertmanager
asks for no credentials by default; with basic auth in its `--web.config.file`, set `username` and
`password` (not with `token`, which is a config error). Its API has no read-only mode: whoever
reaches it can also create and delete silences. Porch only reads `/api/v2/alerts`, and never asks
`/api/v2/status`, which holds the whole configuration, receivers' webhook addresses and tokens
included.

```yaml
widget:
  type: alertmanager
  url: http://alertmanager:9093
  filter:
    - 'severity!="none"'
  fields: [active, silenced, inhibited]  # leave out for active, silenced
```

**Through Grafana.** Grafana passes the request to an Alertmanager data source at
`/api/alertmanager/<UID>`, where the UID is the last part of the data source's address in
*Connections → Data sources*. Create a service account with the role **Viewer**, which may read
the alerts, and a token for it with an expiry date; Porch sends it as a bearer token. The token
works whether Grafana's own login is a password or an SSO proxy, which often turns basic auth off.
A missing or wrong token is refused (401), and the log says so. **A Viewer token can also read
every dashboard and query every data source through Grafana's API**, metrics and logs included:
keep it in a secret. Grafana OSS has no narrower role. Grafana's built-in Alertmanager is not
tested.

```yaml
widget:
  type: alertmanager
  url: http://grafana:3000/api/alertmanager/prometheus-am  # the data source's UID at the end
  token: { file: /run/secrets/grafana_token }
  filter:
    - 'severity!="none"'
```

An answer is read up to 1 MiB, about a thousand alerts; past that the tile has no data, and a
`filter` narrows it.

## Seerr

Shows counts of the media requests and issues in a Seerr: by default, pending requests, processing
ones and open issues. The counts cover every user's requests, whoever looks at the tile. `fields`
picks up to three of:

| Name | Counts | Warning | Default | Oldest version |
| --- | --- | --- | --- | --- |
| `pending` | requests waiting for an admin to approve or decline them | above 0 | yes | Seerr 3.0; Overseerr 1.17, Jellyseerr 1.0 |
| `processing` | approved requests whose media is not available yet | — | yes | Seerr 3.0; Overseerr 1.20, Jellyseerr 1.0 |
| `issues` | open issues (reported, not resolved) | above 0 | yes | Seerr 3.0; Overseerr 1.30, Jellyseerr 1.1.1 |
| `approved` | approved requests, not yet completed: the processing ones and those available | — | | Seerr 3.0; Overseerr 1.17, Jellyseerr 1.0 |
| `completed` | completed requests | — | | Seerr 3.0 |
| `total` | every request, declined ones included | — | | Seerr 3.0; Overseerr 1.29, Jellyseerr 1.1 |

The widget is for Seerr 3.0 or later, and is tested against Seerr's answers. Overseerr and
Jellyseerr, the projects Seerr continues, answer every name but `completed`: the table gives the
first release whose source answers each one (Jellyseerr 1.0 is its first release). They are not
tested. A name the app does not answer leaves the widget with no data, and the server's log names
the missing count.

The key is Seerr's API key, in *Settings → General → API Key*. Seerr has one key, and it acts as
the original admin account; the widget only reads the two counts. A wrong key is refused (403),
and the log says so:

```yaml
widget:
  type: seerr
  url: http://seerr:5055
  api_key: { env: SEERR_API_KEY }
  fields: [pending, approved, issues] # leave out for pending, processing, issues
```

## Sonarr and Radarr

Shows counts from a Sonarr (TV series) or a Radarr (movies): by default, the downloads in the
queue, the missing items and the entries of the health list. The counts cover the whole library,
whoever looks at the tile. `fields` picks up to three of:

| Name | Counts in Sonarr | Counts in Radarr | Warning | Default | Oldest version |
| --- | --- | --- | --- | --- | --- |
| `queue` | downloads in the queue, those the app cannot match to a series or movie included, and releases a delay profile holds back | the same, for movies | — | yes | Sonarr 3, Radarr 3.0 |
| `missing` | monitored episodes that have aired and have no file | monitored movies without a file, released or not | — | yes | Sonarr 3, Radarr 5.6 |
| `health` | entries in *System → Status → Health* | the same | above 0 | yes | Sonarr 3, Radarr 3.0 |
| `unknown` | queued downloads the app cannot match to a series or movie, which usually need a manual import | the same, for movies | above 0 | | Sonarr 3, Radarr 3.0 |
| `cutoff` | monitored episodes whose file is below the quality cutoff, waiting for an upgrade | the same, for movies | — | | Sonarr 3, Radarr 5.6 |

The health list has one entry per kind of problem, so three failing indexers are one entry.
Notices count too, though the app shows a notice alone in blue: a notice is a rare message meant
for an admin to act on, and a tile that warns for one is pointing at something to read.
`queue`, `missing` and `cutoff` never warn: a download in the queue is work in progress,
an item is missing between the day it airs and the day a release is found (in Radarr also before
the movie is out), and the app upgrades items below the cutoff by itself.

The widget is tested against the answers of Sonarr 4.0 and Radarr 7.0. The last column is the
first release whose source answers each name. Before 5.6, Radarr does not answer `missing` or
`cutoff`: a name the app does not answer leaves the widget with no data, and the server's log
names the path.

The key is the app's API key, in *Settings → General → Security → API Key*. Sonarr and Radarr have
one key, and it can do anything the web interface can, such as changing settings and deleting series
or movies with their files. Other tools you connect (Prowlarr, Seerr, Bazarr) use the same key. The
widget only reads counts. Keep the key in a secret: anyone who has it controls the app, and
regenerating it in the app means updating every tool that uses it. A wrong key is refused (401), and
the log says so. The API asks for the key even when the app leaves its login to a proxy
(*Authentication: External*).

If the app runs under a URL base, put it in `url`:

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

## Bazarr

Shows counts from a Bazarr (subtitles for the shows and movies Sonarr and Radarr manage): by
default, the subtitles missing from episodes and from movies, and the entries of the health list.
The counts cover the whole library, whoever looks at the tile. `fields` picks up to three of:

| Name | Counts | Warning | Default | Oldest version |
| --- | --- | --- | --- | --- |
| `episode_subtitles` | subtitles missing from episodes: one for each language (and forced or hearing-impaired variant) the languages profiles ask for and an episode lacks; the number on *Wanted → Episodes* in Bazarr's menu | — | yes | 1.3 |
| `movie_subtitles` | the same, for movies (*Wanted → Movies*) | — | yes | 1.3 |
| `health` | entries in *System → Status → Health* | above 0 | yes | 0.9.6 |
| `providers` | subtitle providers Bazarr has paused after an error or a limit (*System → Providers*) | — | | 0.9.4 |
| `announcements` | announcements not dismissed (*System → Announcements*) | — | | 1.2 |
| `episodes` | episodes missing at least one subtitle, each counted once | — | | 0.9.4 |
| `movies` | movies missing at least one subtitle, each counted once | — | | 0.9.4 |

`episode_subtitles` and `movie_subtitles` count subtitles, not items: an episode missing English
and Polish counts 2, and `episodes` and `movies` give the number of items. Both follow Bazarr's own
exclusions (excluded tags, series types and season 0, and monitored items only where those
settings are on), as its *Wanted* pages do. Before 1.3, Bazarr's number of the same name counted
items.

`health` warns above 0: every entry is something for an admin to fix, such as a root folder
Bazarr cannot reach or a missing languages profile. Bazarr 1.6.3 adds two
entries: a *Settings → Application → General → Host → Allowed hosts* list that is empty or holds
only `*` (the default is empty), so the tile warns until the list names hosts; and Socket.IO
handshakes refused for a scheme mismatch behind a proxy, which stays until Bazarr restarts. The
other figures never warn: missing subtitles are filled in as providers
publish them and are missing in most libraries most of the time, a paused provider resumes when
its pause ends, and an announcement is news.

The widget is tested against the answers of Bazarr 1.6. The last column is the first release
whose source answers each name with this meaning. A name the app does not answer leaves the widget
with no data, and the server's log names the path.

The key is Bazarr's API key, in *Settings → Application → General → Security → API Key* (*Settings → General* before 1.6.1). Bazarr has one key, and
it can do anything its API can: change settings, download and delete subtitles, and read every
setting, including the API keys of the Sonarr and Radarr it connects to and the subtitle
providers' passwords. The widget only reads counts. Keep the key in a secret. A wrong key is
refused (401), and the log says so. The API asks for the key whatever Bazarr's own login is.

From Bazarr 1.6.3, a filled-in *Settings → Application → General → Host → Allowed hosts* list must include the host name in the widget's
`url` (`bazarr` in `http://bazarr:6767`): Bazarr answers other names with 400, and the tile has no
data. An empty list accepts any name.

If Bazarr runs under a URL base, put it in `url`:

```yaml
widget:
  type: bazarr
  url: http://bazarr:6767           # or http://bazarr:6767/bazarr under a URL base
  api_key: { env: BAZARR_API_KEY }
  fields: [episode_subtitles, health, providers] # leave out for episode_subtitles, movie_subtitles, health
```

## Cleanuparr

Shows what a Cleanuparr (which removes stalled, failed and malicious downloads from the queues of
Sonarr, Radarr and the other *arr apps) did in the last 7 days: by default, the downloads it
removed, the strikes it issued and the downloads it cleaned after seeding. The window is a
rolling 7 days (168 hours before the request), not calendar days or a week from Monday, and it
is the same for every figure; the labels say "7 days". The counts cover all of Cleanuparr's
activity, whoever looks at the tile. `fields` picks up to three of:

| Name | Counts | Warning | Default | Oldest version |
| --- | --- | --- | --- | --- |
| `removed` | downloads removed from the queues of Sonarr, Radarr and the other *arr apps, for any reason, malware included | — | yes | 2.9.16 |
| `strikes` | strikes issued: a download can get several before it is removed, so this is not a number of downloads | — | yes | 2.9.16 |
| `recovered` | downloads that recovered and had their strikes reset: one for each download and kind of strike, however many strikes it cleared; not part of `strikes` | — | | 2.9.16 |
| `cleaned` | downloads removed after reaching their seeding goal; finished, not failed, so not part of `removed` | — | yes | 2.9.16 |
| `searches` | searches Cleanuparr started in the *arr apps: for missing items, upgrades and replacements | — | | 2.9.16 |
| `events` | every event Cleanuparr logged: a removal is two events, and strike resets and searches count too, so it measures activity, not downloads | — | | 2.9.16 |

No figure warns: each counts what Cleanuparr did by itself, and a high number means it was busy,
not that something is wrong. Cleanuparr's dry-run mode is not counted: a Cleanuparr that only
pretends to remove shows zeros. The widget has no figure for malware blocked or for the health of
Cleanuparr's connections, which need a sum of two counts and a filter that a recipe does not
have; `removed` includes the malware removals.

The widget is tested against the answers of Cleanuparr 2.11.3. The last column is the first
release that answers each name with this meaning: `/api/v2/stats`, the one request the widget
makes (`GET /api/v2/stats?hours=168`), appeared in 2.9.16. An older Cleanuparr leaves the tile
with no data, and the server's log names the path.

**The key.** Cleanuparr has one API key, shown in its account settings. It is the admin's: it can
do anything the API can, including changing settings and regenerating itself, and there is no
read-only key. The widget only reads the counts. Keep the key in a secret. Porch sends it in the
`X-Api-Key` header and nowhere else, never in the query. A wrong key is refused (401), and the
log says so.

**Local addresses.** Cleanuparr has a setting that skips authentication for requests from local
addresses (loopback, private and link-local ranges); it is off by default. With it on, such
requests need no key, and its API hands the key to them. Porch always sends the key, so the
setting does not affect the widget: a wrong key is refused even from a local address, and so is a
request with an `Authorization` header and no key, which Porch never sends.

**Reaching it.** The Porch server asks Cleanuparr directly, at an address its container reaches.
A forward-auth proxy in front of Cleanuparr answers the request with a login page, not the
counts, so use the address of Cleanuparr itself. If it runs under a base path, put it in `url`.

```yaml
widget:
  type: cleanuparr
  url: http://cleanuparr:11011           # or http://cleanuparr:11011/cleanuparr under a base path
  api_key: { env: CLEANUPARR_API_KEY }
  fields: [removed, strikes, recovered]   # leave out for removed, strikes, cleaned
```

## Paperless-ngx

Shows counts from a Paperless-ngx: by default, the documents, the correspondents and the tags.
`fields` picks up to three of:

| Name | Counts | Warning | Default | Oldest version |
| --- | --- | --- | --- | --- |
| `documents` | documents the token's user may see | — | yes | Paperless-ngx 1.6 |
| `inbox` | documents with an inbox tag; needs an inbox tag (below) | above 0 | | Paperless-ngx 1.6 |
| `characters` | characters of text in the documents; before 3.0, no data while the user sees no documents | — | | Paperless-ngx 1.14 |
| `tags` | tags the user may see | — | yes | Paperless-ngx 2.0 |
| `correspondents` | correspondents the user may see | — | yes | Paperless-ngx 2.0 |
| `document_types` | document types the user may see | — | | Paperless-ngx 2.0 |
| `storage_paths` | storage paths the user may see | — | | Paperless-ngx 2.0 |

Only `inbox` can warn: documents waiting in the inbox are waiting to be sorted. The other
counts describe the library, and nothing in them waits for anyone.

**The inbox needs an inbox tag.** Paperless-ngx creates none (its documentation recommends making
one), and without an inbox tag the token's user can see, it answers `null` for the inbox count.
A tile that shows `inbox` then has no data, and the server's log says `"documents_inbox" is null`.
So `inbox` is on the menu but not among the defaults, which have to work on every installation:
mark a tag as an inbox tag in Paperless-ngx, then add `inbox` to `fields`. A tile without `inbox`
is not affected.

**Whose documents it counts.** The counts are those of the token's user: their own documents,
those without an owner and those shared with them. A superuser's token counts every user's
documents, private ones included, and so does, from 3.0, the token of a user with the permission
*GlobalStatistics → View*. The tile shows those counts to everyone who can see it. Before 1.15,
Paperless-ngx counts every document, whoever asks.

**The token.** The widget sends the user's API auth token (*My Profile → API Auth Token*) as
`Authorization: Token <token>`. A Paperless-ngx token has every right of its user and no scopes,
so there is no read-only token. The least that counts everything, from 3.0: a user for Porch whose
only permission is *GlobalStatistics → View*, which counts every document and opens none; its token
is made in the Django admin (*Auth Token → Tokens*) or with `python3 manage.py drf_create_token
<user>` in the Paperless-ngx container. From 1.15 to 2.x, only a superuser's token counts
everyone's documents; another user's counts what that user may see. A wrong token is refused
(401), and the log says so.

**Reaching it.** The Porch server asks Paperless-ngx directly, at an address its container reaches
(`http://paperless:8000`), not through the forward-auth proxy, which would answer with a login
page. Paperless-ngx checks the host name, and answers `400 Bad Request` to one it does not allow:
with `PAPERLESS_ALLOWED_HOSTS` set, and from 3.5 also with `PAPERLESS_URL` alone, which allows its
own host name and `localhost`. Add the name Porch uses to `PAPERLESS_ALLOWED_HOSTS` (it adds to
the name in `PAPERLESS_URL`), or point `url` at the name in `PAPERLESS_URL`. A reverse proxy in
front that keeps the original name needs no change. Under a sub-path
(`PAPERLESS_FORCE_SCRIPT_NAME`), put it in `url`. `PAPERLESS_CSRF_TRUSTED_ORIGINS` does not matter:
the widget only reads.

The widget is tested against the answers of Paperless-ngx 3.5. The last column is the first release whose source
answers each name; before it, the widget has no data, and the server's log names the missing count.
Porch sends no API version, and the statistics answer is the same in every API version.

```yaml
widget:
  type: paperless
  url: http://paperless:8000
  api_key: { env: PAPERLESS_API_KEY }           # the user's API auth token
  fields: [documents, inbox, correspondents]     # leave out for documents, correspondents, tags
```

## SparkyFitness

Shows one person's day in SparkyFitness, as its Diary shows it: by default, what they ate, what is
left of their calorie goal, and their progress towards it. The widget is
[personal](#personal-widgets): its tile is for the person whose key it has. `fields` picks up to
three of:

| Name | Shows | Default |
| --- | --- | --- |
| `eaten` | kcal of food and supplements logged today | yes |
| `remaining` | kcal left of the day's goal; below 0 past it | yes |
| `progress` | eaten as a share of the day's budget, with a bar; above 100% past it | yes |
| `steps` | steps checked in for today | |
| `burned` | kcal burned by exercise and steps, and the BMR where it counts | |
| `net` | eaten minus burned, in kcal; below 0 when more was burned | |

No figure warns: whether being past the goal is good depends on whether the goal is a floor or a
ceiling, which the answer does not say.

**The day.** Today is the day in the person's time zone set in SparkyFitness, or UTC if they have
none: not the Porch server's. Porch sends no date, so the tile turns to the next day when
SparkyFitness does.

**What the figures mean.** They are SparkyFitness's own, read as it computes them:
- `remaining` and `progress` follow the person's goal adjustment mode (fixed, dynamic, and the
  others), which the answer does not name, so the labels stay neutral: "left" is what the Diary
  shows as left. In the dynamic mode the budget grows with activity, so the same food gives a lower
  `progress`.
- `burned` holds the BMR only where the person has SparkyFitness count it in their net calories; a
  morning with it counted and nothing eaten shows a `net` below 0.
- `steps` is today's check-in alone, never carried over from an earlier day, and is compact from
  10 000 ("12K").
- Every figure is in kcal, also for a person who shows energy in kJ: SparkyFitness answers in kcal
  only.

**Below 0.** `remaining` and `net` have an ASCII minus in front ("-400 kcal"). Down to -9999 they
are in full, and below that compact ("-12K kcal", "-12 tys. kcal"). A compact figure of three digits
("-100 tys. kcal", from -99 500 kcal) is wider than the column of the narrowest tiles in Polish and
is cut there with "…"; no day comes near it.

**The key.** Each person's tile needs that person's own API key, made in SparkyFitness's settings
(*API Key Management*) with read-only access: the figures are the key's user's, as Porch sends the
key alone, in `X-Api-Key`, with no cookie and no other header that could name another user.
Read-only keys came in 1.8; an older key can change the person's data. A wrong key is refused (401),
and the log says so.

**Reaching it.** The Porch server asks SparkyFitness at an address its container reaches: the
server (`http://sparkyfitness-server:3010`) or the front end that passes `/api` on to it, not
through the forward-auth proxy, which would answer with a login page.

The widget is tested against the answers of SparkyFitness 1.13. It needs 1.7 or later, the first
release whose figures match the Diary and whose `progress` goes past 100; read-only keys need 1.8.

```yaml
widget:
  type: sparkyfitness
  url: http://sparkyfitness-server:3010
  api_key: { env: SPARKYFITNESS_KEY_ALICE }   # alice's own key; the tile's audiences: [alice]
  fields: [eaten, remaining, steps]           # leave out for eaten, remaining, progress
```

## Certificates

A widget checks the app's certificate like a browser does. An app with a certificate from a public
authority (Let's Encrypt, for example), reached by the name on its certificate, needs nothing more.
For an app with a self-signed certificate, which is how Proxmox VE and Proxmox Backup Server
install, each widget takes one of two options:

- `ca: { file: … }` (or `{ env: … }`): a CA certificate in PEM to trust besides the system's. The
  certificate is still checked, against that CA, so the widget's `url` must use a name or address
  the certificate names. For Proxmox VE, copy `/etc/pve/pve-root-ca.pem` from the host and mount it
  into the container; the node's certificate names its host name and its addresses, not other
  DNS names that point at it. Proxmox Backup Server has no CA of its own: its certificate,
  `/etc/proxmox-backup/proxy.pem`, is given as `ca` itself, and names the host's names but not its
  address on the network ([Proxmox Backup Server](#proxmox-backup-server)).
- `skip_tls_verify: true`: the connection stays encrypted, but nothing checks who answers, so
  anyone between Porch and the app can pose as the app and read its credentials. The server logs a
  warning for each such widget.

Setting both is a config error. A `ca` that cannot be read, or holds no PEM certificate, leaves the
widget out, with a log line.

## Adding a widget

A widget is a config struct and one file, with tests against recorded answers. First choose its
kind: if every figure is a number at a fixed place in the JSON
answer to a GET request, or the count of a list there that the app does not page, the widget is a
**recipe**; anything else (a sum or a ratio, a list searched or filtered, a label from the data, a
request that depends on another's answer) is **handwritten** Go.

1. **Config.** In `internal/config/widgets.go`, add a struct with a `type` field, the app's keys
   (secrets as `Secret`) and the fields every widget has: `CA`, `SkipTLSVerify` and `Audiences`,
   tagged as in the other structs, with `doc` and `example` tags that read well in the reference.
   A widget that shows one person's own data with that person's key is
   [personal](#personal-widgets): mark it `personal` in `widgetConfigs` and leave `Audiences` out;
   the rules for its tile, and the person in its key, then apply with no more code.
   Add it to
   `widgetConfigs` (which gives `WidgetTypes`, the schema and the reference), a pointer to it in the
   `Widget` struct, and its case to `Widget.unmarshalNode` (`types.go`), `Widget.Secrets`,
   `Widget.Address`, `Widget.TLS` and `Widget.Audiences`. Run
   `make generate`, which writes the schema and the reference. Add error cases with positions to
   `config_test.go`, and the type's required keys to `widgetRequiredKeys`, which the tests
   covering every type share (TLS options, audiences, and a `url` that is only an address).

   A widget with a menu of figures (every recipe, and a handwritten widget that offers one) also
   has a `Fields WidgetFields` key: its `enum` tag lists the names, its `default` tag the up to
   three shown without it, and its `doc` tag says what each name counts and when it warns.
   Add its case to `Widget.Fields`, which returns the choice, defaults filled in, and so puts it in
   the widget's key. List the names in
   `publishedFields` (`config_test.go`). Any other key that changes what the widget fetches
   or shows (Alertmanager's `filter`, PBS's `datastore` and `max_age_hours`) joins the key through
   `Widget.KeyOptions`, as `name=value` parts. Rules for a type's own keys (credentials that go
   together, a name that goes into a path) go in `validateWidgetKeys` (`validate.go`).
2. **Fetching, for a recipe.** In `internal/widgets/<type>.go`, a `recipe` value: the header that
   carries the `api_key`, and for each name on the menu a `recipeField` with the request's path (a
   constant, which may hold a fixed query), the keys from the answer down to the number, the label
   key, the unit, the threshold (`moreThan(0)`, or none) and, for a share of a whole, `bar: true`.
   A figure that is the length of a list
   sets `count: true` and its keys lead to the list (none, when the answer is the list): only for a
   list the app does not page, as every item counts. Add it to `recipes` in
   `recipe_test.go`, which checks it against its config and the locale files, and its case to
   `New` (`widgets.go`), returning a `recipeWidget`. What the engine can read, and what it never
   will, is in [`decisions/widgets.md`](development/decisions/widgets.md); a recipe that needs a reading the
   engine does not have yet adds it there, within those limits, with rows in `recipe_test.go`.

3. **Fetching, for a handwritten widget.** In `internal/widgets/<type>.go`, implement `Widget`:
   `Fetch` returns up to three `Field`s (label key, value, unit, whether it shows a bar, whether it
   is past the threshold) and `Placeholder` returns them without values: the page's placeholder
   before the first fetch. A label may hold `{n}`, which the server fills in with the field's
   `LabelArg` (AdGuard's period: "queries, {n} h"); the page's placeholder then shows the last
   known label, so prefer labels that do not depend on the data. A figure that is an age is
   computed when the answer is formatted, from the instant the app reports, never stored as a
   duration at fetch time, and a negative age (clock skew) shows as 0. Ask the app only through
   `getJSON` (`request.go`), with the path as a constant (or holding a name the config checked, as
   PBS's datastore) and the credentials as a header, never in the path or the query; a query
   (Alertmanager's `filter` from the config, PBS's 24 hours worked out at fetch time) goes through
   `getJSONQuery`, which keeps it out of errors, and an API asked with POST (Backrest's Connect
   RPC) through `postJSON`, with the body a constant. An app whose own login may be off takes
   `optionalLogin`: basic auth with a username and password, no header without them. Decode into
   pointer fields, so a missing field is an error rather than a zero shown as true. Add the case to
   `New` (`widgets.go`). A menu is a map by name in the widget's file, the widget shows the chosen
   names in their order, and its row in `handwrittenMenus` (`recipe_test.go`) checks it against
   its config and the locale files.

   Either way, units are `Count`, `Percent`, `Ms`, `Age` (an instant, set in `At`, shown as how
   long ago it was), `Bytes` (a size, in steps of 1024) and `Kcal` (energy, formatted as a count
   with its symbol after it), and every figure must fit a column of
   the page: a widget that brings a longer figure (a new unit, a count with a large total) adds it
   to the longest figures in `web/e2e/widgets.spec.ts`, whose test checks them at every width.
4. **Recorded answers.** Record real responses of the app (read-only), and anonymise them before
   committing: no deployment's names, hosts, users or clients
   ([examples](development/decisions/examples.md)).
   Keep only what the widget reads if the rest names things, or write the answers by hand with
   made-up values in the full shape of a real one, as Jellyfin's are, where a recording is mostly
   names (users, devices, titles). Put them in
   `internal/widgets/testdata/<type>/` and test `Fetch` against them with `httptest`, plus the
   app's own errors: a wrong key, a missing permission, an answer without the fields. A recipe's
   test also needs an answer where every figure is 0 and one where every threshold is passed,
   made by hand from the recording. What every request shares (a status other than 200, a
   redirect, an answer too large or not JSON, a timeout) is tested once, in `request_test.go`;
   what every recipe shares (also a figure missing, `null` or not a number), in `recipe_test.go`.
5. **Words.** Add the labels (and a handwritten threshold's words for screen readers) to every
   locale file in `internal/i18n/locales/`: short nouns, read as column headers. Figures past their threshold
   (a recipe's, or a handwritten count's) share the words `widget.needs_attention`. In a label
   with `{n}`, a no-break space (U+00A0) joins the number to its unit ("{n} h"), so they never
   break apart onto two lines; every translation keeps it.
6. **Docs.** The type's key table is generated; a section here covers the rest: what it shows, its
   threshold, and how to create its credentials with the least permissions. For a menu, a table of
   its names: what each counts, when it warns, whether it is a default, and the oldest app
   version that answers it.
7. **The sample.** So that `make dev` shows the widget, add routes for it to `tools/fakeapps`
   (`apps.go`), answering from the recorded responses, with cases in `apps_test.go`, and a tile
   with the widget to `examples/porch.yaml`, pointing at them. The tile's logo is copied unchanged
   from dashboard-icons, with a row in `examples/icons/NOTICE.md` that records the commit the file
   came from; the other logos keep theirs ([examples](development/decisions/examples.md)).

The server formats the numbers for the viewer's locale and the client puts them in place; a new
widget needs no client code. Counts are compact from 10 000, with at most three digits ("284K",
"1.2M"), sizes too ("273 MiB", "1.0 GiB"), and the scale is shown small, as a unit is; a count
below 0 has an ASCII minus in front ("-400", "-12K"); every figure
keeps within the width the page gives a column, which an end-to-end test checks at every width.

A menu's names are public from the release that first offers them: configs name them, so a name is
never removed or renamed without an alias that keeps the old name working, with a warning in the
log, for at least one release. `TestPublishedFieldNamesStayInTheirMenus` fails when a name
disappears from a menu. A change of a menu's defaults changes what tiles without `fields` show, so
the release notes say it.
