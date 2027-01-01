# Tasks: Unify Process-Tree Termination (REF-01)

**Input**: Design documents from `/specs/011-unify-termination/`

**Prerequisites**: plan.md (required), spec.md (required), research.md, data-model.md, contracts/termination-component.md

**Tests**: Included — the spec explicitly requires a termination-matrix test (FR-009, SC-002) and mandates that existing regression tests pass unchanged.

**Organization**: Tasks are grouped by user story to enable independent implementation and testing of each story.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (US1, US2, US3)
- Include exact file paths in descriptions

## Path Conventions

- All production code lives in `internal/launcher/` (single Go module, per plan.md structure decision)
- Paths are repository-relative; absolute feature dir: `/home/tvv/Projects/golang/launch-maestro-cli/specs/011-unify-termination/`

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Establish the shared component skeleton and its dependency-injection shape before any protocol logic moves.

- [ ] T001 Create `internal/launcher/terminate.go` with the package doc comment placeholder, the `terminationRequest` struct and its option/injection fields per data-model.md `TerminationRequest` (Name, Entry, Grace, Caller, Done) and `PlatformPrimitives` (recheckStartTime, groupAlive, signalGroup, forceKillGroup, processGone, logger, one-time-warning state) — fields unexported, no protocol logic yet
- [ ] T002 Define the `terminationOutcome` result type in `internal/launcher/terminate.go` covering all per-step outcomes from contracts/termination-component.md §Guarantees (identity withheld, signal failed, group already gone, teardown deadline expired, completed)

**Checkpoint**: Skeleton compiles; `make vet` clean.

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: The single protocol implementation that ALL user stories depend on.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete.

- [ ] T003 Implement the full TerminationProtocol state machine in `internal/launcher/terminate.go` per data-model.md §TerminationProtocol: VERIFY → SIGTERM → GRACE → VERIFIED_SIGKILL → AWAIT_TEARDOWN, with `terminateTree(ctx, req)` as the single entry point; move `signalGroupAfterVerify` from `internal/launcher/pidstore.go` into `terminate.go` as the VERIFY step (shared by both paths today)
- [ ] T004 Implement grace and teardown timing as parameterized constants in `internal/launcher/terminate.go` preserving current observable values per data-model.md §TerminationRequest.Grace and research.md §4: 10 ms group-liveness poll, 2 s teardown deadline, caller-supplied grace (grace zero ⇒ escalate immediately after SIGTERM)
- [ ] T005 Write the doc comment on `terminateTree` in `internal/launcher/terminate.go` as the single documentation site for the protocol (FR-007): ordered steps, grace semantics, escalation, identity re-verification, one-time warning
- [ ] T006 Write termination-matrix tests in `internal/launcher/terminate_test.go` covering the six scenarios from research.md Decision 5 (TERM-ignoring group, leader-exits-first, identity mismatch, grace=0, group-already-gone at escalation, unverified-platform fallback); table-driven, stdlib-only, `TestTerminateTree_<Scenario>` naming per constitution §III
- [ ] T007 Run `go test -race ./internal/launcher/` and confirm the matrix in `internal/launcher/terminate_test.go` passes before any call-site migration

**Checkpoint**: Foundation ready — the shared component exists and is tested in isolation.

---

## Phase 3: User Story 1 — One termination component, all three call sites (Priority: P1) 🎯 MVP

**Goal**: Launch/wait path, health-check probe cleanup, and PID-store stop path all call `terminateTree`; duplicated implementations removed (FR-001, FR-002, FR-005).

**Independent Test**: BUG-01…BUG-05 and BUG-24 regression tests pass unchanged; grep finds grace/escalation logic only in `terminate.go` (SC-001).

### Implementation for User Story 1

- [ ] T008 [US1] Replace the `terminateProcessGroup` / `waitForRemainingGroup` / `escalateProcessGroup` trio in `internal/launcher/launcher.go` with calls to `terminateTree`, preserving the launch-path `done`-channel mode and `healthCheckProbeGrace` per data-model.md `TerminationRequest.Done` and `TerminationRequest.Grace`
- [ ] T009 [US1] Migrate `PIDStore.Stop` in `internal/launcher/pidstore.go` from `terminateTracked`/`waitForStop` to `terminateTree` in polling mode (no Done channel), preserving `StopResult`/`StopAllReport` public shape and the 100 ms stop-phase polling behavior; keep the `WithStartTimeRecheck`/`WithGroupAlive` injection points feeding `TerminationRequest`'s primitive fields
- [ ] T010 [US1] Delete the now-dead `terminateProcessGroup`, `waitForRemainingGroup`, `escalateProcessGroup`, `terminateTracked` and `waitForStop` bodies and their private helpers from `internal/launcher/launcher.go` and `internal/launcher/pidstore.go`; keep `reapExitedLeader`, `warnUnverifiedIdentity` and `logTermination` semantics inside the shared layer
- [ ] T011 [US1] Confirm `runHealthCheck` in `internal/launcher/launcher.go` routes probe cleanup through the same entry point with the same grace and log message ("health check terminated")
- [ ] T012 [US1] Run the full regression suite unmodified: `go test -race ./internal/launcher/ -run 'TestBUG|TestStop|TestInterrupt|TestProcessGroup'`; verify with `git diff --stat` that no BUG regression `*_test.go` changed (SC-002)

**Checkpoint**: One implementation exists; all three call sites use it; regressions green.

---

## Phase 4: User Story 2 — Policy-free platform backends (Priority: P2)

**Goal**: Platform files expose only the four primitives; all policy lives in the platform-independent layer (FR-003, FR-004).

**Independent Test**: `sysproc_*.go` contain no sleeps/timers/retries/grace decisions; `terminate.go` is build-tag-free and compiles for all six GOOS/GOARCH targets (User Story 2 acceptance).

### Implementation for User Story 2

- [ ] T013 [P] [US2] Narrow `internal/launcher/sysproc_unix.go` to the four primitives from contracts/termination-component.md §Platform backend contract (`signalGroup`, `forceKillGroup`, `processGroupAlive`, `processGone`); inline or delete `killProcessGroup`, `terminateProcess`, `killProcessGroupWithWatchdog` wrappers, keeping `os.ErrProcessDone` semantics and the never-signal-a-bare-PID rule
- [ ] T014 [P] [US2] Narrow `internal/launcher/sysproc_windows.go` to the same four primitives, keeping the `windowsProcessOps` test injection and the emulated group semantics from data-model.md §PlatformPrimitives `forceKillGroup`
- [ ] T015 [P] [US2] Verify `internal/launcher/sysproc_linux.go`, `internal/launcher/sysproc_darwin.go`, `internal/launcher/sysproc_otherunix.go` and `internal/launcher/procid_*.go` remain primitive-only (liveness/zombie queries, identity handles); no changes beyond what the narrowing requires
- [ ] T016 [US2] Make `internal/launcher/terminate.go` the only caller of the primitives for termination; update any remaining direct callers in `internal/launcher/launcher.go` and `internal/launcher/pidstore.go` (e.g., liveness checks used by `PruneNotRunning` may keep read-only use of `processGone`/`groupAlive`)
- [ ] T017 [US2] Cross-compile all six targets per constitution §VI: `make cross-build` (linux, darwin, windows × amd64, arm64, `CGO_ENABLED=0`); update the affected `sysproc_*_test.go` files only where they referenced deleted wrappers, without weakening any assertion

**Checkpoint**: Backends are policy-free; a new port inherits the protocol by implementing four functions.

---

## Phase 5: User Story 3 — Cleaner termination semantics (Priority: P3)

**Goal**: Remove the residual delivery-vs-exit conflation and redundant double SIGKILL; keep the pinned-handle fast path (FR-006). Depends on US1 landing first (spec §User Story 3).

**Independent Test**: Grace-window and residual-window tests pass with the removals; the pinned-handle fast path is still exercised (User Story 3 independent test).

### Implementation for User Story 3

- [ ] T018 [US3] Audit the unified protocol in `internal/launcher/terminate.go` for any fixed delivery-vs-exit wait and remove it — per research.md Finding 3 the Unix launch path no longer has a 50 ms wait, so confirm none was reintroduced during migration; leader exit must be observed only via the `Done` channel or `processGroupAlive` polling per data-model.md `TerminationRequest.Done`
- [ ] T019 [US3] Audit the Windows kill path in `internal/launcher/sysproc_windows.go` (taskkill/watchdog) per research.md Finding 3 and quickstart.md §6: remove any redundant second forced kill so exactly one `forceKillGroup` call per escalation issues one verified group SIGKILL (FR-006), with group-already-gone remaining a silent no-op per data-model.md §TerminationProtocol state VERIFIED_SIGKILL
- [ ] T020 [US3] Verify the pinned-handle fast path (`openProcessHandle` + `confirmed` in `internal/launcher/procid_linux.go`, `procid_windows.go`, fallback in `procid_darwin.go`/`procid_other.go`) is preserved end-to-end through `terminateTree`, including the one-time BUG-10 warning on fallback platforms
- [ ] T021 [US3] Re-run the grace-window and residual-window tests: `go test -race ./internal/launcher/`; confirm the README residual-window table still matches implemented behavior and update `README.md` wording only if the audit found a real discrepancy (FR-007)

**Checkpoint**: Protocol is as simple as its doc comment; behavior unchanged.

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Whole-feature gates and documentation.

- [ ] T022 [P] Run the full quality gate: `make fmt && make vet && make test && make lint`; launcher coverage ≥80% (constitution §III)
- [ ] T023 [P] Run the single-implementation audit greps from quickstart.md §3 and fix any hit outside `internal/launcher/terminate.go`
- [ ] T024 Execute the full validation guide in `specs/011-unify-termination/quickstart.md` end-to-end (race suite, unmodified-regression check, cross-builds, E2E spot checks with `/tmp/lm`)
- [ ] T025 Confirm documentation consistency: `AGENTS.md` and `.agents/process-management.md` still describe the stop path accurately; correct any statement contradicting the unified component per constitution §Workflow
- [ ] T026 Review the reviewer checklist `specs/011-unify-termination/checklists/behavior-equivalence.md` — resolve any unchecked ambiguity items (esp. CHK012 ctx-cancellation, CHK021/CHK037 FR-006 vs FR-008) and record decisions in the spec or plan before merge

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — start immediately.
- **Foundational (Phase 2)**: Depends on Phase 1; BLOCKS all user stories.
- **User Story 1 (Phase 3)**: Depends on Phase 2. MVP.
- **User Story 2 (Phase 4)**: Depends on Phase 2; independent of US1 in code but shares `terminate.go`, so run after US1 or on separate branches.
- **User Story 3 (Phase 5)**: Depends on US1 (spec §User Story 3: "depends on Story 1 landing first").
- **Polish (Phase 6)**: Depends on all stories.

### Within Each User Story

- Tests before/with implementation (matrix in Phase 2 is the exception: it precedes migration by design)
- Shared layer before call sites; call sites before dead-code deletion
- Each story's checkpoint is independently verifiable

### Parallel Opportunities

- T001 ∥ T002 (same file, but structurally separable — sequence if in doubt)
- T013 ∥ T014 ∥ T015 (different platform files)
- T022 ∥ T023 ∥ T025 (different verification targets)
- T008 ∥ T009 after Phase 2 (different files: `launcher.go` vs `pidstore.go`)

---

## Parallel Example: User Story 2

```bash
# After Phase 2 completes, launch in parallel (different files):
Task: "Narrow sysproc_unix.go to four primitives"        # T013
Task: "Narrow sysproc_windows.go to four primitives"     # T014
Task: "Verify darwin/linux/otherunix/procid files"       # T015
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Phase 1 + Phase 2 (shared component + matrix tests)
2. Phase 3 (US1: all three call sites unified, duplicates deleted)
3. **STOP and VALIDATE**: unmodified regression suite + single-implementation grep
4. Phases 4–6 follow incrementally

### Incremental Delivery

1. Foundation (terminate.go + tests) → 2. US1 (unification, the core deliverable) → 3. US2 (platform narrowing) → 4. US3 (semantic cleanup) → 5. Polish gates

---

## Notes

- [P] tasks = different files, no dependencies
- [Story] labels map tasks to spec.md user stories for traceability
- Every task that implements a constrained field cites data-model.md: T001/T008/T009/T018 cite `TerminationRequest.Done`, `TerminationRequest.Grace`, `TerminationRequest.Entry`; T014/T019 cite `PlatformPrimitives.forceKillGroup` / `processGone`; T004 cites the timing table
- Verify matrix tests fail (or are written first) before migration where applicable
- Commit after each task or logical group; Conventional Commits required (constitution §IV)
- Avoid: same-file conflicts (terminate.go tasks are sequential), touching BUG regression tests, scope creep into REF-02/REF-03 file splits (spec §Assumptions)
