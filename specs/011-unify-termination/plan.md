# Implementation Plan: Unify Process-Tree Termination (REF-01)

**Branch**: `011-unify-termination` | **Date**: 2027-01-01 | **Spec**: [spec.md](./spec.md)

## Summary

Replace the two divergent process-tree termination implementations — the
launch-path trio (`terminateProcessGroup` / `waitForRemainingGroup` /
`escalateProcessGroup` in `launcher.go`) and the PID-store stop pair
(`terminateTracked` / `waitForStop` in `pidstore.go`) — with a single shared
component in `internal/launcher/terminate.go`. Platform files
(`sysproc_*.go`, `procid_*.go`) are narrowed to four policy-free primitives
(signal group, force-kill group, group alive, process gone); all grace
timing, escalation and identity re-verification policy moves into the
platform-independent layer, documented in one doc comment. The change is
behavior-preserving: all BUG-01…BUG-05 / BUG-24 regression tests and the
termination matrix must pass unchanged.

## Technical Context

**Language/Version**: Go 1.27.5 (as declared in `go.mod`)

**Primary Dependencies**: `gopkg.in/yaml.v3`, `github.com/mattn/go-shellwords`,
`golang.org/x/sys` (the only three approved runtime modules; no new ones needed)

**Storage**: PID store JSON file (atomic write, `0600`); unchanged by this feature

**Testing**: standard library `testing` only, colocated `*_test.go`,
table-driven, `go test -race ./...`; no testify/gomock

**Target Platform**: Linux, macOS, Windows (amd64/arm64 cross-builds,
`CGO_ENABLED=0`); protocol tests run on Unix, Windows validated via
cross-compilation until FEA-01

**Project Type**: Go CLI tool with a small public `api/` package

**Performance Goals**: N/A (behavior-preserving refactor); existing timing
guarantees (grace windows, 2 s teardown wait, 10 ms group-liveness polling,
100 ms stop-phase polling) must remain identical

**Constraints**: behavior-preserving (exit codes, messages, residual-window
table unchanged); no new dependencies; no deprecated wrappers; single
documentation site for the protocol

**Scale/Scope**: ~5 files touched in `internal/launcher` plus call sites in
`launcher.go`, `pidstore.go` and tests; no changes outside the launcher package
except possibly README clarification

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Notes |
|---|---|---|
| I. Modular Architecture | PASS | New `terminate.go` lives in `internal/launcher`; pidstore calls the launcher-level component through exported API (same package, so no cross-package reach) |
| II. English-Only Artifacts | PASS | All new comments/messages in English |
| III. Test-First Development & Coverage | PASS | No behavior change → existing tests are the spec; new component keeps launcher ≥80% coverage; race-clean |
| IV. Automated Quality Gates | PASS | `make fmt && make vet && make test && make lint` gate; gofumpt/goimports; no lint set changes |
| V. Dependency Injection & Explicit State | PASS | Component takes explicit deps (identity recheck, liveness probe, signal fns) — already the `WithGroupAlive`/`WithStartTimeRecheck` pattern; no globals added |
| VI. Cross-Platform Portability | PASS | Policy confined to build-tag-free `terminate.go`; platform files keep build tags; cross-builds must compile |
| VII. Structured Observability | PASS | Logging via `*slog.Logger` attributes (`name`, `pid`, `error`); no fmt.Println; no `env` values logged |
| VIII. Public API Stability & SemVer | PASS | `api/` surface unchanged (behavior-preserving); internal signatures may change per spec assumptions |

**Verdict**: PASS — no violations, no Complexity Tracking entries needed.

## Project Structure

### Documentation (this feature)

```text
specs/011-unify-termination/
├── plan.md              # This file
├── research.md          # Phase 0 output
├── data-model.md        # Phase 1 output
├── quickstart.md        # Phase 1 output
├── contracts/           # Phase 1 output
│   └── termination-component.md
└── tasks.md             # Phase 2 output (/speckit.tasks — NOT created here)
```

### Source Code (repository root)

```text
internal/launcher/
├── terminate.go            # NEW: single shared termination component (policy layer)
├── terminate_test.go       # NEW: termination-matrix tests for the shared component
├── launcher.go             # MODIFIED: waitForCommand / runHealthCheck call the shared entry point
├── pidstore.go             # MODIFIED: Stop / StopAll delegate to the shared entry point
├── sysproc_unix.go         # MODIFIED: narrows to policy-free primitives
├── sysproc_windows.go      # MODIFIED: narrows to policy-free primitives
├── sysproc_darwin.go       # MODIFIED (group-liveness primitive only)
├── sysproc_linux.go        # MODIFIED (group-liveness primitive only)
├── sysproc_otherunix.go    # MODIFIED (group-liveness primitive only)
└── procid_*.go             # UNCHANGED (identity verification, pinned handles)

api/                        # UNCHANGED (behavior-preserving)
README.md                   # VERIFY: residual-window table still accurate
```

**Structure Decision**: Single-project layout already in place; the feature adds
one new file (`terminate.go`) in `internal/launcher` per the REFACTORING.md
REF-01 recommendation. No new packages, no new build tags, no directory moves
(those belong to REF-02/REF-03).

## Complexity Tracking

No violations to justify.
