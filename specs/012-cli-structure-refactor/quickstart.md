# Quickstart: Validate the CLI Structure Refactor

Date: 2027-01-02 | Status: Phase 1 design

This is a run/verification guide for the refactored CLI. Implementation details live in `tasks.md` (Phase 2).

## Prerequisites

- Go toolchain matching `go.mod` (1.27.x); `golangci-lint` v2, `gofumpt`, `goimports`, `gci` available.
- A POSIX shell for the manual passes (Windows passes run under PowerShell/cmd equivalently; cross-build check below covers compilation).

## Build

```bash
go build ./...
make cross-build   # linux, darwin, windows × amd64, arm64, CGO_ENABLED=0 — SC-006
```

Expected: all targets compile; no build-configuration changes.

## Automated validation (primary — the behavioral oracle)

```bash
make fmt-check && make vet
go test -race ./...
make lint
go test -race -coverprofile=coverage.out ./...
```

Expected outcomes:

- The existing `cmd/launch-maestro-cli/main_test.go` (1997 lines) runs **unmodified** and passes — this is the definition of identical behavior for this phase (SC-001, FR-011).
- New `internal/cli` tests cover `Classify`, `pidStorePath`, table rendering (incl. ragged rows), and the `commandSpec` helpers; race detector clean; coverage floors hold (config ≥90%, launcher ≥80%, logger ≥70%, overall ≥80%).

## Structural spot-checks (SC-002, SC-003, SC-004)

```bash
wc -l cmd/launch-maestro-cli/main.go internal/cli/*.go   # no CLI file over ~400 lines; main.go wiring-only
grep -rn '"\.pids\.json"' cmd internal                  # exactly one construction site: internal/cli/paths.go
grep -rn 'Error()\|err.Error()' internal/cli/classify.go # classification uses errors.Is/As only, no message sniffing
```

Expected: `main.go` contains `main()` + thin delegation; one PID-path helper; one classification function; `buildCommand(spec)` takes ≤2 parameters.

## Manual behavior pass (exit-code contract)

Using a scratch directory, compare against the documented README exit-code table and [contracts/error-taxonomy.md](contracts/error-taxonomy.md):

1. Success: `launch-maestro-cli -config t.yaml init` (fresh dir) → config created, exit 0.
2. Usage: `launch-maestro-cli bogus-subcommand` → `Error: ...` on stderr, exit 2. Same for a bad flag (`--nope`) and an invalid `-delay` value on `add`.
3. Operational: point `-config` at a missing file and run `validate` → exit 1.
4. Help: `-version` → version on stdout, exit 0.

Each documented exit code (0, 1, 2) must be exercised by tests (SC-005) — the manual pass is a sanity double-check, and README's exit-code table must match implementation.

## Documentation consistency

- README requires no behavioral change; verify its exit-code table still matches (FR-004).
- `AGENTS.md` package list and `.agents/*.md` updated for the new `internal/cli` package; constitution principle I amended in the same change (see plan.md Complexity Tracking).
