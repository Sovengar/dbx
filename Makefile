.PHONY: build install test lint run clean check fmt-check vulncheck smoke pre-push init watch-ci
.PHONY: mutate mutate-diff coverage coverage-check
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
LDFLAGS := -ldflags "-X main.Version=$(VERSION)"
INSTALL_DIR := $(HOME)/.local/bin
GOLANGCI_LINT_VERSION := v2.15.0
# Pinned like the linter: the scan must be the same command in CI and locally.
GOVULNCHECK_VERSION := v1.10.0
MUTATE_BASE ?= main

# Shared PostgreSQL for the mutation run. Empty = the suite starts testcontainers
# on every run (correct but slow).
MUTATE_DSN ?=

# Mutation scope. Only code the suite reaches: no tests, no mutants.
# Granularity is PER PACKAGE (RE2 has no lookahead, so "everything but these two
# files" is not expressible) and, in ai/cli/drivers, PER FILE: an exclusion list opts
# a file in by naming its siblings out. The tsk task list carries the detail.
#
# The alternation MUST stay quoted where it expands: unquoted, sh reads each '|' as a
# pipe and `make mutate` dies with "broken pipe".
MUTATE_EXCLUDE ?= internal/testsupport/|internal/ui/keydisplay/|internal/ui/components/explorerpreview/handled\.go|internal/ui/components/gridpreview/handled\.go|internal/ui/components/grid/(consts|handled)\.go|internal/ui/components/editor/handled\.go|internal/ui/components/explorer/handled\.go|internal/app/(app|messages)\.go|internal/ai/nl2sql/prompt\.go|cmd/|main\.go

# Toolchain: every Go invocation below runs through the project one, resolved by
# "mise which go", which honours this directory's .mise.toml even when mise's shims
# are not first in PATH (this machine puts the static installs/ dirs in front of
# them). GOROOT is cleared because a stale one can disagree with the binary.
# Override with: make GO=/path/to/go
GO_BIN ?= $(shell mise which go 2>/dev/null || command -v go)
GO     ?= env -u GOROOT $(GO_BIN)

build:
	$(GO) build $(LDFLAGS) -o .local/bin/dbx .

install: build
	cp .local/bin/dbx $(INSTALL_DIR)/dbx

run:
	$(GO) run .

test:
	$(GO) test -race -count=1 -cover ./...

COVER_PROFILE ?= coverage.out

coverage: ## Deduplicated coverage profile of the whole suite
	@$(GO) test -count=1 -covermode=atomic -coverprofile=$(COVER_PROFILE) ./... > /dev/null
	@echo "profile: $(COVER_PROFILE)"

coverage-check: coverage ## Gate: this change's DIFF at 100% (the total is printed, never enforced)
	@scripts/diff-coverage.sh "$(COVER_PROFILE)" "$(MUTATE_BASE)"

# fmt-check: gofmt -l, and fails if any file is left unformatted.
fmt-check:
	@out="$$(gofmt -l .)"; \
	if [ -n "$$out" ]; then echo "gofmt pending in:"; echo "$$out"; exit 1; fi

# lint: fmt-check + golangci-lint (govet runs inside; `go vet ./...` is manual).
lint: fmt-check
	$(GO) run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION) run

# vulncheck: known vulnerabilities in the resolved module graph, at the pinned
# version CI uses. Fails the build, never advises.
vulncheck:
	$(GO) run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

# smoke: the acceptance stage on the built artifact. Never compiles on its own.
# With DBX_SMOKE_DSN set it also asserts against a real server; unset, it runs the
# offline half and says so.
smoke: build
	@scripts/smoke.sh .local/bin/dbx

# check: build + lint + vulncheck + test + acceptance smoke, the one-shot local gate.
check: build lint vulncheck test smoke
	$(GO) build ./...

# pre-push: the local mirror of the CI commit stage, meant to run BEFORE the push.
#
# Same stages, same order, same tools as .github/workflows/ci.yml: build the
# artifact, format and lint, vet, the scan, then the whole suite ONCE with the race
# detector and an atomic coverage profile (so there is no second test run for
# coverage), the acceptance smoke on the built binary, then the diff coverage gate.
# A red here is cheaper than a red in CI and never reaches main.
#
# Deliberately NOT included: mutation (20m in CI; run it with 'make mutate-diff'
# when the change touches logic worth attacking).
pre-push:
	@echo "==> build"
	$(GO) build -o .local/bin/dbx .
	$(GO) build ./...
	@echo "==> fmt-check + lint"
	@$(MAKE) --no-print-directory fmt-check
	$(GO) run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION) run
	@echo "==> vet"
	$(GO) vet ./...
	@echo "==> vulncheck"
	@$(MAKE) --no-print-directory vulncheck
	@echo "==> test (race + coverage profile)"
	$(GO) test -race -count=1 -covermode=atomic -coverprofile=$(COVER_PROFILE) ./...
	@echo "==> acceptance smoke"
	@scripts/smoke.sh .local/bin/dbx
	@echo "==> coverage gate"
	@scripts/diff-coverage.sh "$(COVER_PROFILE)" "$(MUTATE_BASE)"
	@echo "ok: pre-push green (commit stage + acceptance + coverage)"

# init: wire the versioned hooks into this clone. The logic lives in scripts/init.sh.
init:
	@scripts/init.sh

# watch-ci: block until the remote verdict is known — 0 green, 1 red, 2 could not
# watch. Meant to run as a background job; never poll by hand.
watch-ci:
	@scripts/watch-ci.sh $(ARGS)

mutate:
	@MUTATE_DSN="$(MUTATE_DSN)" scripts/mutate.sh --run

mutate-diff:
	@MUTATE_DSN="$(MUTATE_DSN)" scripts/mutate.sh --diff

clean:
	rm -rf .local/bin/
