# Aurral

Shows the size of an Aurral's music library and its download queue: by default, the artists, the
downloads in the queue and the downloads waiting for review.

## Credentials

The widget needs Aurral 3.0 or later and an API key. Neither kind of key is read-only, so give
Porch the key of a user who can do nothing:

1. In Aurral, add a user with the role *user* and every permission off, for example `porch`.
2. Sign in as that user and copy the key from *Settings → Profile → Security & access*. Only that
   user can see it.

The key reads the library and the queue. It can't request, delete or monitor music, or approve or
deny a download. It can still start a library scan and read Aurral's health page.

Such a user sees the queue the way any user does: the library's downloads, and the downloads of the
flows the user owns and the playlists they belong to. A flow another user owns is not in the count.
To count those too, use the admin API key (*Settings → System → General*), which acts as an
administrator.
The library's figures are the same for every key.

Adding a second user turns off Aurral's sign-in without a password from the local network, and it
stays off even if you delete the user later. If you rely on it, use the admin key. When Aurral
accepts only OIDC sign-in (`OIDC_ONLY=true`), it refuses a password and only the user can see its
own key, so the `porch` user must exist in the identity provider.

Don't give Porch your own key. It acts as you, and Subsonic players may sign in with it, so
replacing it after a leak would sign them out.

## Keys

<!-- begin generated keys: aurral; `make generate` writes this table from internal/config; edit the doc and example tags there -->
| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `type` | `aurral` | **required** | Selects this widget. |
| `url` | [URL](../configuration.md#addresses) | **required** | Aurral's address as the Porch server reaches it. Example: `http://aurral:3001` |
| `api_key` | [secret](../configuration.md#secrets) | **required** | The API key of an Aurral user with no permissions, from Settings → Profile → Security & access; the admin API key (Settings → System → General) also works; neither key is read-only. Example: `{ env: AURRAL_API_KEY }` |
| `fields` | list of any of `artists`, `albums`, `tracks`, `missing`, `queue`, `review` | `[artists, queue, review]` | Up to three figures, shown in this order: artists, albums and tracks (what Aurral's library lists), missing (albums with a track that has no file), queue (the downloads in Aurral's queue, an album counting once) and review (queued downloads waiting for someone to approve or deny them; a warning above 0). Aurral 3.0 or later. |
| `ca` | [secret](../configuration.md#secrets) | — | A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate. Example: `{ file: /run/secrets/ca.pem }` |
| `skip_tls_verify` | boolean | `false` | Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set. |
| `audiences` | [audiences](../configuration.md#audiences) | — | Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile. Example: `[admin]` |

<!-- end generated keys: aurral -->

## Example

```yaml
widget:
  type: aurral
  url: http://aurral:3001
  api_key: { env: AURRAL_API_KEY }
  fields: [albums, missing, review]    # leave out for artists, queue, review
```

## Notes

- The widget is tested against the answers of Aurral 3.4.0.
- `401 Unauthorized` in the log means Aurral refused the key: it is wrong, was replaced, or belongs
  to a disabled user.
- `artists`, `albums` and `tracks` are what Aurral's Library page lists: what is on disk, and
  albums being downloaded.
- `missing` counts albums with at least one track that has no file, monitored or not, and leaves
  out a managed album whose release date is still in the future. An album with unmonitored bonus
  tracks counts, so it can be higher than the albums you want completed.
- `queue` is the "All" count of Aurral's Activity → Queue, an album download counting once however
  many tracks it has.
- `review` is the "Review" count there: downloads held until someone approves or denies them.
  Aurral searches for a held one again by itself after 3 days. Downloads of flows are never held.
- A paused queue is not shown. Only an administrator pauses it, and Aurral shows a banner.
- Porch asks with `GET` only. Reading the queue also makes Aurral bring its list of downloads up to
  date with their jobs, as its Activity page does when someone opens it: it records finished and
  cancelled downloads, and fails one that has hung for 15 minutes.
