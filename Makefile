# Porch build, test and lint entry points. Run `make help` for the list.

GO_PKGS := ./cmd/... ./internal/... ./tools/...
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

# The example's widget credentials: your own when set in the environment (to point the example at
# your apps), else the ones the fake apps accept.
IMMICH_API_KEY ?= dev-key
PROXMOX_TOKEN_ID ?= porch@pve!dev
PROXMOX_TOKEN_SECRET ?= dev-key

.PHONY: dev
dev: client ## Run the app with examples/porch.yaml behind the forward-auth stand-in: open http://localhost:8000
	@echo "app: http://localhost:8000 (as alice, group admins)   login/logout: http://localhost:8001/login, /logout"
	@trap 'kill 0' EXIT INT TERM; \
	IMMICH_API_KEY='$(IMMICH_API_KEY)' PROXMOX_TOKEN_ID='$(PROXMOX_TOKEN_ID)' PROXMOX_TOKEN_SECRET='$(PROXMOX_TOKEN_SECRET)' \
	go run -ldflags "$(LDFLAGS)" ./cmd/porch -listen 127.0.0.1:8080 -config examples/porch.yaml & \
	go run ./tools/authproxy & \
	go run ./tools/fakeapps -listen 127.0.0.1:8090 -dir internal/widgets/testdata -key dev-key & \
	wait

.PHONY: generate
generate: ## Regenerate TypeScript types (internal/api), the config schema and the config reference
	go tool tygo generate
	go run ./cmd/porch schema > schema/porch.schema.json
	go run ./tools/configref docs/configuration.md

.PHONY: check-generated
check-generated: generate ## Fail if generated files are out of date
	@git diff --exit-code -- web/src/generated schema docs/configuration.md || (echo "generated files are stale: run 'make generate' and commit"; exit 1)

.PHONY: test
test: web/node_modules ## Run Go and client tests
	go test -race $(GO_PKGS)
	cd web && npm test

.PHONY: e2e
e2e: build authproxy fakeapps ## Run the end-to-end tests in Chromium and WebKit (first: cd web && npx playwright install chromium webkit)
	cd web && npx playwright test

.PHONY: perf
perf: build authproxy fakeapps ## Measure new-tab speed behind the stand-in (Chromium; first: cd web && npx playwright install chromium)
	cd web && npx playwright test --config perf/playwright.config.ts

.PHONY: authproxy
authproxy: ## Build bin/authproxy, the forward-auth stand-in used by e2e and perf
	go build -o bin/authproxy ./tools/authproxy

.PHONY: fakeapps
fakeapps: ## Build bin/fakeapps, the apps the widgets read in e2e and perf
	go build -o bin/fakeapps ./tools/fakeapps

.PHONY: lint
lint: web/node_modules ## Run Go and client linters and the type check
	@out=$$(gofmt -l cmd internal tools); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi
	go vet $(GO_PKGS)
	go tool staticcheck $(GO_PKGS)
	cd web && npm run lint && npm run typecheck

.PHONY: fmt
fmt: web/node_modules ## Format Go and client code
	gofmt -w cmd internal tools
	cd web && npm run format

.PHONY: image
image: ## Build the container image for this machine as porch:dev
	docker build --build-arg VERSION=$(VERSION) -t porch:dev .

.PHONY: clean
clean: ## Remove build output
	rm -rf bin
	find internal/assets/dist -mindepth 1 ! -name .gitkeep -delete
