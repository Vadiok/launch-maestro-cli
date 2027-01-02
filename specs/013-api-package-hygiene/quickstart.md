# Quickstart: Validating the `api` Package Hygiene (REF-11)

Date: 2027-01-02

Runnable validation scenarios proving the feature end-to-end. Implementation
details live in `tasks.md`.

## Prerequisites

- Go 1.27.5 toolchain; golangci-lint v2, gofumpt (via `make` targets)
- Repo root: `make fmt && make vet && make test && make lint` must be green before
  and after the change

## Scenario 1 — No internal symbols in exported docs (SC-001 / FR-001)

```sh
# doc-comment check: must print nothing
grep -h "^[[:space:]]*//" api/api.go | grep "internal/\|config\.Load"
```

Expected: no exported doc comment mentions an `internal/...` path or the internal-only
`config.Load`; manual godoc review (`go doc ./api`, `go doc api.Validate`) confirms
the load/edit/save flow and run contract are described accurately.

## Scenario 2 — Nil configuration returns an error, never panics (SC-002 / FR-003, FR-004)

```sh
go test -race ./api/ -run TestNewRunner_NilConfig -v
```

Expected: pass. The test calls `NewRunner(nil)` and asserts a descriptive error and
a nil runner; happy-path tests (`go test -race ./api/`) stay green with the new
two-return `NewRunner`.

## Scenario 3 — No behavior change to the CLI (FR-006)

```sh
go build ./cmd/launch-maestro-cli && ./launch-maestro-cli --help
```

Expected: identical help/flags/behavior to before the change.

## Scenario 4 — Full quality gates and cross-platform builds (SC-003)

```sh
make test && make lint && make fmt-check
go test -race ./...
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ./...
CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build ./...
```

Expected: all green, all builds compile.

## Scenario 5 — Docs consistency (FR-002, FR-007)

Review `README.md` and `.agents/api-package.md`: examples use the two-return
`NewRunner`; no example or text references internal packages.

Expected: documentation review sign-off (SC-004): a consumer can describe the
load/edit/save flow and run contract purely from the package documentation.
