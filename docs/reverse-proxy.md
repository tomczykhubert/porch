# Behind a reverse proxy

Porch is meant to sit behind a reverse proxy: the proxy terminates HTTPS (the Service Worker that
makes the page open instantly needs it), and, if you want each person to see their own tabs and
tiles, asks a login service whether the visitor is logged in and tells Porch who they are.

```text
browser -> reverse proxy -> Porch
              |
              +-> login service (identity provider): who is this, and in which groups?
```

The proxy passes the user and the groups to Porch in two headers; `auth.mode: forward` makes Porch
read them. Four working setups are in [`examples/proxies/`](../examples/proxies/); each folder has a
`compose.yaml` and a `config/porch.yaml` you can copy:

| Folder | Proxy | Login service | Needs besides the folder |
|---|---|---|---|
| [`caddy-authentik`](#caddy-and-authentik) | Caddy | authentik | an authentik install |
| [`traefik-authelia`](#traefik-and-authelia) | Traefik | Authelia (in the folder) | secrets and a users file |
| [`caddy-oauth2-proxy`](#caddy-and-oauth2-proxy) | Caddy | oauth2-proxy (in the folder), in front of any OpenID Connect provider | an OIDC client, two secrets |
| [`caddy-none`](#caddy-without-a-login) | Caddy | none | nothing |

Replace `example.com` in every file with your own domain. The text below quotes parts of these
files; the files are what is tested.

## Rules for every setup

These hold for any proxy, with or without an example:

1. **Trust the proxy's own address, nothing wider.** Porch believes the user and groups headers
   only from the addresses in `trusted_proxies`, judged by the address the connection came from
   (never by `X-Forwarded-For`). Any other request gets a 403 and a log line. A whole Docker
   network, or `127.0.0.1`, would also trust every other container or local process there, and any
   of them could send `Remote-User` and `Remote-Groups` and claim a group. With audiences of users
   ([`configuration.md`](configuration.md#audiences)), claiming a user name also gets that person's
   own items.
2. **Give the proxy a fixed address, on a network only the proxy and Porch share.** In Compose that
   is `ipv4_address` on a network with a set `subnet`. The examples do both: the network keeps
   other containers away from Porch, and `trusted_proxies` names the proxy's one address. Naming
   the network's subnet instead would trust the host too: the host reaches containers from the
   network's gateway address, which the subnet includes. Give Porch a fixed address on that network
   too: Docker gives a container without one a free address, and if Porch starts first that can be
   the proxy's, so the proxy cannot start and the trusted address belongs to Porch. Choose a subnet
   that overlaps neither your LAN nor another Docker network (Compose fails with "Pool overlaps" if
   it does). Turn IPv6 off on that network (`enable_ipv6: false`), or a proxy reaching Porch over
   IPv6 arrives from an address you did not list.
3. **Never publish Porch's port.** No `ports:` on Porch; the proxy reaches it over the shared
   network. A published port is a way around the proxy. In `forward` mode Porch refuses such
   requests anyway (no trusted address, no user), but there is no reason to offer the way.
4. **The proxy must copy both the user and the groups header** from the login service's answer.
   A proxy replaces a visitor's own copy of a header only for the headers it copies, so a header
   that is not on its list can be forged by the visitor: a forged user header makes the visitor
   any person they name, with that person's own items. The proxy must replace the visitor's copy,
   not add its own line next to it: Porch reads every line of the groups header, so a visitor's
   line kept beside the proxy's adds the visitor's groups. Where you write the header rules
   yourself, use the directive that sets a request header, not one that adds a line to it.
5. **Put every path of Porch behind the login, with the same rule.** No exceptions for the icons,
   `/assets/`, `/sw.js` or `/api/`. What an exception does depends on where it is made:
   - **Never exempt a path at the proxy**: a Caddy matcher that skips `forward_auth`, a Traefik
     router for a path without the middleware, an nginx `location` without `auth_request`. The
     proxy then does not ask the login service about that path, so it does not replace the
     visitor's own user and groups headers either, and passes them on from its trusted address.
     Porch believes them: on that path anyone can claim any user and any group, and get the items
     of that group's audiences, and of that user's own.
   - **An exception at the login service breaks Porch on that path**: Authelia `policy: bypass`
     rules, authentik "Unauthenticated Paths", oauth2-proxy `--skip-auth-route` and
     `--skip-auth-regex`. The proxy still asks and still replaces the visitor's headers with the
     answer's, so nothing can be forged, but a visitor who is not logged in is let through without
     a user: Porch refuses them with a 403 where the login page should appear. If the login
     service sends no user on such a path even for a visitor who is logged in, Porch refuses
     everyone there.

   Porch keeps the page in the browser so a new tab opens at once, and checks in the background
   whether you are still logged in by asking `/api/session`. A 403, a redirect to the login or a
   401 all mean "logged out": the page drops what it kept and loads again through the proxy. So
   `/api/session` must be answered exactly as the page is: if it gets a 403 where the page does
   not, the page is not kept for the next visit and never opens instantly. A stricter rule for
   some paths than for the page does the same. Exempting the files the page loads does not make
   it faster either: after the first visit they come from the browser's own cache.
6. **`/healthz` needs no exception.** It is the one address Porch answers without a user. The
   container's health check calls it from inside the container, where no proxy is in between; it
   answers `ok` and shows nothing.

In `auth.mode: none` there is no login and nothing to exempt: everyone who can reach the proxy
sees the items meant for everyone.

## Headers by login service

The preset follows the **login service**, not the reverse proxy: Caddy and Traefik pass on what the
login service answers.

| Login service | `preset` | User header | Groups header | Groups separator | Can users change their user name? |
|---|---|---|---|---|---|
| authentik | `authentik` | `X-authentik-username` | `X-authentik-groups` | `\|` | Only if an admin turns on "Allow users to change username" in the system settings (off by default) |
| Authelia | `authelia` | `Remote-User` | `Remote-Groups` | `,` | With the file of users, no: its admin writes the names. With LDAP, check your directory |
| oauth2-proxy (with `--set-xauthrequest`) | `oauth2-proxy` | `X-Auth-Request-User` | `X-Auth-Request-Groups` | `,` | It passes on what the identity provider behind it says: check your provider |

The last column matters for audiences of users ([`configuration.md`](configuration.md#audiences)),
which match the user header's value exactly. A name the config lists that no account holds any more,
because its person's account was renamed or deleted, goes with its items to whoever takes the name
next: a new account, or a user who can rename themselves. Keep renaming off, and when an account
goes, remove its audience as [`configuration.md`](configuration.md#audiences) says.

For anything else, name the headers and the separator yourself with `auth.headers` and
`auth.groups_separator` ([`configuration.md`](configuration.md#auth)). Porch reads every line of
the groups header, each holding one group or several joined by the separator. The user header must
be a single line.

## Minimum versions

The examples pin the login services and proxies to a minor version (oauth2-proxy has no minor tag,
so to a patch version); take later patch releases of the same minor.

- **Caddy 2.11.2 or later.** Before it, `forward_auth` copied a header listed in `copy_headers`
  only when the login service's answer had it, and otherwise left the visitor's own header of that
  name in place ([CVE-2026-30851](https://github.com/caddyserver/caddy/security/advisories/GHSA-7r4p-vjf4-gxv4),
  affecting 2.10.0 to 2.11.1).
- Traefik 3.7, Authelia 4.39 and oauth2-proxy 7.15 are what the examples were written against.

## Caddy and authentik

[authentik](https://docs.goauthentik.io/) is installed from its own compose file (server, worker
and PostgreSQL), which changes with each release, so the example does not copy it. It joins the
network authentik runs on, as an external network:

```yaml
networks:
  # Shared only by Caddy and Porch, each at a fixed address. Choose a subnet that overlaps
  # neither your LAN nor another Docker network. IPv6 stays off: over IPv6, Caddy would reach
  # Porch from another address.
  porch:
    enable_ipv6: false
    ipam:
      config:
        - subnet: 10.254.41.0/29
  # authentik's own network: <its compose project>_default. See `docker network ls`.
  authentik:
    external: true
    name: authentik_default
```

Caddy sends each request to authentik's outpost first and copies the user and the groups from its
answer:

```
# Caddy gets and renews the certificate for this name by itself; point the name's DNS at this machine.
porch.example.com {
	# `route` keeps these in the order written: authentik's own paths first, then the login
	# check for everything else, then Porch.
	route {
		reverse_proxy /outpost.goauthentik.io/* server:9000

		forward_auth server:9000 {
			uri /outpost.goauthentik.io/auth/caddy
			# Both of the headers Porch reads. Caddy removes a visitor's own copy of a header
			# it copies, so a forged one never reaches Porch.
			copy_headers X-Authentik-Username X-Authentik-Groups
		}

		reverse_proxy porch:7672
	}
}
```

Porch trusts that one address:

```yaml
auth:
  mode: forward
  preset: authentik
  # Only the proxy's own address, as Porch sees it: the address Caddy has in compose.yaml.
  # Never the whole network. Requests from any other address are refused with a 403.
  trusted_proxies: [10.254.41.2]
```

In authentik: create a Proxy Provider in "Forward auth (single application)" mode with the
external host `https://porch.example.com`, an Application that uses it, and assign it to the
embedded outpost. In the embedded outpost's settings (Applications, Outposts, edit it, Advanced
settings), set `authentik_host` to the address where browsers reach authentik, such as
`https://authentik.example.com/`: the outpost sends a visitor who is not logged in there, and
while it is empty, to `http://localhost`. Create the groups `admins` and `users` and put your
users in them. If the authentik network is not called `authentik_default`, change its `name` in
`compose.yaml`; if its server service is not called `server`, change it in the `Caddyfile`.

## Traefik and Authelia

[Authelia](https://www.authelia.com/) is one small container, so this example includes it, with a
file of users. Traefik needs read access to the Docker socket to read the labels below.

Authelia's labels define the login check Traefik makes, and name the headers it copies to Porch:

```yaml
    labels:
      traefik.enable: "true"
      # The login page, at its own address.
      traefik.http.routers.authelia.rule: Host(`auth.example.com`)
      traefik.http.routers.authelia.entrypoints: websecure
      traefik.http.routers.authelia.tls.certresolver: letsencrypt
      traefik.http.services.authelia.loadbalancer.server.port: "9091"
      # The login check Traefik makes before it passes a request to Porch.
      traefik.http.middlewares.authelia.forwardauth.address: http://authelia:9091/api/authz/forward-auth
      # Both of the headers Porch reads. Traefik removes a visitor's own copy of a header it
      # copies, so a forged one never reaches Porch.
      traefik.http.middlewares.authelia.forwardauth.authResponseHeaders: Remote-User,Remote-Groups
```

Porch's labels put every path behind that check and make Traefik reach Porch on the shared
network, where it has its fixed address:

```yaml
    labels:
      traefik.enable: "true"
      traefik.docker.network: porch_proxy # reach Porch on the shared network: Traefik's fixed address
      traefik.http.routers.porch.rule: Host(`porch.example.com`)
      traefik.http.routers.porch.entrypoints: websecure
      traefik.http.routers.porch.tls.certresolver: letsencrypt
      traefik.http.routers.porch.middlewares: authelia # every path of Porch is behind the login
      traefik.http.services.porch.loadbalancer.server.port: "7672"
```

```yaml
auth:
  mode: forward
  preset: authelia
  # Only the proxy's own address, as Porch sees it: the address Traefik has in compose.yaml.
  # Never the whole network. Requests from any other address are refused with a 403.
  trusted_proxies: [10.254.42.2]
```

Authelia's rules allow `porch.example.com` after a login (`one_factor`) and deny everything else.
Before starting, create three secrets and the users file. No password or secret is committed, so
the file is a template:

```sh
mkdir secrets
for name in jwt_secret session_secret storage_key; do openssl rand -hex 32 > secrets/authelia_$name; done
cp authelia/users_database.yml.example authelia/users_database.yml
docker run --rm authelia/authelia:4.39 authelia crypto hash generate argon2 --password 'a password'
```

Put each hash (the text after `Digest: ` in the command's output) in
`authelia/users_database.yml` in place of the placeholder; the file has `alice` (group `admins`)
and `bob` (group `users`) to start from. Create the file before the first `docker compose up`: if
it is missing, Docker creates a directory of that name in its place.

```yaml
# Copy to users_database.yml and replace each password with a hash made by
#   docker run --rm authelia/authelia:4.39 authelia crypto hash generate argon2 --password '<password>'
users:
  alice:
    displayname: Alice
    email: alice@example.com
    password: "<hash for alice>"
    groups: [admins]
  bob:
    displayname: Bob
    email: bob@example.com
    password: "<hash for bob>"
    groups: [users]
```

Authelia sends no email: the messages it would send (a password reset, say) are written to
`/data/notification.txt` in its volume.

## Caddy and oauth2-proxy

[oauth2-proxy](https://oauth2-proxy.github.io/oauth2-proxy/) logs people in with an OpenID Connect
provider (Keycloak, authentik, Pocket ID, Google and others) that you run or use already. In this
example it only answers Caddy's login check (`--upstream=static://202`), so Caddy stays the one
proxy in front of Porch and the one address Porch trusts. Caddy copies the headers oauth2-proxy
answers with, and sends a visitor who is not logged in to the sign-in:

```
# Caddy gets and renews the certificate for this name by itself; point the name's DNS at this machine.
porch.example.com {
	# oauth2-proxy's own pages: the sign-in, the callback and the sign-out.
	handle /oauth2/* {
		reverse_proxy oauth2-proxy:4180
	}

	handle {
		forward_auth oauth2-proxy:4180 {
			uri /oauth2/auth
			# Both of the headers Porch reads. Caddy removes a visitor's own copy of a header
			# it copies, so a forged one never reaches Porch.
			copy_headers X-Auth-Request-User X-Auth-Request-Groups

			# Not logged in: go to the sign-in and come back here afterwards. The way back is a
			# path: oauth2-proxy accepts a full address only for the domains in --whitelist-domain.
			@error status 401
			handle_response @error {
				redir * /oauth2/sign_in?rd={uri}
			}
		}

		reverse_proxy porch:7672
	}
}
```

```yaml
auth:
  mode: forward
  preset: oauth2-proxy
  # Only the proxy's own address, as Porch sees it: the address Caddy has in compose.yaml.
  # Never the whole network. Requests from any other address are refused with a 403.
  trusted_proxies: [10.254.43.2]
```

In your provider, create an OpenID Connect client for Porch with the redirect address
`https://porch.example.com/oauth2/callback`, then put its secret and a cookie secret in files, and
set `--oidc-issuer-url` and `--client-id` in `compose.yaml`:

```sh
mkdir secrets
printf '%s' 'the client secret' > secrets/oauth2_client_secret
head -c 32 /dev/urandom > secrets/oauth2_cookie_secret
```

The example works with any OpenID Connect provider behind oauth2-proxy, as long as the provider
puts the user's groups in the `groups` claim of the token (oauth2-proxy's default
`--oidc-groups-claim`). Without groups, audiences do not match, and everyone sees only the items
meant for everyone. For example:

- **Pocket ID** sends the `groups` claim by default when the client asks for the `groups` scope,
  as the example does (`--scope`). The client's "Allowed User Groups" limit who may log in, not
  which claims are sent.
- **Keycloak** needs a client scope named `groups` (the scope the example asks for), added to the
  client, with a "Group Membership" mapper whose token claim name is `groups` and with "Full group
  path" off; otherwise the groups arrive as paths such as `/admins`.
- **authentik** sends the `groups` claim with the `profile` scope; the `groups` scope the example
  asks for is ignored. Its default `email` scope mapping marks every address unverified, so add
  the flag below, or give the provider an `email` scope mapping that returns
  `"email_verified": True`.

oauth2-proxy refuses a login whose token marks the email address unverified
(`email_verified: false`), and logs `email in id_token (…) isn't verified`. If your provider
cannot mark addresses verified, add `--insecure-oidc-allow-unverified-email=true` to the command:
with `--email-domain=*` the provider alone decides who may log in, and Porch reads the user and
the groups, never the address. The example also turns on PKCE (`--code-challenge-method=S256`);
for a provider without it, remove that line.

oauth2-proxy believes the `X-Forwarded-*` headers of a client only from the addresses in
`--trusted-proxy-ip`; with `--reverse-proxy` and none listed it believes every client, and logs
`--reverse-proxy is enabled but no --trusted-proxy-ip CIDRs were configured`. The example lists
Caddy's one address on the network Caddy and oauth2-proxy share (`edge` in `compose.yaml`, with a
fixed subnet and a fixed address for each of the two, as for `porch`). Change the address there
and in `--trusted-proxy-ip` together.

If oauth2-proxy is the reverse proxy itself instead, it sends `X-Forwarded-User` and
`X-Forwarded-Groups`, and its address is the one to trust: set `headers:` to those names.

## Caddy without a login

For a home network, or when something else already limits who can reach the proxy: Caddy gives
Porch HTTPS and nothing else.

```
# Caddy gets and renews the certificate for this name by itself; point the name's DNS at this machine.
porch.example.com {
	reverse_proxy porch:7672
}
```

`auth.mode: none` reads no headers, so there is no `trusted_proxies`. Everyone who can reach the
proxy sees every item meant for everyone (and `anonymous_audiences` can add more).

## Logging out

Porch has no logout of its own: you log out at the login service, and Porch goes to the login the
next time it checks (when a tab opens or comes back into view). A proxy's own sign-out address
ends only the proxy's session; while the login service's session lasts, the next visit signs you
straight back in without asking. To log out fully:

- **Authelia**: `https://auth.example.com/logout`.
- **authentik**: sign out of authentik itself, in its user interface. The outpost's
  `/outpost.goauthentik.io/sign_out` ends only the outpost's session.
- **oauth2-proxy**: sign out at your provider as well. `/oauth2/sign_out` ends only oauth2-proxy's
  session.

## Other setups

For a proxy without an example, the rules above are the whole recipe. With nginx and
`auth_request`, copy both headers from the login service's answer with `auth_request_set` and
`proxy_set_header`; `proxy_set_header` also replaces a visitor's own copy. Kubernetes has no fixed
container address, so a `NetworkPolicy` that lets only the ingress controller's pods reach Porch
takes the place of the fixed address, and `trusted_proxies` names the controller pods' addresses
(or their range, if the policy admits nothing else). That range must cover only the controller's
pods and no node's address: a controller on the host network arrives from its node's address,
which every process on that node shares, and traffic from a node itself is not filtered by a
`NetworkPolicy`. In both, name the headers with `auth.headers` and `auth.groups_separator`, and
keep every path behind the login.

## When it does not work

Porch logs `refused: Porch must be reached through the forward-auth proxy` with `remote=` (the
address the request came from) and `reason=`:

- `the request did not come from a trusted proxy`: `trusted_proxies` does not contain the
  `remote=` address. Compare it with the proxy's address on the shared network.
- `the proxy sent no user`: the proxy did not copy the user header, or the preset names a
  different header than the login service sends.
- `the proxy sent more than one user header line`: the user header arrived as two lines. The
  visitor sent one and the proxy added its own instead of replacing it
  ([rule 4](#rules-for-every-setup)); or the login service's answer has two lines and the proxy
  passes both on; or the proxy config has two set-header lines for the same header.

If the page opens but everyone sees only the items for everyone, the groups do not arrive: the
proxy does not copy the groups header, the separator is wrong, or the login service sends no groups
(with oauth2-proxy, the provider's token has no `groups` claim).
