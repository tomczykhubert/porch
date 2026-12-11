# Porch build, test and lint entry points. Run `make help` for the list.

GO_PKGS := ./cmd/... ./internal/...
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.DEFAULT_GOAL := help

.PHONY: help
help: ## Show the targets
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-16s %s\n", $$1, $$2}'

web/node_modules: web/package.json web/package-lock.json
	cd web && npm ci
	@touch $@

.PHONY: client
client: web/node_modules ## Build the client into internal/assets/dist
	cd web && npm run build

.PHONY: build
build: client ## Build bin/porch with the client embedded
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/porch ./cmd/porch

.PHONY: dev
dev: client ## Build the client and run the server on :8080
	go run -ldflags "$(LDFLAGS)" ./cmd/porch

.PHONY: generate
generate: ## Regenerate TypeScript types (internal/api) and the config schema
	go tool tygo generate
	go run ./cmd/porch schema > schema/porch.schema.json

.PHONY: check-generated
check-generated: generate ## Fail if generated files are out of date
	@git diff --exit-code -- web/src/generated schema || (echo "generated files are stale: run 'make generate' and commit"; exit 1)

.PHONY: test
test: web/node_modules ## Run Go and client tests
	go test -race $(GO_PKGS)
	cd web && npm test

.PHONY: lint
lint: web/node_modules ## Run Go and client linters and the type check
	@out=$$(gofmt -l cmd internal); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi
	go vet $(GO_PKGS)
	go tool staticcheck $(GO_PKGS)
	cd web && npm run lint && npm run typecheck

.PHONY: fmt
fmt: web/node_modules ## Format Go and client code
	gofmt -w cmd internal
	cd web && npm run format

.PHONY: image
image: ## Build the container image for this machine as porch:dev
	docker build --build-arg VERSION=$(VERSION) -t porch:dev .

.PHONY: clean
clean: ## Remove build output
	rm -rf bin
	find internal/assets/dist -mindepth 1 ! -name .gitkeep -delete
