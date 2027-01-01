.PHONY: build test lint fmt fmt-check vet tidy clean install run help coverage cross-build docker-build size

BINARY_NAME=launch-maestro-cli
BUILD_DIR=./bin
DIST_DIR=./dist
MAIN_PATH=./cmd/launch-maestro-cli

PLATFORMS = linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64

default: help

help:
	@echo "Available commands:"
	@echo "  make build        - Build binary"
	@echo "  make test         - Run tests"
	@echo "  make lint         - Run golangci-lint"
	@echo "  make fmt          - Format code (gofumpt + import grouping)"
	@echo "  make fmt-check    - Verify formatting, fail on any diff (no writes)"
	@echo "  make vet          - Run go vet"
	@echo "  make tidy         - go mod tidy"
	@echo "  make clean        - Remove binaries"
	@echo "  make install      - Install to GOPATH/bin"
	@echo "  make run ARGS=\"config.yaml\" - Run with config"
	@echo "  make coverage     - Run tests with coverage report"
	@echo "  make cross-build  - Cross-build for multiple platforms"
	@echo "  make docker-build - Build Docker image"
	@echo "  make size         - Report production binary size per platform"

VERSION ?= $(shell git describe --tags --always 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)

build:
	@mkdir -p $(BUILD_DIR)
	go build -trimpath -ldflags="-s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(DATE)" -o $(BUILD_DIR)/$(BINARY_NAME) $(MAIN_PATH)

upx: build
	upx --best $(BUILD_DIR)/$(BINARY_NAME)

test:
	go test -v -coverprofile=coverage.out ./...

lint:
	golangci-lint run ./...

# Fail with an actionable message instead of a bare "command not found" when the
# linter toolchain is missing; both formatting targets depend on it.
define require_golangci_lint
	@command -v golangci-lint >/dev/null 2>&1 || { \
		echo "Error: golangci-lint is not installed or not on PATH." >&2; \
		echo "Install the version CI pins:" >&2; \
		echo "  go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0" >&2; \
		exit 1; \
	}
endef

fmt: ## Format code (gofumpt + import grouping via golangci-lint)
	$(require_golangci_lint)
	golangci-lint fmt

fmt-check: ## Fail if any file is not formatted (CI)
	$(require_golangci_lint)
	golangci-lint fmt --diff

vet:
	go vet ./...

tidy:
	go mod tidy

coverage:
	go test -race -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out
	@echo "HTML report: go tool cover -html=coverage.out"

cross-build:
	@mkdir -p $(BUILD_DIR)
	@for platform in $(PLATFORMS); do \
		goos=$${platform%%/*}; \
		goarch=$${platform##*/}; \
		ext=""; \
		if [ "$$goos" = "windows" ]; then ext=".exe"; fi; \
		echo "building $(BINARY_NAME) for $$goos/$$goarch..."; \
		GOOS=$$goos GOARCH=$$goarch CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(DATE)" -o "$(BUILD_DIR)/$(BINARY_NAME)-$$goos-$$goarch$$ext" $(MAIN_PATH); \
	done

# ---------------------------------------------------------------------------
# Size measurement: production binaries for the two measured platforms with
# the production flag set. The date stamp is pinned so repeated runs on an
# unchanged tree produce identical byte counts (reproducibility contract in
# specs/010-dependency-policy/contracts/measurement-contract.md). Changing the
# flags or naming here invalidates the recorded baseline in
# .agents/dependency-policy.md — re-record it.
# ---------------------------------------------------------------------------
SIZE_PLATFORMS = linux/amd64 windows/amd64
SIZE_DATE ?= 2000-01-01T00:00:00Z

size:
	@mkdir -p $(BUILD_DIR)
	@for platform in $(SIZE_PLATFORMS); do \
		goos=$${platform%%/*}; \
		goarch=$${platform##*/}; \
		ext=""; \
		if [ "$$goos" = "windows" ]; then ext=".exe"; fi; \
		bin="$(BUILD_DIR)/$(BINARY_NAME).$$goos-$$goarch$$ext"; \
		GOOS=$$goos GOARCH=$$goarch CGO_ENABLED=0 \
			go build -trimpath -ldflags="-s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(SIZE_DATE)" \
			-o "$$bin" $(MAIN_PATH) || exit 1; \
		printf '%s  %s bytes\n' "$$platform" "$$(wc -c < "$$bin")"; \
	done

docker-build:
	docker build --build-arg VERSION=$(VERSION) --build-arg COMMIT=$(COMMIT) --build-arg DATE=$(DATE) -t $(BINARY_NAME) .

clean:
	rm -rf $(BUILD_DIR) $(DIST_DIR)
	rm -f coverage.out

install: build
	cp $(BUILD_DIR)/$(BINARY_NAME) $(shell go env GOPATH)/bin/

run: build
	$(BUILD_DIR)/$(BINARY_NAME) $(ARGS)

# ---------------------------------------------------------------------------
# Release: create a versioned tag and push it to trigger release.yml.
#
# Usage:
#   make release TAG=v1.3.0            # semver tag, recommended
#   make release VERSION=1.3.0         # same, `v` is added automatically
#   make release TAG=v1.3.0-rc1        # pre-release also allowed
#   make release-dry TAG=v1.3.0        # dry run: shows what would happen
#   make release-push-only TAG=v1.3.0  # push an existing local tag
#   make release-latest                # push the most recent local tag
# ---------------------------------------------------------------------------

.PHONY: release release-dry release-push-only release-latest release-check

# Normalise TAG / VERSION: accept either, auto-prefix `v` if missing.
# `release` is the canonical entry point; other targets just call it.
# Only an explicit TAG= or VERSION= selects the release version: the build
# VERSION below is derived from git describe and must not become a tag.
ifneq ($(filter command line environment,$(origin VERSION)),)
TAG ?= $(VERSION)
endif

# Strip a leading `v` for validation, then re-add it — we always use vX.Y.Z.
RELEASE_VER := $(patsubst v%,%,$(TAG))
RELEASE_TAG := v$(RELEASE_VER)

# Semantic version pattern: X.Y.Z with optional -prerelease and +build meta.
# Reject tags like `v1.2`, `1.2.3`, `vX.Y.Z` with spaces, etc.
RELEASE_SEMVER_RE := ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$$

release-check:
ifeq ($(TAG),)
	$(error TAG is required. Usage: make release TAG=vX.Y.Z  or  make release VERSION=X.Y.Z)
endif
	@if ! echo '$(RELEASE_VER)' | grep -Eq '$(RELEASE_SEMVER_RE)'; then \
		echo "Error: '$(RELEASE_TAG)' is not a valid semver tag." >&2; \
		echo "Expected form: vX.Y.Z  (e.g. v1.3.0 or v1.3.0-rc1)." >&2; \
		exit 1; \
	fi
	@if [ -n "$$(git status --porcelain)" ]; then \
		echo "Error: working tree is not clean. Commit or stash first." >&2; \
		git status --short; \
		exit 1; \
	fi
	@if ! git rev-parse --verify HEAD >/dev/null 2>&1; then \
		echo "Error: not a git repository or no commits yet." >&2; \
		exit 1; \
	fi
	@if git show-ref --tags --quiet --verify refs/tags/$(RELEASE_TAG); then \
		echo "Error: tag '$(RELEASE_TAG)' already exists locally." >&2; \
		echo "       delete it with: git tag -d $(RELEASE_TAG)" >&2; \
		exit 1; \
	fi
	@if git ls-remote --exit-code --tags origin $(RELEASE_TAG) >/dev/null 2>&1; then \
		echo "Error: tag '$(RELEASE_TAG)' already exists on origin." >&2; \
		exit 1; \
	fi
	@echo "✓ Will create tag '$(RELEASE_TAG)' on HEAD and push to origin."

release-dry: release-check
	@echo ""
	@echo "Dry run — nothing was pushed."
	@echo "  git tag -a $(RELEASE_TAG) -m 'Release $(RELEASE_TAG)'"
	@echo "  git push origin HEAD $(RELEASE_TAG)"

# The checks run before the tag is created: the CI workflow does not run on
# tags, so a broken commit would never be caught.
release: release-check test lint
	@echo ""
	@printf "Create and push '%s'? [y/N] " "$(RELEASE_TAG)"; \
	read -r ans; \
	case "$$ans" in [yY]|[yY][eE][sS]) ;; *) echo "Aborted."; exit 1 ;; esac
	git tag -a $(RELEASE_TAG) -m "Release $(RELEASE_TAG)"
	git push origin HEAD $(RELEASE_TAG)
	@echo ""
	@echo "✓ Tag pushed. CI will now run release.yml."
	@echo "  https://github.com/Vadiok/launch-maestro-cli/actions"

release-push-only:
ifeq ($(TAG),)
	$(error TAG is required. Usage: make release-push-only TAG=vX.Y.Z)
endif
	@if ! git show-ref --tags --quiet --verify refs/tags/$(RELEASE_TAG); then \
		echo "Error: local tag '$(RELEASE_TAG)' does not exist." >&2; \
		exit 1; \
	fi
	git push origin HEAD $(RELEASE_TAG)

release-latest:
	$(eval LATEST := $(shell git describe --tags --abbrev=0 2>/dev/null))
	@if [ -z "$(LATEST)" ]; then \
		echo "Error: no tags in repository." >&2; \
		exit 1; \
	fi
	$(MAKE) release-push-only TAG=$(LATEST)
