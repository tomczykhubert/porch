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

# The example's widget credentials: your own when set in the environment (after pointing a widget
# in examples/porch.yaml at your app), else the ones the fake apps accept.
IMMICH_API_KEY ?= dev-key
PROXMOX_TOKEN_ID ?= porch@pve!dev
PROXMOX_TOKEN_SECRET ?= dev-key

.PHONY: dev
dev: client ## Run the app with examples/porch.yaml behind the forward-auth stand-in: open http://localhost:8000
	@echo "app: http://localhost:8000 (as alice, group admins)   login/logout: http://localhost:8001/login, /logout"
	@trap 'kill 0' EXIT INT TERM; \
	IMMICH_API_KEY='$(IMMICH_API_KEY)' PROXMOX_TOKEN_ID='$(PROXMOX_TOKEN_ID)' PROXMOX_TOKEN_SECRET='$(PROXMOX_TOKEN_SECRET)' \
	go run -ldflags "$(LDFLAGS)" ./cmd/porch -listen 127.0.0.1:7672 -config examples/porch.yaml & \
	go run ./tools/authproxy -upstream http://127.0.0.1:7672 & \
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

# `make perf PERF_BASE=<commit>` also measures that commit, tab by tab beside this checkout, and
# fails when this checkout is slower by more than allowed (docs/design.md §9). PERF_BASE_NAME is
# what the table calls it: the commit as given, unless set. PERF_STRICT_BUDGETS=1 (CI, on main)
# holds the time budgets even when the base is over them too.
PERF_BASE_NAME ?= $(PERF_BASE)

.PHONY: perf
perf: build authproxy fakeapps $(if $(PERF_BASE),perf-base) ## Measure new-tab speed behind the stand-in; PERF_BASE=<commit> compares with that commit (Chromium; first: cd web && npx playwright install chromium)
	cd web && PERF_BASE_NAME='$(if $(PERF_BASE),$(PERF_BASE_NAME))' \
		PERF_STRICT_BUDGETS='$(PERF_STRICT_BUDGETS)' \
		npx playwright test --config perf/playwright.config.ts

# The commit `make perf PERF_BASE=…` compares with, built into bin/perf-base: a plain copy of its
# tree, fresh each time (a file left from an earlier base would change the build), not a worktree,
# so nothing is left to prune when bin/ is removed. Its own `make build` gets none of this run's
# variables.
.PHONY: perf-base
perf-base:
	@git rev-parse --verify --quiet '$(PERF_BASE)^{commit}' >/dev/null || \
		{ echo "PERF_BASE=$(PERF_BASE) is not a commit in this repository" >&2; exit 1; }
	rm -rf bin/perf-base && mkdir -p bin/perf-base
	git archive '$(PERF_BASE)' | tar -x -C bin/perf-base
	env -u MAKEFLAGS -u PERF_BASE -u PERF_BASE_NAME -u PERF_STRICT_BUDGETS $(MAKE) -C bin/perf-base build

.PHONY: screenshots
screenshots: build authproxy fakeapps ## Take the README's screenshots into docs/screenshots (Chromium; first: cd web && npx playwright install chromium)
	cd web && npx playwright test --config screenshots/playwright.config.ts

.PHONY: authproxy
authproxy: ## Build bin/authproxy, the forward-auth stand-in used by e2e, perf and the screenshots
	go build -o bin/authproxy ./tools/authproxy

.PHONY: fakeapps
fakeapps: ## Build bin/fakeapps, the apps the widgets read in e2e, perf and the screenshots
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

.PHONY: check-examples
check-examples: ## Fail if a compose file in examples/ does not parse (needs Docker; pulls nothing)
	@for dir in examples/quickstart examples/proxies/*/; do \
		echo "$$dir"; docker compose --project-directory "$$dir" -f "$$dir/compose.yaml" config -q || exit 1; \
	done

# The quick start pins the X.Y image tag (docs/design.md §4.10), so a release must not ship with it
# naming another minor release. CI runs this on the release PR, where it blocks the merge.
# RELEASE is the version the release PR sets in the manifest, unless given (RELEASE=v0.2.0-rc.1).
RELEASE ?= $(shell jq -r '."."' .release-please-manifest.json)

.PHONY: check-release
check-release: ## Fail if the quick start's image tag is not the release's X.Y (RELEASE=vX.Y.Z, default: the manifest's; needs Docker)
	@want=$$(echo '$(RELEASE)' | sed -nE 's/^v?([0-9]+\.[0-9]+)\.[0-9]+(-.+)?$$/\1/p'); \
	have=$$(docker compose -f examples/quickstart/compose.yaml config --images); \
	if [ -z "$$want" ]; then echo "'$(RELEASE)' is not a release version (X.Y.Z or vX.Y.Z)" >&2; exit 1; fi; \
	case "$$have" in \
		*":$$want") echo "the quick start uses $$have: right for $(RELEASE)" ;; \
		*) echo "the quick start uses $$have; before releasing $(RELEASE), change the image tag to :$$want in the six places in docs/releasing.md" >&2; exit 1 ;; \
	esac

# The validators come from the images the examples use (TestMakefileValidatorsUseTheExamplesImages
# fails if these tags differ from theirs).
CADDY_IMAGE := caddy:2.11
AUTHELIA_IMAGE := authelia/authelia:4.39

.PHONY: check-proxy-configs
check-proxy-configs: ## Fail if a proxy example's Caddyfile or Authelia config is invalid (needs Docker; pulls the images)
	@for file in examples/proxies/caddy-*/Caddyfile; do \
		echo "$$file"; \
		docker run --rm -v "$$PWD/$$file:/etc/caddy/Caddyfile:ro" $(CADDY_IMAGE) \
			caddy adapt --validate --config /etc/caddy/Caddyfile >/dev/null || exit 1; \
	done
	@echo examples/proxies/traefik-authelia/authelia/configuration.yml
	@docker run --rm \
		-v "$$PWD/examples/proxies/traefik-authelia/authelia/configuration.yml:/config/configuration.yml:ro" \
		-v "$$PWD/examples/proxies/traefik-authelia/authelia/users_database.yml.example:/config/users_database.yml:ro" \
		-e AUTHELIA_IDENTITY_VALIDATION_RESET_PASSWORD_JWT_SECRET=dummy-for-validation \
		-e AUTHELIA_SESSION_SECRET=dummy-for-validation \
		-e AUTHELIA_STORAGE_ENCRYPTION_KEY=dummy-for-validation-only \
		$(AUTHELIA_IMAGE) authelia validate-config --config /config/configuration.yml
