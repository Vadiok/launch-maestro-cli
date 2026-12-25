# Implementation Plan: Process-signal and launcher-runtime safety

**Branch**: `007-process-signal-safety` | **Date**: 2026-12-25 | **Spec**: [spec.md](./spec.md)

**Note**: This template is filled in by the `/speckit.plan` command; its definition describes the execution workflow.

## Summary

Fix six process-signal and launcher-runtime safety defects across tracks A and B from `.agents/to-do/BUGS.md`:

- **Track A (fix/pidstore-safety)**: Stop-path safety. Re-verify process identity before any signal by bare identifier (FR-001–FR-007). Make tracking entry removal conditional on the entry still matching the stopped instance (FR-004–FR-006). Document per-platform residual windows.
- **Track B (fix/launcher-runtime)**: Launch-path safety. Kill the whole process group/tree on timeout or interrupt, not only the started process (FR-008–FR-011). Redact argument values and command lines at default log level (FR-012). Report deadline cause vs cancellation cause accurately (FR-014). Fix case-insensitive environment variable override on Windows (FR-015).

All six defects were confirmed as real against the code on `main`. No claims were rejected.

## Technical Context

**Language/Version**: Go 1.27.5 (declared in `go.mod`)

**Primary Dependencies**: `gopkg.in/yaml.v3` v3.0.1 (YAML parsing), `github.com/mattn/go-shellwords` v1.0.17 (argument splitting), `golang.org/x/sys` v0.51.0 (OS-specific syscall access). Tests use the standard library only.

**Storage**: JSON tracking file (PID store) persisted atomically via temp-file-plus-rename with `0600` permissions. No database. Tracking file format is unchanged.

**Testing**: Go standard library testing (`testing` package), table-driven tests where applicable, named `Test<Function>_<Scenario>`. Run under race detector (`go test -race ./...`). Coverage floors: `config` ≥90%, `launcher` ≥80%, `logger` ≥70%, project overall ≥80%.

**Target Platform**: Linux, macOS, Windows on amd64 and arm64, `CGO_ENABLED=0`. Platform-specific behavior lives in build-tagged files (`sysproc_*.go`, `procid_*.go`, `shell_*.go`).

**Project Type**: CLI (single-operator command-line tool)

**Performance Goals**: Not numerically quantified in the spec. Parallel command execution via `sync.WaitGroup`; stop concurrency capped at 8 (`maxStopConcurrency`). Stop grace period is 10s for detached processes, 5s for non-detached commands.

**Constraints**: Approved runtime dependency set is exactly the three `go.mod` modules; no new YAML implementation; no `testify`/`gomock`; configuration files written atomically with `0600`; secret values (env) never logged; all comments/docs/error messages in English; defaults `detach: true`, `shell: false` preserved; unknown YAML fields rejected; Conventional Commits required.

**Scale/Scope**: Single-operator CLI tool. Six defects scoped to tracks A and B only. Tracks C–F out of scope.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Constitution Principle | Status | Evidence |
|---|---|---|
| I. Modular Architecture | Pass | Changes confined to `internal/launcher/` (stop/launch paths, PID store, platform-specific signaling). No cross-package reach; `api/` remains the only public surface. |
| II. English-Only Artifacts | Pass | All error messages, log messages, and comments in English. |
| III. Test-First Development and Coverage Gates | Pass | New behavior will ship with `*_test.go` table-driven tests in the same package, passing under `go test -race ./...`. |
| IV. Automated Quality Gates | Pass | `make fmt && make vet && make test && make lint` must pass; `.golangci.yml` v2 schema targets `run.go: "1.27"`; `golangci-lint run` reports no formatter findings. |
| V. Dependency Injection and Explicit State | Pass | No new package-level mutable globals; `sync.Mutex` for shared state, `sync.WaitGroup` for parallel execution, error channel for collection, `context.Context` for cancellation/timeouts. |
| VI. Cross-Platform Portability | Pass | Platform-specific process-group setup, signaling, and shell invocation in build-tagged files; `make cross-build` must succeed for linux/darwin/windows amd64/arm64. |
| VII. Structured Observability | Pass | All logging through `internal/logger` + `log/slog`, JSON on stderr, structured key/value attributes (`name`, `pid`, `error`); `env` values never written to logs. |
| VIII. Public API Stability and Semantic Versioning | Pass | No changes to `api/` exported surface; YAML config schema unchanged (defaults preserved); breaking API changes require MAJOR bump. |

**Gate result**: PASS. No violations. No complexity tracking needed.

## Project Structure

### Documentation (this feature)

```text
specs/007-process-signal-safety/
├── plan.md              # This file (/speckit.plan command output)
├── research.md          # Phase 0 output (/speckit.plan command)
├── data-model.md        # Phase 1 output (/speckit.plan command)
├── quickstart.md        # Phase 1 output (/speckit.plan command)
├── contracts/           # Phase 1 output (/speckit.plan command)
└── tasks.md             # Phase 2 output (/speckit.tasks command - NOT created by /speckit.plan)
```

### Source Code (repository root)

```text
internal/
├── config/
│   ├── config.go          # Configuration loading/validation (unchanged)
│   ├── env.go             # Environment variable expansion (unchanged)
│   ├── durations.go       # Duration parsing (unchanged)
│   └── shell.go           # Shell invocation (unchanged)
├── launcher/
│   ├── launcher.go        # Command execution, dependency handling, stop/escalation (MODIFIED: tracks B)
│   ├── pidstore.go        # PID tracking, identity re-verification, conditional removal (MODIFIED: tracks A)
│   ├── procid_*.go        # Process instance pinning per platform (MODIFIED/NEW as needed)
│   ├── sysproc_*.go       # Process-group setup per platform (MODIFIED/NEW as needed)
│   ├── shell_*.go         # Shell command line per platform (unchanged)
│   ├── filelock_*.go      # Advisory file locking (unchanged)
│   ├── *_test.go          # Existing + new tests (MODIFIED/ADDED)
├── logger/
│   ├── logger.go          # Structured logging (unchanged)
│   └── logger_test.go     (unchanged)
cmd/
└── launch-maestro-cli/
    ├── main.go            # CLI entry point (unchanged)
    └── main_test.go       (unchanged)
api/
└── api.go                 # Public API surface (unchanged)
```

**Structure Decision**: Existing modular package layout (Option 1: single project). Changes are confined to `internal/launcher/` for both tracks A and B. No new packages, no `api/` changes, no config schema changes.

## Complexity Tracking

> **Fill ONLY if Constitution Check has violations that must be justified**

None. The Constitution Check passes with no violations, so this section is not applicable.

---

## Phase 0: Outline & Research

**Prerequisites:** Constitution Check passed.

1. **Extract unknowns from Technical Context**: All items are filled; no NEEDS CLARIFICATION remains. The spec was validated in `/speckit.clarify` with zero questions asked — all ambiguity categories assessed as Clear or low-impact/N/A.

2. **Research tasks**:
   - Process instance pinning APIs per platform (`golang.org/x/sys` process handle on Windows, `/proc` on Linux, `proc_pid` on macOS)
   - Process group signaling semantics per platform (Unix process groups vs Windows job objects/process trees)
   - Best practices for redacted logging of command arguments at default vs verbose levels

3. **Consolidate findings** in `research.md` with Decision / Rationale / Alternatives considered for each item.

**Output**: `research.md` with all technical decisions documented.

---

## Phase 1: Design & Contracts

**Prerequisites:** `research.md` complete.

1. **Extract entities from feature spec** → `data-model.md`:
   - **Tracked entry**: command name → process identifier + process instance identity (PID + start time). Concurrent read/replace/remove.
   - **Pinned instance**: platform-level handle binding a signal to one process instance.
   - **Process group / process tree**: set of processes a single command launches; termination unit.
   - **Stop outcome**: stopped / gone / left untouched — operator-visible verdict.
   - Validation rules from FR-001–FR-015 (identity re-verification, conditional removal, group kill, redaction, deadline cause, env override).
   - State transitions: tracked → stopping → stopped/gone/left untouched.

2. **Define interface contracts** → `/contracts/`:
   - This project is a CLI tool with no external API consumers beyond its own `api/` package. The `api/` package surface is unchanged. No new external contracts required. Skip `/contracts/` generation (project is not a library with external interface consumers beyond the existing public `api/`).

3. **Create quickstart validation guide** → `quickstart.md`:
   - Document runnable validation scenarios proving each FR works end-to-end.
   - Reference contracts and data model; no full implementation code.

**Output**: `data-model.md`, `quickstart.md` (no `/contracts/` — CLI tool, no external interface consumers).

---

## Re-evaluate Constitution Check post-design

The design introduces no new packages, no API changes, no config schema changes, no new dependencies. All Constitution Check principles remain satisfied. No violations, no complexity tracking needed.

---

## Extension Hooks (post-plan)

`.specify/extensions.yml` does not exist — no post-plan hooks to dispatch.

## Completion Report

- **Branch**: `007-process-signal-safety`
- **IMPL_PLAN path**: `specs/007-process-signal-safety/plan.md`
- **FEATURE_DIR**: `specs/007-process-signal-safety`
- **Generated artifacts**: plan.md (this file). research.md, data-model.md, quickstart.md to be generated in Phases 0 and 1.
- **Constitution Check**: PASS (no violations)
- **Suggested next command**: Proceed to Phase 0 — generate `research.md` to resolve any remaining technical decisions.
