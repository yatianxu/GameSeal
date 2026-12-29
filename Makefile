# Copyright 2026 The GameSeal Authors
# SPDX-License-Identifier: Apache-2.0

BIN        := bin/gameseal
PKG        := github.com/yatianxu/GameSeal
VERSION    ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT     ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE       ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS    := -s -w -X $(PKG)/internal/cli.Version=$(VERSION) -X $(PKG)/internal/cli.Commit=$(COMMIT) -X $(PKG)/internal/cli.Date=$(DATE)
# Test artifacts go to a temp dir, never into the repo.
COVER_DIR  ?= $(or $(RUNNER_TEMP),$(shell mktemp -d 2>/dev/null || echo /tmp))

export CGO_ENABLED ?= 0

.PHONY: help build webui test cover e2e lint fmt fmt-check vet headers secrets licenses verify-clean hooks check clean

help: ## Show targets
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-14s\033[0m %s\n",$$1,$$2}'

webui: ## Rebuild offline embedded Web UI bundle (webui/dist)
	cd webui && npm ci && npm run build

build: ## Build single static binary into bin/
	go build -trimpath -ldflags '$(LDFLAGS)' -o $(BIN) ./cmd/gameseal

test: ## Unit tests (race)
	CGO_ENABLED=1 go test -race -count=1 ./...

cover: ## Unit tests with coverage written to a temp dir (never the repo)
	go test -count=1 -coverprofile=$(COVER_DIR)/coverage.txt ./...
	@echo "coverage: $(COVER_DIR)/coverage.txt"

e2e: ## Black-box end-to-end tests
	go test -tags e2e -count=1 ./test/e2e/...

lint: ## golangci-lint
	golangci-lint run ./...

fmt: ## Format code
	gofmt -w .

fmt-check:
	@test -z "$$(gofmt -l .)" || (echo "gofmt needed:"; gofmt -l .; exit 1)

vet:
	go vet ./... && go vet -tags e2e ./test/e2e/...

headers: ## Check SPDX headers
	scripts/check-headers.sh

secrets: ## Scan tracked files for keys / staging data / large files
	scripts/check-secrets.sh

licenses: ## Enforce permissive-only dependency licenses
	scripts/check-licenses.sh

verify-clean: ## Fail if the tree was polluted
	scripts/check-clean-tree.sh

hooks: ## Install git hooks
	git config core.hooksPath .githooks
	chmod +x .githooks/* scripts/*.sh
	@echo "hooks installed (core.hooksPath=.githooks)"

check: fmt-check vet headers secrets test e2e verify-clean ## Everything CI runs (except lint/licenses)

clean:
	rm -rf bin dist
