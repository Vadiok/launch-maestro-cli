# Implementation Plan: CLI Structure Refactor (REF-08, REF-09, REF-10)

**Branch**: `012-cli-structure-refactor` | **Date**: 2027-01-02 | **Spec**: [spec.md](./spec.md)

## Summary

Refactor the ~989-line `cmd/launch-maestro-cli/main.go` into a new `internal/cli` package with one file per subcommand, replace `buildCommand`'s 11 positional parameters with a single descriptive struct (duration/env parsing grouped as struct methods), and consolidate error classification into one `classify(err) → exitCode` function with a documented usage/operational/interruption exit-code contract. Strictly behavior-preserving: the user-visible flag contract, dispatch map, output streams, and exit codes must not change; all existing CLI tests pass unmodified.

## Technical Context

**Language/Version**: Go 1.27.5 (declared in `go.mod`)

**Primary Dependencies**: stdlib `flag` package only for CLI wiring; existing runtime deps unchanged (`gopkg.in/yaml.v3`, `github.com/mattn/go-shellwords`, `golang.org/x/sys`). No new dependencies (FR-012).

**Storage**: N/A (filesystem YAML config and `.pids.json` handled by `internal/config` / `internal/launcher`; unchanged)

**Testing**: stdlib `testing`, table-driven, colocated `*_test.go` under `internal/cli`; race detector required; existing `main_test.go` (1997 lines, package `main`) serves as the behavioral oracle and must pass without modification (initially via package-level re-exports in `cmd/launch-maestro-cli`, see research.md).

**Target Platform**: linux, darwin, windows (amd64, arm64), `CGO_ENABLED=0`

**Project Type**: CLI tool (Go)

**Performance Goals**: N/A (pure structural refactor; startup cost unchanged)

**Constraints**: behavior-preserving (FR-011); no new runtime deps (FR-012); no single CLI source file over ~400 lines (SC-002); `make fmt && make vet && make test && make lint` plus `-race` green (SC-001); coverage floors apply (config 90%, launcher 80%, logger 70%, overall 80%).

**Scale/Scope**: ~990-line `main.go` + ~2000-line `main_test.go`; 10 subcommands (init, add, remove, stop, stop-all, list, status, validate, version, run); one `internal/cli` package of ~10 subcommand files + shared helpers.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Notes |
|---|---|---|
| I. Modular Architecture | **Violation (justified)** | Constitution lists `cmd/launch-maestro-cli` as the flag-parsing/wiring package. This feature adds `internal/cli` (subcommands, flags, helpers, classification), leaving `cmd` a thin entry point. Justified in Complexity Tracking below; principle I MUST be amended in the same change per Governance rules. |
| II. English-Only Artifacts | Pass | All new code/comments/errors in English. |
| III. Test-First & Coverage | Pass | Behavior pinned by existing tests (oracle); new `internal/cli` test file required for the new package; race detector; stdlib-only tests. |
| IV. Automated Quality Gates | Pass | `make fmt/vet/test/lint`, `fmt-check`, cross-build unchanged. |
| V. Dependency Injection & Explicit State | Pass | No new package-level mutable globals; explicit state passing preserved; one shared classify function is a pure function, not a singleton. |
| VI. Cross-Platform Portability | Pass | Split is platform-neutral; `sysproc_*` build-tagged files untouched; `make cross-build` must stay green (SC-006). |
| VII. Structured Observability | Pass | No new output paths; logging stays via `internal/logger`; env values never logged. |
| VIII. Public API Stability | Pass | `api/` untouched; flag contract and config schema unchanged this phase. |

**Verdict**: One justified violation (principle I package list extension). Not a gate failure — recorded in Complexity Tracking and paired with a constitution amendment task.

## Project Structure

### Documentation (this feature)

```text
specs/012-cli-structure-refactor/
├── plan.md              # This file
├── research.md          # Phase 0 output
├── data-model.md        # Phase 1 output
├── quickstart.md        # Phase 1 output
├── contracts/
│   ├── cli-command-schema.md   # Phase 1 output: subcommand/flag contract
│   └── error-taxonomy.md       # Phase 1 output: exit-code contract
└── tasks.md             # Phase 2 output (NOT created by /speckit.plan)
```

### Source Code (repository root)

```text
cmd/launch-maestro-cli/
├── main.go                    # main() entry point + minimal wiring only (thin)
└── main_test.go               # existing behavioral oracle (unmodified)

internal/cli/
├── cli.go                     # package doc: subcommand registry, dispatch map, Run entry
├── classify.go                # classify(err) → exitCode; exit-code contract doc; sentinel catalogue
├── flags.go                   # shared flag-registration helpers
├── paths.go                   # PID-store path helper (single construction site)
├── table.go                   # ragged-row-safe table rendering
├── env.go                     # parseEnv / parseStringList / duration helpers (shared)
├── init.go, add.go, remove.go, stop.go, stop_all.go,
│   list.go, status.go, validate.go, version.go, run.go
└── *_test.go                  # new tests for classify, paths, table, struct helpers

internal/config/   # unchanged
internal/launcher/ # unchanged
internal/logger/   # unchanged
api/               # unchanged
```

**Structure Decision**: Single-project layout; new `internal/cli` package per the clarification (Option B in spec). `cmd/launch-maestro-cli` keeps `main()` and a thin adapter so the existing `main_test.go` oracle passes unmodified.

## Complexity Tracking

> **Fill ONLY if Constitution Check has violations that must be justified**

| Violation | Why Needed | Simpler Alternative Rejected Because |
|-----------|------------|-------------------------------------|
| Principle I: new `internal/cli` package beyond the four listed | A ~989-line monolithic `main.go` is the structural blocker for FEA-20 (flag-library migration) and every future CLI change; per-subcommand isolation with isolated flag registration is the explicit goal of REF-10 | Keeping everything in `cmd/launch-maestro-cli` leaves one merge-conflict surface and forces contributors to parse the whole file per change; the spec clarification (session 2027-01-02) explicitly chose the new `internal/cli` package. Constitution principle I will be amended in the same change per the Governance amendment procedure. |
