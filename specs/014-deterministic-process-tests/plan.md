# Implementation Plan: Deterministic and Hermetic Process-Test Infrastructure

**Branch**: `014-deterministic-process-tests` | **Date**: 2027-01-02 | **Spec**: [spec.md](./spec.md)

## Summary

Make the process tests deterministic and hermetic (REF-13): consolidate the duplicated
test helpers into a new `internal/testutil` package; replace all global `pkill -f`
pattern kills with PID-scoped assertions; replace fixed-sleep synchronization with
observable conditions (ready-file emitted after signal-trap installation, exit, liveness
change, store state); complete the injection seams for group liveness and lock
acquisition as constructor options; add a termination-matrix table test; document the
helper, seam, and platform-skip patterns in `.agents/testing-standards.md`. No runtime
(production) behavior changes.

## Technical Context

**Language/Version**: Go 1.27.5 (as declared in `go.mod`)

**Primary Dependencies**: standard library only for tests (`os/exec`, `syscall`,
`context`, `sync`); runtime set unchanged (`gopkg.in/yaml.v3`,
`github.com/mattn/go-shellwords`, `golang.org/x/sys`). No new dependencies.

**Storage**: N/A (PID store and file locks are existing mechanisms; tests use
`t.TempDir()`).

**Testing**: Go standard library `testing` package, table-driven tests, `go test -race`.
No testify/gomock (constitution constraint).

**Target Platform**: Linux (primary test platform), cross-compile checks for
linux/darwin/windows amd64+arm64; Unix signal semantics tests use the platform-skip
convention elsewhere.

**Project Type**: CLI tool + internal Go library (`internal/*` packages, public `api/`).

**Performance Goals**: Deterministic test suite — signal-trap and termination suites
pass 10 consecutive repetitions with zero flakes (SC-001); no fixed sleeps shortens or
stabilizes the suite.

**Constraints**: Coverage floors (config ≥90%, launcher ≥80%, logger ≥70%, overall
≥80%); tests must not depend on network or external services; no changes to production
behavior (FR-009).

**Scale/Scope**: `internal/launcher` (9 test files) + `internal/cli` process tests +
`cmd/launch-maestro-cli/main_test.go` oracle synchronization fixes;
`.agents/testing-standards.md`; new `internal/testutil` package.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Notes |
|-----------|--------|-------|
| I. Modular architecture | PASS | New `internal/testutil` is a test-only package; seams are options on existing `internal/launcher` components; no cross-package reach-through. |
| II. English-only artifacts | PASS | All helpers, docs, error strings in English. |
| III. Test-first + coverage gates | PASS | Feature is itself test infrastructure; `-race` green is an explicit success criterion (SC-004). `internal/testutil` gets its own `*_test.go`. |
| IV. Automated quality gates | PASS | No lint config changes; `dupl` (threshold 100) reinforces FR-004 consolidation; `usetesting`, `thelper`, `tparallel` guide helper design. |
| V. DI and explicit state | PASS | Seams follow the existing option pattern (`WithGroupAlive`); helpers take `*testing.T` and explicit options; no package-level mutable globals. |
| VI. Cross-platform portability | PASS | Platform-specific signal/group assertions move behind the documented skip convention; cross-build must stay green (SC-004). |
| VII. Structured observability | PASS | Test-only output; no production logging changes. |
| VIII. Public API stability | PASS | Seams are internal/test-facing, not exported via `api/`. |

No violations → no entries in Complexity Tracking.

## Project Structure

### Documentation (this feature)

```text
specs/014-deterministic-process-tests/
├── plan.md              # This file
├── research.md          # Phase 0 output
├── data-model.md        # Phase 1 output
├── quickstart.md        # Phase 1 output
├── contracts/           # Phase 1 output
└── tasks.md             # Phase 2 output (/speckit.tasks — not created here)
```

### Source Code (repository root)

```text
internal/
├── testutil/                 # NEW: shared test helpers
│   ├── testutil.go           # TrappedProcess start helper, ready-file wait,
│   │                         # PID-scoped liveness/exit assertions, cleanup
│   ├── testutil_test.go      # tests for the helpers themselves
│   └── trapped_process_*.go  # build-tagged trap script variants (unix/windows)
├── launcher/
│   ├── terminate.go          # groupAlive seam already option-injectable
│   ├── pidstore.go           # add exported WithLockAcquisition option for lockFile
│   ├── testhelpers_test.go    # shrinks to thin wrappers over internal/testutil
│   ├── processgroup_linux_test.go  # pattern kills → PID-scoped; matrix table test
│   ├── interrupt_test.go
│   ├── launcher_test.go
│   └── (termination_matrix_test.go  # NEW table test)
├── cli/
│   └── (process-spawning tests migrate to internal/testutil)
cmd/launch-maestro-cli/
└── main_test.go              # fixed sleeps → ready-file sync; assertions unchanged
.agents/testing-standards.md  # helper/seam/platform-skip documentation
```

**Structure Decision**: Single Go module, existing layout. The only new package is
`internal/testutil` (decision recorded in research.md); all other changes are edits to
existing test files plus one new table-test file and two small production-option
additions in `internal/launcher` (option plumbing only, no behavior change — FR-009).

## Complexity Tracking

No constitution violations to justify.
