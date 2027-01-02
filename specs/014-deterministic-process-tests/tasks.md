# Tasks: Deterministic and Hermetic Process-Test Infrastructure

**Input**: Design documents from `/specs/014-deterministic-process-tests/` (plan.md, spec.md, research.md, data-model.md, contracts/, quickstart.md)

**Tests**: This feature IS test infrastructure; the implementation tasks below are test-code tasks, and each ships with the assertions it introduces. Production changes are limited to option plumbing (FR-009).

**Organization**: Tasks grouped by user story; `internal/testutil` creation is Foundational because every story consumes it.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (US1, US2, US3)
- All paths are repository-relative

---

## Phase 1: Setup

**Purpose**: Confirm a green baseline before touching tests

- [x] T001 Run baseline gates and record results: `make fmt vet test lint` from repo root; capture coverage snapshot (`go test -cover ./...`) as the pre-change reference for FR-009

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: The shared `internal/testutil` package every story consumes

- [X] T002 [P] Create `internal/testutil/testutil.go`: `StartTrappedProcess(t, script, opts...) *TrappedProcess` implementing the contract in `contracts/testutil-api.md`; `TrappedProcess` carries PID/PGID/ReadyFile/Cleanup per `data-model.md` §TrappedProcess; `TrappedProcess.ReadyFile` MUST be created by the child strictly after trap installation, and the wait MUST fail the test after the option-overridable 10s default (`data-model.md` §TrappedProcess timeout; `TrappedProcess.Cleanup` MUST kill exactly the created PID/group via `t.Cleanup`)
- [X] T003 [P] Add options and waits to `internal/testutil/testutil.go`: `WithTimeout`, `WithContext`, `WaitForReadyFile`, `WaitForStoreEntry`, `AssertStoreEntryAbsent`, and PID-scoped `Alive`/`WaitForGone`/`Kill` per `contracts/testutil-api.md`; all waits poll on observable conditions with a stated failure message — never a bare fixed sleep as the sync gate (`data-model.md` §PID-scoped assertion)
- [X] T004 [P] Add build-tagged trap-script plumbing `internal/testutil/trapped_process_unix.go` + `trapped_process_windows.go` (script template that traps then touches the ready-file; group setup per platform), mirroring the launcher's build-tag convention
- [X] T005 [P] Write `internal/testutil/testutil_test.go`: table-driven tests `TestStartTrappedProcess_ReadyFileCreated`, `TestStartTrappedProcess_TimeoutFails`, `TestTrappedProcess_KillScopedToPID`, `TestWaitForStoreEntry_*` using `t.TempDir()`; tests must pass under `-race` (constitution §III)
- [X] T006 Run `make fmt vet lint` and confirm `internal/testutil` passes all gates; `go test -race ./internal/testutil/` green

**Checkpoint**: Shared helper package ready — user story work can begin

---

## Phase 3: User Story 1 — Trusted green test suite (Priority: P1) 🎯 MVP

**Goal**: Signal, termination, and CLI process tests synchronize on readiness markers, assert by PID only, and contain no global pattern kills or fixed sleeps.

**Independent Test**: `go test -race ./internal/launcher/ ./internal/cli/ ./cmd/launch-maestro-cli/` green; hermeticity scan in `quickstart.md` §3 finds no `pkill`/`pgrep` and no sleep-gated startup sync.

### Implementation for User Story 1

- [X] T007 [P] [US1] Migrate `internal/launcher/processgroup_linux_test.go`: replace all `runShellCommand("pkill …")` pattern kills (lines 63, 119, 176, 196, 201, 243, 248, 325, 327) with `testutil.TrappedProcess` handles and PID-scoped cleanup/assertions (`data-model.md` §PID-scoped assertion: never a name/cmdline pattern)
- [X] T008 [P] [US1] Migrate `internal/launcher/interrupt_test.go` and `sysproc_test.go`: replace startup fixed sleeps with `StartTrappedProcess`/`WaitForReadyFile` synchronization (FR-001, FR-003)
- [X] T009 [P] [US1] Migrate fixed sleeps in `internal/launcher/launcher_test.go` (lines 185, 777, 1024, 1399, 1934, 2002): each becomes an observable-condition wait (exit, store entry, liveness change) via `internal/testutil`
- [X] T010 [P] [US1] Migrate `cmd/launch-maestro-cli/main_test.go` sleep sites (lines 361, 1741–1744): adopt ready-file synchronization while keeping every assertion and scenario unchanged (research.md §D7; FR-009 outcomes unchanged)
- [X] T011 [P] [US1] Apply the platform-skip convention to Unix-only signal tests in `internal/launcher` (uniform `t.Skipf` message; build tags where semantics demand) per FR-007
- [X] T012 [US1] Verify US1: run `go test -race -count=10 ./internal/launcher/ ./internal/cli/ ./cmd/launch-maestro-cli/`; record 10×-green evidence for the PR (SC-001)

**Checkpoint**: Signal/termination suites deterministic and hermetic on their own

---

## Phase 4: User Story 2 — One shared helper, no drift (Priority: P2)

**Goal**: Every duplicated helper body is consolidated into `internal/testutil`; the patterns are documented so new tests reuse them.

**Independent Test**: `golangci-lint run --disable-all --enable dupl ./internal/...` reports no duplicated test-helper bodies (SC-003); a new test written with only shared helpers needs zero new helper code.

### Implementation for User Story 2

- [X] T013 [US2] Collapse `internal/launcher/testhelpers_test.go` into thin wrappers (or direct calls) over `internal/testutil`: `waitForProcessGone`, `waitForGroupGone`, `waitForReadyFile`, `waitForStoreEntry`, `waitForLaunchStart`, `killTestProcess`, `readFileOrFail`, `assertStoreEntryAbsent`, `newShortGracePIDStore` — one implementation each (FR-004)
- [X] T014 [P] [US2] Sweep `internal/cli` test files for local helper duplicates (process spawn, wait, kill patterns) and migrate them to `internal/testutil`
- [X] T015 [P] [US2] Document helper patterns in `.agents/testing-standards.md`: when to use ready-file synchronization, how to assert on PIDs, the prohibition on pattern kills and fixed-sleep sync, and the platform-skip convention (FR-007, FR-008)
- [X] T016 [US2] Verify US2: run the SC-002/SC-003 scans from `quickstart.md` §3–§4; both clean

**Checkpoint**: Single source of truth for every sync/assert pattern

---

## Phase 5: User Story 3 — Injectable liveness and lock behavior (Priority: P3)

**Goal**: Failure paths (group survives SIGTERM; lock acquisition fails or is cancelled) are exercised through documented seams, plus the termination-matrix table test.

**Independent Test**: `go test -race -run 'TerminationMatrix|LockAcquisition|Escalation' ./internal/launcher/` passes using injected behavior only (SC-005).

### Implementation for User Story 3

- [X] T017 [US3] Add exported `WithLockAcquisition` option wiring the existing `PIDStore.lockFile` field in `internal/launcher/pidstore.go` (default stays `acquireFileLock`; no behavior change) per `contracts/launcher-seams.md`; signature `func(ctx context.Context, path string) (*os.File, error)` per `data-model.md` §Lock-acquisition seam
- [X] T018 [P] [US3] Write seam-driven lock tests in `internal/launcher/pidstore_test.go`: inject acquisition error → warn-and-continue launch path; inject cancelled context → interrupted/abort path; assert via captured logger (FR-005b)
- [X] T019 [P] [US3] Write group-liveness escalation tests in `internal/launcher/terminate_test.go` (or new file): inject "still alive" via `WithGroupAlive`/`TerminateOptions.groupAlive` so the force-kill escalation branch (terminate.go:351–363) runs without a stubborn real process (FR-005a)
- [X] T020 [US3] Create `internal/launcher/termination_matrix_test.go`: table test with rows {trap, exitWithinGrace, groupTearsDown, expectEscalation, expectStoreRemoved} covering FR-006's documented combinations as data rows
- [X] T021 [US3] Verify US3: seam tests green under `-race`; confirm default-path regression suites unchanged (FR-009) vs the T001 baseline

**Checkpoint**: All failure paths testable deterministically through seams

---

## Phase 6: Polish & Cross-Cutting Concerns

- [X] T022 [P] Update `AGENTS.md` testing pointers if package layout wording changed (constitution: docs updated in the same change)
- [X] T023 Run the full validation loop from `specs/014-deterministic-process-tests/quickstart.md` (gates, hermeticity scan, dedup, 10× determinism, cross-build `make cross-build`)
- [X] T024 Confirm coverage floors still hold (`config` ≥90%, `launcher` ≥80%, overall ≥80%) and `govulncheck` clean; commit evidence to PR description

---

## Dependencies & Execution Order

### Phase Dependencies

- **Phase 1**: none (baseline snapshot)
- **Phase 2 (T002–T006)**: blocks ALL user stories — the helper package is the shared substrate
- **Phase 3 (US1)**: after Phase 2; independent of US2/US3
- **Phase 4 (US2)**: after Phase 2; T13 touches `testhelpers_test.go`, which US1's T7–T9 also touch — run US1 before US2 sequentially, or agree file ownership first
- **Phase 5 (US3)**: after Phase 2; parallelizable with US1/US2 (different files: pidstore/terminate/matrix vs test files) except T17–T19 touch `pidstore.go`/`pidstore_test.go`, which US1's T9 does not modify
- **Phase 6**: after all stories

### Within Each User Story

- Seam option (T17) before its tests (T18–T19)
- Matrix test (T20) after both seams exist (T18, T19)
- Verification task last in each phase

### Parallel Opportunities

- T002–T005: parallel (distinct files within `internal/testutil`)
- T007–T011: parallel across distinct test files
- T013, T014, T015: parallel (US2 distinct files)
- T18, T19: parallel after T17

---

## Parallel Example: User Story 1

```bash
Task: "Migrate processgroup_linux_test.go pattern kills"   # internal/launcher/processgroup_linux_test.go
Task: "Migrate interrupt/sysproc startup sleeps"            # internal/launcher/interrupt_test.go, sysproc_test.go
Task: "Migrate main_test.go oracle sleeps"                  # cmd/launch-maestro-cli/main_test.go
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Phase 1 baseline → Phase 2 `internal/testutil`
2. Phase 3 US1 migration → validate with 10× determinism run
3. Stop here if only the flake/hermeticity fix is needed — the suite is already trustworthy

### Incremental Delivery

1. US1: deterministic, hermetic signal/termination suites (MVP)
2. US2: consolidation + documentation — future tests inherit the guarantees
3. US3: seam-driven failure paths + termination matrix
4. Polish: full quickstart validation, coverage floors, PR evidence

### Field-constraint citations

- `TrappedProcess.ReadyFile` (created strictly after trap) → T002 (`data-model.md`)
- `TrappedProcess` 10s overridable, context-cancellable timeout → T002 (spec §FR-001, Clarifications)
- `TrappedProcess.Cleanup` PID-scoped kill on failure paths → T002/T007 (`data-model.md`)
- PID-scoped assertion invariant (no pattern lookup) → T003, T007, T014
- Lock seam signature + injection behaviors (error → warn-continue; ctx cancel → abort) → T017–T018 (`data-model.md` §Lock-acquisition seam, `contracts/launcher-seams.md`)
- Termination-matrix row dimensions → T020 (`data-model.md` §Termination matrix)

---

## Notes

- [P] tasks = different files, no dependencies
- Commit after each task or logical group; Conventional Commits
- T001 baseline evidence is the FR-009 reference — keep it in the PR
- No new dependencies; stdlib only (constitution constraint)
