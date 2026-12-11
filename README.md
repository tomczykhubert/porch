# Porch

A fast, typing-first start page and new-tab page for self-hosted apps, behind any forward-auth
proxy or none.

> Early development. See [`docs/design.md`](docs/design.md) for what Porch is and how it works.

## Development

Requirements: Go 1.27+, Node.js 26 (`.node-version`), make.

```sh
make dev     # build the client, run the server on :8080
make test    # Go and client tests
make lint    # gofmt, go vet, staticcheck, Biome, TypeScript type check
make build   # bin/porch with the client embedded
make help    # all targets
```

Layout:

| Path | What |
|---|---|
| `cmd/porch` | the server binary |
| `internal/server` | HTTP routes and page templates |
| `internal/api` | data shapes sent to the client; TypeScript types are generated from them (`make generate`) |
| `internal/assets` | embeds the client build output (`dist/`, not committed) |
| `web/` | the client: TypeScript + Preact, bundled with esbuild |

Contributing rules are in [`AGENTS.md`](AGENTS.md).

## Licence

[MIT](LICENSE)
