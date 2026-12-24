# Sure

Shows one person's money in Sure: by default, what was spent this month in the household budget,
with a bar of its share of the budget, the month's income, and net worth. The widget is
[personal](README.md#personal-widgets): its tile is for the person whose key it has. Even in the
household budget, Sure counts only the accounts that person sees and counts in their finances, so
two members' tiles can show different figures.

## Credentials

Each person's tile needs that person's own API key, made in Sure under *Settings → API Key* with
the read permission (`read`). A read-write key works too, but it can change the person's data.

## Keys

<!-- begin generated keys: sure; `make generate` writes this table from internal/config; edit the doc and example tags there -->
| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `type` | `sure` | **required** | Selects this widget. |
| `url` | [URL](../configuration.md#addresses) | **required** | Sure's address as the Porch server reaches it; when Sure sets ALLOWED_HOSTS, a host on that list. Example: `http://sure:3000` |
| `api_key` | [secret](../configuration.md#secrets) | **required** | An API key with the read scope, made by the person the tile is for (Settings → API Key): the figures are what that user sees. Each person's tile needs a key of their own. Example: `{ env: SURE_KEY_ALICE }` |
| `fields` | list of any of `spent`, `income`, `net_worth`, `left`, `budget`, `assets`, `liabilities` | `[spent, income, net_worth]` | Up to three figures, shown in this order, in the person's view of the family's money: spent (this month's spending in the household budget, with a bar of its share of the budget; a warning over budget), income (this month's income in the household budget), net_worth (as Sure's dashboard shows it), left (what is left of the budget; a warning below 0), budget (the month's budgeted spending), assets and liabilities (the balance sheet's totals). A month's budget exists once someone opens Budgets in Sure that month; left and budget also need its amount set. Sure 2026.11.30 or later. |
| `ca` | [secret](../configuration.md#secrets) | — | A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate. Example: `{ file: /run/secrets/ca.pem }` |
| `skip_tls_verify` | boolean | `false` | Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set. |

<!-- end generated keys: sure -->

## Example

```yaml
widget:
  type: sure
  url: http://sure:3000
  api_key: { env: SURE_KEY_ALICE }   # alice's own key; the tile's audiences: [alice]
  fields: [spent, left, net_worth]   # leave out for spent, income, net_worth
```

## Notes

- The widget needs Sure 2026.11.30 or later, and is tested against the answers of Sure 2026.12.9.
- This month is Sure's: in the family's time zone, from the family's month start.
- Sure makes a month's budget only when someone opens Budgets in that month. Until then, and when
  the family has turned the household budget off, the budget's figures have no data, and Porch's
  log says why.
- Only the household budget counts. A person's own budget, and those others share with them, are
  left out.
- Until the month's amount is set, `spent` has an empty bar and never warns, and `left` and
  `budget` have no data: Sure counts what is left from an amount of 0.
- Amounts are in whole units, compact from 10 000 ("52 tys. zł"). The currency shows as its symbol
  for zł, €, $, £, ¥ and kr; any other currency shows the number alone.
- `net_worth`, `assets` and `liabilities` are the balance sheet in the family's currency, as Sure's
  dashboard shows it. Net worth below 0 shows with a minus.
- With `ALLOWED_HOSTS` set, Sure refuses (403) a host not on that list: give `url` a host on it.
- A Sure that is not self-hosted allows 100 requests an hour per key. Porch makes up to three per
  fetch, and fetches while someone looks, so a page left open reaches the limit, and the tile has
  no data until the hour ends. A self-hosted Sure has no limit.
