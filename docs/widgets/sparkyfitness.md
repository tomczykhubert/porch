# SparkyFitness

Shows one person's day in SparkyFitness, as its Diary shows it: by default, what they ate, what is
left of their calorie goal, and their progress towards it. The widget is
[personal](README.md#personal-widgets): its tile is for the person whose key it has.

## Credentials

Each person's tile needs that person's own API key, made in SparkyFitness's settings (*API Key
Management*) with read-only access. Read-only keys came in 1.8; an older key can change the
person's data.

## Keys

<!-- begin generated keys: sparkyfitness; `make generate` writes this table from internal/config; edit the doc and example tags there -->
| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `type` | `sparkyfitness` | **required** | Selects this widget. |
| `url` | [URL](../configuration.md#addresses) | **required** | SparkyFitness's address as the Porch server reaches it: its server, or the front end that passes /api on to it. Example: `http://sparkyfitness-server:3010` |
| `api_key` | [secret](../configuration.md#secrets) | **required** | An API key of the person the tile is for: the figures are that user's own. From SparkyFitness 1.8, make it read-only. Each person's tile needs a key of their own. Example: `{ env: SPARKYFITNESS_KEY_ALICE }` |
| `fields` | list of any of `eaten`, `remaining`, `progress`, `steps`, `burned`, `net` | `[eaten, remaining, progress]` | Up to three figures, shown in this order, all of today in the person's SparkyFitness time zone, every energy figure in kcal: eaten (food logged), remaining (what is left of the day's goal, as SparkyFitness's Diary shows it; below 0 past the goal), progress (eaten as a share of the day's budget, with a bar; above 100% past it), steps (the steps checked in today), burned (exercise and steps, and the BMR where SparkyFitness counts it) and net (eaten minus burned; below 0 when more was burned). |
| `ca` | [secret](../configuration.md#secrets) | — | A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate. Example: `{ file: /run/secrets/ca.pem }` |
| `skip_tls_verify` | boolean | `false` | Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set. |

<!-- end generated keys: sparkyfitness -->

## Example

```yaml
widget:
  type: sparkyfitness
  url: http://sparkyfitness-server:3010
  api_key: { env: SPARKYFITNESS_KEY_ALICE }   # alice's own key; the tile's audiences: [alice]
  fields: [eaten, remaining, steps]           # leave out for eaten, remaining, progress
```

## Notes

- The widget needs SparkyFitness 1.7 or later, and is tested against the answers of SparkyFitness 1.13.
- Today is the day in the person's time zone set in SparkyFitness, or UTC if they have none, not
  the Porch server's.
- `remaining` and `progress` follow the person's goal adjustment mode. In the dynamic mode the
  budget grows with activity, so the same food gives a lower `progress`.
- `burned` holds the BMR only where the person has SparkyFitness count it in their net calories; a
  morning with it counted and nothing eaten shows a `net` below 0.
- `steps` is today's check-in alone, never carried over from an earlier day.
- Every energy figure is in kcal, also for a person who shows energy in kJ.
- No figure shows as a warning: whether being past the goal is good depends on whether the goal is
  a floor or a ceiling.
