# Proxmox VE

Shows how many guests are running out of all of them (virtual machines and containers together;
templates are not counted), and the CPU and memory in use. In a cluster the figures cover all
online nodes together.

## Credentials

The widget needs an API token that may read the cluster's resources: the `PVEAuditor` role on `/`
is enough. On the Proxmox host, create a user for Porch and a token with privilege separation, so
the token holds only the role given to it:

```sh
pveum user add porch@pve
pveum acl modify / --users porch@pve --roles PVEAuditor
pveum user token add porch@pve dash --privsep 1
pveum acl modify / --tokens 'porch@pve!dash' --roles PVEAuditor
```

`token add` prints the token's secret once. The token ID is `porch@pve!dash`. A token's rights are
those both it and its user hold, so the user needs the role too.

### The certificate

Proxmox VE installs with a self-signed certificate. Copy `/etc/pve/pve-root-ca.pem` from the host,
mount it into Porch's container and give it as `ca` ([Certificates](README.md#certificates)). The
node's certificate names its host name and its addresses, not other DNS names that point at it, so
`url` uses one of those.

## Keys

<!-- begin generated keys: proxmox; `make generate` writes this table from internal/config; edit the doc and example tags there -->
| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `type` | `proxmox` | **required** | Selects this widget. |
| `url` | [URL](../configuration.md#addresses) | **required** | Proxmox's address as the Porch server reaches it. Example: `https://pve.example.com:8006` |
| `token_id` | [secret](../configuration.md#secrets) | **required** | An API token's ID (user@realm!name) with the PVEAuditor role on /. Example: `{ env: PROXMOX_TOKEN_ID }` |
| `token_secret` | [secret](../configuration.md#secrets) | **required** | The API token's secret. Example: `{ file: /run/secrets/proxmox_token }` |
| `ca` | [secret](../configuration.md#secrets) | — | A CA certificate (PEM) to trust besides the system's: for a self-signed Proxmox, its /etc/pve/pve-root-ca.pem. Example: `{ file: /run/secrets/pve-root-ca.pem }` |
| `skip_tls_verify` | boolean | `false` | Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set. |
| `audiences` | [audiences](../configuration.md#audiences) | — | Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile. Example: `[admin]` |

<!-- end generated keys: proxmox -->

## Example

```yaml
widget:
  type: proxmox
  url: https://pve.example.com:8006
  token_id: { env: PROXMOX_TOKEN_ID }
  token_secret: { file: /run/secrets/proxmox_token }
  ca: { file: /run/secrets/pve-root-ca.pem }   # for a self-signed Proxmox
```

## Notes

- The widget is tested with Proxmox VE 9.3.
- No figure shows as a warning.
- A node that is down shows only as its guests not running.
