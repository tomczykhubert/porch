# Proxmox Backup Server

Shows one datastore of a Proxmox Backup Server: by default, the machines whose backup is overdue,
how long ago the newest backup was, and the failed tasks of the last 24 hours. For several
datastores, add a tile for each.

## Credentials

The widget needs an API token with the Audit role on `/`, which reads statuses, lists backups
(never their contents) and changes nothing. On the PBS host, create a user for Porch and a token,
each with the role:

```sh
proxmox-backup-manager user create porch@pbs
proxmox-backup-manager acl update / Audit --auth-id porch@pbs
proxmox-backup-manager user generate-token porch@pbs dash
proxmox-backup-manager acl update / Audit --auth-id 'porch@pbs!dash'
```

`generate-token` prints the token's secret (`value`) once. The token ID is `porch@pbs!dash`. A
token's rights are those both it and its user hold, so the user needs the role too. With the role
on less than `/`, the figures cover only what the token may see: its own backups and tasks.

### The certificate

PBS installs with a self-signed certificate, `/etc/proxmox-backup/proxy.pem`. It has no CA of its
own: copy that file (never `proxy.key` beside it) into Porch's container and give it as `ca`
([Certificates](README.md#certificates)). It names the host's names, `localhost` and the loopback
addresses, not the address the host has on your network (`proxmox-backup-manager cert info` lists
its names). So `url` uses a name the certificate holds, on port 8007, and Porch's container must
resolve that name: in Compose with `extra_hosts: ["pbs.example.com:192.0.2.10"]`, in Kubernetes
with `hostAliases`. Copy the file again after the certificate is renewed or the host renamed. A
certificate from a public authority (ACME) needs no `ca`.

## Keys

<!-- begin generated keys: pbs; `make generate` writes this table from internal/config; edit the doc and example tags there -->
| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `type` | `pbs` | **required** | Selects this widget. |
| `url` | [URL](../configuration.md#addresses) | **required** | Proxmox Backup Server's address as the Porch server reaches it, by a name its certificate holds. Example: `https://pbs.example.com:8007` |
| `token_id` | [secret](../configuration.md#secrets) | **required** | An API token's ID (user@realm!name) with the Audit role on /. Example: `{ env: PBS_TOKEN_ID }` |
| `token_secret` | [secret](../configuration.md#secrets) | **required** | The API token's secret. Example: `{ file: /run/secrets/pbs_token }` |
| `datastore` | string | **required** | The datastore whose backups and usage the tile shows, by its name in PBS. Only its root namespace is read. Example: `local` |
| `max_age_hours` | integer | `26` | A machine whose newest backup is older than this many hours is overdue; from 1 to 8760 (a year). 26 suits a daily backup, with time for the run and a sync after it. |
| `fields` | list of any of `overdue`, `last_backup`, `usage`, `failed` | `[overdue, last_backup, failed]` | Up to three figures, shown in this order: overdue (machines whose newest backup is older than max_age_hours; a warning above 0), last_backup (how long ago the newest backup was; a warning past max_age_hours), usage (the share of the datastore's disk in use; a warning at 90% or more; not for a datastore on S3; PBS 4.1.6 or later) and failed (backup, verify, sync, prune and garbage collection tasks of the whole server that started in the last 24 hours and failed; a warning above 0). |
| `ca` | [secret](../configuration.md#secrets) | — | A CA certificate (PEM) to trust besides the system's: for PBS's own self-signed certificate, its /etc/proxmox-backup/proxy.pem. Example: `{ file: /run/secrets/pbs-proxy.pem }` |
| `skip_tls_verify` | boolean | `false` | Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set. |
| `audiences` | [audiences](../configuration.md#audiences) | — | Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile. Example: `[admin]` |

<!-- end generated keys: pbs -->

## Example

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

## Notes

- The widget is tested against the answers of PBS 4.2.
- PBS does not know when backups are due: the schedules live in Proxmox VE, or in whatever sends
  the backups. So `max_age_hours` says how old a machine's newest backup may be. For a weekly
  backup, use something like 170.
- A machine is a backup group: a virtual machine, a container or a host. One removed from Proxmox
  VE keeps its group in PBS, so it stays overdue until its group is removed in PBS.
- A datastore with no backups in its root namespace leaves the tile with no data.
- `failed` counts a task that ended with anything but OK or warnings, "unknown" included, on every
  datastore and for every user. A task still running is not counted, nor are the server's other
  tasks, such as a restore's reader (which fails whenever a client goes away), tape jobs and
  updates. More than 500 unsuccessful tasks in 24 hours, warnings and readers included, leave the
  tile with no data rather than a count too low.
- On an S3 datastore PBS's used and total describe its local cache, not the bucket, so a tile
  showing `usage` has no data. It has none either for a datastore that is not mounted, not
  readable by PBS or not auditable by the token, and the log says which; or on a server with a few
  dozen datastores, whose usage answer passes 1 MiB.
