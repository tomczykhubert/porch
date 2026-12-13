# Porch

A fast, typing-first start page and new-tab page for self-hosted apps, behind any forward-auth
proxy or none.

> Early development. See [`docs/design.md`](docs/design.md) for what Porch is and how it works.

Porch opens instantly from the second visit on by serving itself from the browser's own cache (a
Service Worker); browsers allow that only over HTTPS or on `localhost`.

Tiles can show live figures from their apps (widgets); see [`docs/widgets.md`](docs/widgets.md).
Every config key, secrets and reload: [`docs/configuration.md`](docs/configuration.md).

## Development

Requirements: Go 1.27+, Node.js 26 (`.node-version`), make.

```sh
make dev     # the app with examples/porch.yaml behind a forward-auth stand-in: http://localhost:8000
make test    # Go and client tests
make e2e     # end-to-end tests in Chromium and WebKit (web/e2e, config web/e2e/porch.yaml)
make perf    # new-tab speed behind the stand-in: a table of medians (web/perf, Chromium)
make lint    # gofmt, go vet, staticcheck, Biome, TypeScript type check
make build   # bin/porch with the client embedded
make help    # all targets
```

Before the first `make e2e`, download the browsers once: `cd web && npx playwright install chromium webkit`.
The end-to-end tests run Porch and the stand-in on ports 18080 and 18000, and the speed measurement
on 19080 and 19000, so they do not clash with `make dev`.

`make dev` runs the app on `127.0.0.1:8080` and [`tools/authproxy`](tools/authproxy/main.go) in front of
it on `localhost:8000`, which behaves like a forward-auth proxy: every request waits 200 ms (the
cost of a real auth check), then is forwarded with `Remote-User` / `Remote-Groups`, or, when logged
out, redirected to a login page on another origin (`localhost:8001`). You start logged in as
`alice` (group `admins`); `http://localhost:8001/logout` logs out and the login page lets you pick
`alice` or `bob` (group `users`). Tests drive it through its control API:

```sh
curl -s localhost:8001/_control/state                                    # current state
curl -s -d '{"logged_in": false, "denial": "401"}' localhost:8001/_control/state
curl -s -d '{"user": "bob", "groups": ["users"]}' localhost:8001/_control/state
curl -s localhost:8001/_control/requests                                  # request log
```

`make dev` also runs [`tools/fakeapps`](tools/fakeapps/main.go) on `127.0.0.1:8090`, which answers
like the apps the widgets read, from recorded responses; the example's widget tiles point at it.

Layout:

| Path | What |
|---|---|
| `cmd/porch` | the server binary |
| `internal/server` | HTTP routes and page templates |
| `internal/api` | data shapes sent to the client; TypeScript types are generated from them (`make generate`) |
| `internal/assets` | embeds the client build output (`dist/`, not committed) |
| `web/` | the client: TypeScript + Preact, bundled with esbuild |
| `tools/authproxy` | forward-auth stand-in for development and tests (not shipped) |
| `examples/` | sample configuration |
| `schema/` | JSON Schema of the config file, generated (`make generate`) |

Contributing rules are in [`AGENTS.md`](AGENTS.md).

## Licence

[MIT](LICENSE)
