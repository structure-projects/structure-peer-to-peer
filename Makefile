BINARY      := stp2p
BIN_DIR     := bin
DIST_DIR    := dist
PKG         := ./...
# Must stay in step with the schema version at the top of .golangci.yml.
GOLANGCI_VERSION ?= v2.6.2
VERSION     ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT      := $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
BUILD_DATE  := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS     := -s -w \
	-X main.version=$(VERSION) \
	-X main.commit=$(COMMIT) \
	-X main.buildDate=$(BUILD_DATE)

# Windows is absent on purpose, not by oversight: internal/daemon has no
# implementation for it (supervisor_unix.go is tagged `darwin || linux`), so a
# windows target does not compile. It arrives with the Phase 2 desktop client and
# its service helper.
TARGETS     ?= darwin/arm64 darwin/amd64 linux/amd64 linux/arm64

.PHONY: help build build-all cross dist run test lint fmt deps verify connectivity clean

help: ## Show this help
	@grep -hE '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) \
		| awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-13s\033[0m %s\n", $$1, $$2}'

build: ## Build bin/stp2p for the host platform
	@mkdir -p $(BIN_DIR)
	go build -trimpath -ldflags '$(LDFLAGS)' -o $(BIN_DIR)/$(BINARY) ./cmd/stp2p

# CGO is off so that every target cross-compiles from any host with nothing but
# the Go toolchain; nothing in this module needs it.
build-all: ## Cross-compile every supported target into dist/
	@mkdir -p $(DIST_DIR)
	@set -e; for t in $(TARGETS); do \
		os=$${t%/*}; arch=$${t#*/}; \
		dir=$(DIST_DIR)/$(BINARY)_$(VERSION)_$${os}_$${arch}; \
		printf '  %-14s -> %s\n' "$$t" "$$dir/$(BIN_DIR)/$(BINARY)"; \
		mkdir -p $$dir/$(BIN_DIR); \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch \
			go build -trimpath -ldflags '$(LDFLAGS)' -o $$dir/$(BIN_DIR)/$(BINARY) ./cmd/stp2p; \
	done

# Compilation alone is the only thing that proves the //go:build tags across
# internal/paths and internal/daemon are consistent, so it is worth a target that
# produces nothing and runs everywhere.
cross: ## Compile-check every supported target without producing artefacts
	@set -e; for t in $(TARGETS); do \
		os=$${t%/*}; arch=$${t#*/}; \
		printf '  %s\n' "$$t"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -o /dev/null $(PKG); \
	done

# The archive mirrors the repository layout on purpose: install-binaries.sh puts
# tailscale and tailscaled into ./bin, and the resolver looks next to the stp2p
# executable first, so the two must be siblings. The tailscale binaries are not
# bundled — that would triple the download for something upstream already
# distributes.
dist: build-all ## Package the cross-compiled binaries with checksums
	@set -e; cd $(DIST_DIR); for dir in $(BINARY)_$(VERSION)_*; do \
		test -d "$$dir" || continue; \
		mkdir -p $$dir/scripts; \
		cp ../scripts/install-binaries.sh ../scripts/tailscale-checksums.txt $$dir/scripts/; \
		cp ../README.md ../LICENSE $$dir/; \
		tar -czf $$dir.tar.gz $$dir; \
		rm -rf $$dir; \
		printf '  %s\n' "$(DIST_DIR)/$$dir.tar.gz"; \
	done
	@cd $(DIST_DIR); if command -v sha256sum >/dev/null 2>&1; then \
		sha256sum *.tar.gz > SHA256SUMS; \
	else \
		shasum -a 256 *.tar.gz > SHA256SUMS; \
	fi
	@printf '  %s\n' "$(DIST_DIR)/SHA256SUMS"

run: build ## Build then print CLI help
	@$(BIN_DIR)/$(BINARY) --help

test: ## Run all tests with race detector and coverage
	go test -race -coverprofile=coverage.out -covermode=atomic $(PKG)

lint: ## Run golangci-lint (falls back to `go run` when not installed)
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run $(PKG); \
	else \
		echo "golangci-lint not on PATH; using go run $(GOLANGCI_VERSION)"; \
		go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_VERSION) run $(PKG); \
	fi

fmt: ## Format and tidy
	gofmt -w .
	go mod tidy

deps: ## Download the pinned tailscale/tailscaled binaries into ./bin
	./scripts/install-binaries.sh

verify: ## Phase 1 smoke checks (no secrets + end-to-end)
	./scripts/check-no-secrets.sh
	./scripts/verify-phase1.sh

connectivity: ## Daemon/socket connectivity checks (needs root; live mesh needs a key)
	./scripts/verify-connectivity.sh

clean: ## Remove build artefacts
	rm -rf $(BIN_DIR) $(DIST_DIR) coverage.out
