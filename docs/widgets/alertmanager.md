# Alertmanager

Shows how many of an Alertmanager's alerts are firing: by default the active alerts and the
silenced ones. It reads Alertmanager directly, or through Grafana's proxy for an Alertmanager data
source.

## Credentials

**Directly.** Alertmanager asks for no credentials by default. With basic auth in its
`--web.config.file`, set `username` and `password`. Its API has no read-only mode: whoever reaches
it can also create and delete silences.

**Through Grafana.** Grafana passes the request to an Alertmanager data source at
`/api/alertmanager/<UID>`, where the UID is the last part of the data source's address in
*Connections → Data sources*. Create a service account with the role **Viewer** and a token for it
with an expiry date, and give it as `token`. The token works whether Grafana's own login is a
password or an SSO proxy. Grafana OSS has no narrower role than Viewer. Grafana's built-in
Alertmanager is not tested.

## Keys

<!-- begin generated keys: alertmanager; `make generate` writes this table from internal/config; edit the doc and example tags there -->
| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `type` | `alertmanager` | **required** | Selects this widget. |
| `url` | [URL](../configuration.md#addresses) | **required** | Alertmanager's address as the Porch server reaches it, with any --web.route-prefix path; or, through Grafana, http://grafana:3000/api/alertmanager/ followed by the Alertmanager data source's UID. Example: `http://alertmanager:9093` |
| `token` | [secret](../configuration.md#secrets) | — | Through Grafana: a service account's token (role Viewer), sent as a bearer token. A Viewer token can also read every dashboard and query every data source. Not with username and password. Example: `{ env: GRAFANA_TOKEN }` |
| `username` | [secret](../configuration.md#secrets) | — | A user of Alertmanager's own basic auth (--web.config.file). Set together with password; not with token. Example: `{ env: ALERTMANAGER_USER }` |
| `password` | [secret](../configuration.md#secrets) | — | That user's password. Set together with username. Example: `{ file: /run/secrets/alertmanager_password }` |
| `filter` | list of strings | — | Matchers in Alertmanager's syntax, one per item: a label name, one of = != =~ !~ and a value in double quotes, in which a backslash escapes only a backslash, a double quote or n (a line break); a regex's backslash is written twice. An alert counts when it matches them all. Default: every alert. Example: `['severity!="none"']` |
| `fields` | list of any of `active`, `silenced`, `inhibited` | `[active, silenced]` | Up to three figures, shown in this order: active (alerts firing, neither silenced nor inhibited, new ones not yet processed included; a warning above 0), silenced (alerts a silence matches) and inhibited (alerts another firing alert inhibits). An alert both silenced and inhibited counts in both. |
| `ca` | [secret](../configuration.md#secrets) | — | A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate. Example: `{ file: /run/secrets/ca.pem }` |
| `skip_tls_verify` | boolean | `false` | Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set. |
| `audiences` | [audiences](../configuration.md#audiences) | — | Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile. Example: `[admin]` |

<!-- end generated keys: alertmanager -->

## Example

Directly:

```yaml
widget:
  type: alertmanager
  url: http://alertmanager:9093
  filter:
    - 'severity!="none"'
  fields: [active, silenced, inhibited]  # leave out for active, silenced
```

Through Grafana:

```yaml
widget:
  type: alertmanager
  url: http://grafana:3000/api/alertmanager/prometheus-am  # the data source's UID at the end
  token: { file: /run/secrets/grafana_token }
  filter:
    - 'severity!="none"'
```

## Notes

- The widget is for Alertmanager 0.17 or later, and is tested against the answers of Alertmanager
  0.35, directly and through Grafana 13.4.
- Write `filter` as a block list with each item in single quotes, as above, so YAML leaves the
  double quotes alone; a flow list (`[...]`) splits an item at a comma inside its value. A regex
  matches the whole value, as in Alertmanager: `alertname=~"Disk.*|Ssd.*"`. Its backslash is
  written twice, as in `instance=~"host\\d+"`.
- Many setups have an alert that always fires, a dead man's switch (`Watchdog`, often with
  `severity: none`). Without a filter it keeps a warning on the tile all the time; leave it out
  with `severity!="none"`, or by name with `alertname!~"Watchdog"`.
- A resolved alert is not counted. An alert muted by a time interval (`mute_time_intervals`) is
  still active for Alertmanager, so it counts as active.
- More than about a thousand alerts pass 1 MiB and leave the tile with no data; a `filter` narrows
  the answer.
- The widget only reads the alerts, and never asks for Alertmanager's status, which holds the
  whole configuration, receivers' webhook addresses and tokens included.
