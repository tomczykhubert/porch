# Widget apps

## Problem

Each app's API has its own quirks: counts it leaves out, credentials with too much power, flags
that miscount, endpoints that hold secrets. These choices were made one app at a time, and each one
is easy to propose again. The general rules are in [widgets](widgets.md). What each widget shows,
why, and how to set it up, is in [`docs/widgets/`](../../widgets/README.md).

## Sonarr, Radarr and Bazarr

Rejected:

- Counting only warnings and errors in health: it needs a filter, which a recipe must not have. A
  handwritten widget is the right home if notices should ever be left out.
- No warning at all for Bazarr: it would hide a root folder Bazarr can't reach.

## Paperless-ngx

Rejected:

- A `token` key in place of `api_key`: the engine would need a secret name per recipe, or the log
  would name a key the config doesn't have.

## Cleanuparr

Rejected:

- A window in the config: the config would shape the path, which needs a handwritten widget.
- `events` as a default: it counts a removal twice.
- The jobs' counts: a malware check that runs every few seconds dominates them.
- Figures for malware blocked and for the health of its connections: the first is a sum of two
  counts and the second a filter, which a recipe must not have. `removed` already includes the
  malware removals.

## qBittorrent

Rejected:

- No key, from an address on qBittorrent's whitelist: every request starts a WebUI session, and
  from 5.3, at qBittorrent's limit, the oldest are logged out, a browser's included.
- The WebUI's user name and password: a login is a POST with a session to keep, and failed logins
  ban Porch's address. Basic auth, from 5.2, starts a session per request too.
- Telling a version before 5.2 by its session cookie, to fail: a recipe reads only the JSON, and
  the docs name the version.
- Counting unfinished torrents from every torrent (`amount_left > 0`, or `sync/maindata`): a
  filter, which a recipe must not have, over a list that can pass 1 MiB.
- A warning for `connection_status`: `firewalled` is normal behind a VPN.

## Aurral

- **The queue's total and the review count come from one `GET /api/requests/page`.** Its `status`
  narrows only `matching`, so `total` stays the whole queue. Aurral ignores a status it doesn't
  know, and then `matching` equals `total`: `review` would warn on every queued download. A test
  pins the status. The queue's own filter list leaves out filters at 0, so it can't be read by `id`.
- **Reading the queue writes to Aurral's own list of downloads**, the same correction its Activity
  page makes when someone opens it. Porch never sends `refresh`.
- **The docs recommend a user with every permission off.** Neither key is read-only. That user
  sees the queue without other users' flows, and the docs name the admin key for those.

Rejected:

- The user's own key: it also signs in their Subsonic players, which replacing it breaks.
- `/api/requests`: the whole list of requests, hundreds of KB, for the same counts.
- `/api/library/artists`: it counts artists with no files.
- A count of failed downloads: it is a 30-day history, capped at 300 entries, that fixing nothing
  lowers.
- A paused queue, as a label or a warning: only an administrator pauses it, on purpose, and Aurral
  shows a banner.
- The health flags, album `recovery` and the releases: they need a list searched or IDs from
  another answer, which a recipe can't do.
- `/api/playlists/jobs?status=blocked` for review: its `accessPlaylists` permission also approves
  and cancels downloads.

## Alertmanager

- **Counted from one `GET /api/v2/alerts`, with no API flag.**
- **The filter is Alertmanager's own matcher syntax, checked at load.** A mistake becomes a config
  error with a position instead of a refused request, whose body the log never quotes.

Rejected:

- A request per figure with the API's flags: more requests, and wrong for new alerts, as 0.35
  ignores `unprocessed`.
- Importing Alertmanager's parser: a dependency tree for one check.
- Reading the value with `strconv.Unquote`: it takes escapes that the classic parser reads
  differently.
- A free `headers` map: a secret in a place the config doesn't treat as one.

## Proxmox VE

Rejected:

- Per-node figures: the three figures describe the cluster as a whole, and a node that is down
  already shows as its guests not running.

## Proxmox Backup Server

- **`max_age_hours` is the one threshold in the config.** PBS doesn't know when backups are due.
  The default covers a daily backup plus its run and a sync.

Rejected:

- A fixed limit: 24 h warns every day while the next backup or sync runs, and 26 h is wrong for a
  weekly schedule.
- Reading PBS's job schedules: they cover prune, sync and verify, not when a client sends backups.
- Walking every namespace, or a `namespace` key: requests that grow with the namespaces, for a
  layout few use.
- PBS's `total`: it is a paging hint, not a count.

## Backrest

- **`GetConfig` is never asked.** It holds paths, repository addresses and hooks
  (`TestBackrestAsksOnceWithPOST`).

Rejected:

- The repositories' summaries: a repository is overdue only once its slowest plan is, and from
  1.15 it counts snapshots made outside Backrest's log.
- `nextBackupTimeMs`: a failed backup moves it forward, so a plan never looks late while every
  backup fails, and a plan without a schedule has none.
- Working without the overdue mark before 1.14: a tile that reassures while a plan is late.
- A warning on any failure in 30 days: it stays on for a month after one bad night.
- Calling `Login` and keeping the JWT: a second request and state, to save a password check every
  30 seconds.

## Jellyfin

Rejected:

- `activeWithinSeconds`: it filters by the client's last activity, not by playback.
- Asking the version so the 12.0-only counts can be offered: a request on every refresh, for one
  rule.
- `X-Emby-Token`, `X-Emby-Authorization`, `X-MediaBrowser-Token` and the `Emby` scheme: Jellyfin
  refuses them by default from 12.0.

## AdGuard Home

Rejected:

- Counting the points of the stats series: 36 hours would read as "1 days".
- Guessing a default period for the placeholder: the guess may be wrong.

## SparkyFitness

Rejected:

- A date worked out by Porch (`?date=`): the server's day is not the person's, and a date the app
  can't read answers 500.

## Sure

- **No personal budget:** a key also sees budgets others share with its user, and the API can't
  tell which personal budget is the user's own.

Rejected:

- "Spent/budget" as one figure: with a currency it doesn't fit a figure column, and a wider
  column would cost every widget.
- `/cash_flow` while the month has no budget: it counts differently from Budgets.
- A `budget_owner` key matched to `owner.name`: members can rename themselves.
- Refusing a `read_write` key by asking `/usage`: a request on every fetch, and no other widget
  checks its key's scope.
