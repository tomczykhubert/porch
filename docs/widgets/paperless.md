# Paperless-ngx

Shows counts from a Paperless-ngx: by default, the documents, the correspondents and the tags.

## Credentials

The widget uses a user's API auth token (*My Profile → API Auth Token*), given as `api_key`. A
token has every right of its user and no scopes, so there is no read-only token, and the counts
are those of its user: their own documents, those without an owner and those shared with them.

- From 3.0, the least that counts everything is a user for Porch whose only permission is
  *GlobalStatistics → View*, which counts every document and opens none. Make its token in the
  Django admin (*Auth Token → Tokens*) or with `python3 manage.py drf_create_token <user>` in the
  Paperless-ngx container.
- From 1.15 to 2.x, only a superuser's token counts everyone's documents.
- Before 1.15, Paperless-ngx counts every document, whoever asks.

A token that counts everyone's documents shows those counts to everyone who can see the tile.

Paperless-ngx checks the host name, and answers `400 Bad Request` to one it does not allow: with
`PAPERLESS_ALLOWED_HOSTS` set, and from 3.5 also with `PAPERLESS_URL` alone, which allows its own
host name and `localhost`. Add the name Porch uses to `PAPERLESS_ALLOWED_HOSTS` (it adds to the
name in `PAPERLESS_URL`), or point `url` at the name in `PAPERLESS_URL`. Under a sub-path
(`PAPERLESS_FORCE_SCRIPT_NAME`), put it in `url`.

## Keys

<!-- begin generated keys: paperless; `make generate` writes this table from internal/config; edit the doc and example tags there -->
| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `type` | `paperless` | **required** | Selects this widget. |
| `url` | [URL](../configuration.md#addresses) | **required** | Paperless-ngx's address as the Porch server reaches it, by a host name Paperless-ngx accepts (PAPERLESS_URL, PAPERLESS_ALLOWED_HOSTS). Example: `http://paperless:8000` |
| `api_key` | [secret](../configuration.md#secrets) | **required** | The API auth token of the Paperless-ngx user Porch counts as (My Profile → API Auth Token); it has all of that user's rights, and the counts cover what that user may see. Example: `{ env: PAPERLESS_API_KEY }` |
| `fields` | list of any of `documents`, `inbox`, `characters`, `tags`, `correspondents`, `document_types`, `storage_paths` | `[documents, correspondents, tags]` | Up to three figures, shown in this order: documents (documents the user may see), inbox (documents with an inbox tag; a warning above 0; needs an inbox tag the user can see, as Paperless-ngx creates none, and without one the widget has no data), characters (characters of text in the documents; Paperless-ngx 1.14 or later, where before 3.0 there is no data while the user sees no documents), tags, correspondents and document_types (how many the user may see; Paperless-ngx 2.0 or later) and storage_paths (the same; Paperless-ngx 2.0 or later). |
| `ca` | [secret](../configuration.md#secrets) | — | A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate. Example: `{ file: /run/secrets/ca.pem }` |
| `skip_tls_verify` | boolean | `false` | Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set. |
| `audiences` | [audiences](../configuration.md#audiences) | — | Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile. Example: `[admin]` |

<!-- end generated keys: paperless -->

## Example

```yaml
widget:
  type: paperless
  url: http://paperless:8000
  api_key: { env: PAPERLESS_API_KEY }           # the user's API auth token
  fields: [documents, inbox, correspondents]     # leave out for documents, correspondents, tags
```

## Notes

- The widget is tested against the answers of Paperless-ngx 3.5. With the default figures it needs
  2.0 or later; `documents` and `inbox` work from 1.6.
- To use `inbox`, mark a tag as an inbox tag in Paperless-ngx first. Without one the token's user
  can see, a tile showing `inbox` has no data, and the server's log says `"documents_inbox" is
  null`. A tile without `inbox` is not affected.
- The widget only reads the counts.
