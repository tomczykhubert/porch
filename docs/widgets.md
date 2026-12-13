# Widgets

A widget puts live figures on a tile: what an app holds and what it uses (for Immich: photos,
videos, how full its disk is). The Porch server fetches them, with credentials that never leave
it, and the page asks for them as it opens and shows them a moment later, then refreshes them.
Whether the app answers at all is the tile status's job, not the widget's.

Why it works this way, and what was rejected, is in [`design.md` §7](design.md#7-widgets).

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

- The figures and any threshold are fixed per widget; the config holds only where the app is and
  its credentials.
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

## Immich

Shows photos, videos and how full the library's disk is; the disk turns amber at 90%.

The key must belong to an **admin** account (Immich serves the statistics to admins only) and hold
two permissions: `server.statistics` and `server.storage`. In Immich: *Account settings → API keys
→ New API key*, choose those two permissions, and give the key to Porch as a secret.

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

## Certificates

A widget checks the app's certificate like a browser does. An app with a certificate from a public
authority (Let's Encrypt, for example), reached by the name on its certificate, needs nothing more.
For an app with a self-signed certificate, which is how Proxmox installs, each widget takes one of
two options:

- `ca: { file: … }` (or `{ env: … }`): a CA certificate in PEM to trust besides the system's. The
  certificate is still checked, against that CA, so the widget's `url` must use a name or address
  the certificate names. For Proxmox, copy `/etc/pve/pve-root-ca.pem` from the host and mount it
  into the container; the node's certificate names its host name and its addresses, not other
  DNS names that point at it.
- `skip_tls_verify: true`: the connection stays encrypted, but nothing checks who answers, so
  anyone between Porch and the app can pose as the app and read its credentials. The server logs a
  warning for each such widget.

Setting both is a config error. A `ca` that cannot be read, or holds no PEM certificate, leaves the
widget out, with a log line.

## Adding a widget

A widget is a config struct and one file, with tests against recorded answers.

1. **Config.** In `internal/config/widgets.go`, add a struct with a `type` field, the app's keys
   (secrets as `Secret`) and the two TLS fields every widget has, `CA` and `SkipTLSVerify`, tagged
   as in the other structs, with `doc` and `example` tags that read well in the reference. Add it to
   `widgetConfigs` (which gives `WidgetTypes`, the schema and the reference), and its case to
   `Widget.unmarshalNode` (`types.go`), `Widget.Secrets`, `Widget.Address` and `Widget.TLS`. Run
   `make generate`, which writes the schema and the reference. Add error cases with positions to
   `config_test.go`, and the type's required keys to `widgetRequiredKeys`, which the tests
   covering every type share (TLS options, and a `url` that is only an address).
2. **Fetching.** In `internal/widgets/<type>.go`, implement `Widget`: `Fetch` returns up to three
   `Field`s (label key, value, unit, whether it shows a bar, whether it is past the threshold) and
   `Placeholder` returns them without values: the page's placeholder before the first fetch.
   Units are `Count`, `Percent` and `Ms`. Every figure must fit a column of the page: a widget
   that brings a longer figure (a new unit, a count with a large total) adds it to the longest
   figures in `web/e2e/widgets.spec.ts`, whose test checks them at every width. A label may hold
   `{n}`, which the server fills in with the field's `LabelArg` (AdGuard's period:
   "queries, {n} h"); the page's placeholder then shows the last known label, so prefer labels that
   do not depend on the data. A figure that is an age
   is computed when the answer is formatted, from the instant the app reports, never stored as a
   duration at fetch time, and a negative age (clock skew) shows as 0. Ask the app only through
   `getJSON` (`request.go`), with the path as a constant and the credentials as a header, never in
   the path or the query. Decode into pointer fields, so a
   missing field is an error rather than a zero shown as true. Add the case to `New`
   (`widgets.go`).
3. **Recorded answers.** Record real responses of the app (read-only), and anonymise them before
   committing: no deployment's names, hosts, users or clients
   ([design §4.11](design.md#411-neutral-examples)).
   Keep only what the widget reads if the rest names things. Put them in
   `internal/widgets/testdata/<type>/` and test `Fetch` against them with `httptest`, plus the
   app's own errors: a wrong key, a missing permission, an answer without the fields. What every
   request shares (a status other than 200, a redirect, an answer too large or not JSON, a
   timeout) is tested once, in `request_test.go`.
4. **Words.** Add the labels (and the threshold's words for screen readers) to every locale file
   in `internal/i18n/locales/`: short nouns, read as column headers. In a label
   with `{n}`, a no-break space (U+00A0) joins the number to its unit ("{n} h"), so they never
   break apart onto two lines; every translation keeps it.
5. **Docs.** The type's key table is generated; a section here covers the rest: what it shows, its
   threshold, and how to create its credentials with the least permissions.
6. **The sample.** So that `make dev` shows the widget, add routes for it to `tools/fakeapps`
   (`apps.go`), answering from the recorded responses, with cases in `apps_test.go`, and a tile
   with the widget to `examples/porch.yaml`, pointing at them. The tile's logo is copied unchanged
   from dashboard-icons, with a row in `examples/icons/NOTICE.md` that records the commit the file
   came from; the other logos keep theirs ([design §4.11](design.md#411-neutral-examples)).

The server formats the numbers for the viewer's locale and the client puts them in place; a new
widget needs no client code. Counts are compact from 10 000, with at most three digits ("284K",
"1.2M"), and the scale is shown small, as a unit is; every figure keeps within the width the page
gives a column, which an end-to-end test checks at every width.
