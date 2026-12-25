## Convergence Findings
| ID | Gap Type | Severity | Source | Evidence | Remaining Work |
|----|----------|----------|--------|----------|----------------|
| F1 | partial | MEDIUM | FR-015 |   function always uses case-insensitive dedup () and filtering (), regardless of platform. On Linux/macOS this incorrectly treats  and  as the same key, violating FR-015 scenario 4 which requires case-sensitive platforms to preserve current behavior. | Fix  to only apply case-insensitive deduplication/filtering on Windows; on case-sensitive platforms (Linux, macOS) use exact string matching |

**Summary metrics:**

- Requirements / acceptance criteria checked: 15 (FR-001 through FR-015)
- Plan decisions checked: 1 (FR-015 Windows case-insensitive env dedup)
- Constitution principles checked: 8 (all passed)
- Findings by gap type: missing: 0, partial: 1, contradicts: 0, unrequested: 0
- Findings by severity: CRITICAL: 0, HIGH: 0, MEDIUM: 1, LOW: 0>
---
description: "Task list for Process-signal and launcher-runtime safety (007-process-signal-safety)"
---

# Tasks: Process-signal and launcher-runtime safety

**Input**: Design documents from `/specs/007-process-signal-safety/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, quickstart.md

**Tests**: Test tasks are included because the Launch Maestro Constitution (Principle III: Test-First Development) requires every new or changed behavior to ship with `*_test.go` table-driven tests in the same package.

**Organization**: Tasks are grouped by user story to enable independent implementation and testing of each story.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (e.g., US1, US2, US3)
- Include exact file paths in descriptions

## Path Conventions

- **Single project**: `src/`, `tests/` at repository root
- Paths below assume single project - `internal/launcher/` at repository root

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Prepare the feature branch and verify the baseline before any fixes.

- [ ] T001 Create feature branch `fix/pidstore-safety` from `main`
- [ ] T002 Verify baseline: `go build ./...` and `go test -race ./...` pass on clean tree

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Understand existing code and locate the six defect sites before implementing fixes.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

- [ ] T003 [P] Review existing `internal/launcher/pidstore.go` stop path: locate unconditional entry removal and bare-identifier escalation call sites
- [ ] T004 [P] Review existing `internal/launcher/launcher.go` launch path: locate leader-only kill, argument logging, hardcoded cause, and env filtering sites
- [ ] T005 [P] Review existing `internal/launcher/procid_*.go` and `internal/launcher/sysproc_*.go` platform files for process instance pinning and group signaling

**Checkpoint**: Foundation ready - all six defect sites identified; user story implementation can now begin

---

## Phase 3: User Story 1 - Stop-path safety (Priority: P1) 🎯 MVP

**Goal**: A stop request can never harm a process the tool did not launch. Before any signal by bare identifier, re-verify the process instance identity; skip the signal when it no longer matches.

**Independent Test**: With the tracking file holding a process that exits during the grace period and a replacement process that takes over its identifier, run a stop for that command and assert that no signal reaches the replacement process or its process group, and that the command is reported as gone or reused rather than stopped.

- [ ] T006 [P] [US1] Add identity re-verification before any signal by bare PID in `internal/launcher/pidstore.go`; skip the signal when the PID no longer matches the recorded instance (cites `data-model.md` `Tracked entry.pid` (> 0 when valid) and `Tracked entry.startTime` (0 when undetermined, used for PID reuse detection))
- [ ] T007 [P] [US1] Make the group signal conditional on a fresh identity check; report the command as not stopped when the identity cannot be confirmed in `internal/launcher/pidstore.go` (cites `data-model.md` `Tracked entry.startTime` and `Stop outcome` (stopped/gone/left untouched))
- [ ] T008 [P] [US1] Deliver forced termination to the pinned instance before any signal addressed by identifier on platforms that support pinning in `internal/launcher/procid_*.go` (cites `data-model.md` `Pinned instance.ok` and `Pinned instance.handle` (platform-specific opaque handle))
- [ ] T009 [P] [US1] Document per-platform residual windows for every signal path, including the group signal, in `internal/launcher/pidstore.go` comments (cites `data-model.md` `Pinned instance.ok`; FR-007)

**Checkpoint**: At this point, User Story 1 should be fully functional and testable independently

---

## Phase 4: User Story 2 - Concurrent stop/restart safety (Priority: P1)

**Goal**: A concurrently restarted command stays manageable. Entry removal is conditional on the entry still matching the stopped instance; a replacement entry under the same name survives.

**Independent Test**: Interleave a stop of an old entry with the recording of a new entry under the same command name and assert that the new entry survives and is still reported as running.

- [ ] T010 [P] [US2] Make entry removal conditional on the entry still matching the instance the stop acted on; an entry replaced under the same name survives in `internal/launcher/pidstore.go` (cites `data-model.md` `Tracked entry.name` (unique within store), `Tracked entry.pid`, and `Tracked entry.startTime`))
- [ ] T011 [P] [US2] Ensure both stop cleanup paths — identity inspection and post-stop removal — use conditional removal in `internal/launcher/pidstore.go` (cites `data-model.md` `Tracked entry.startTime`))
- [ ] T012 [P] [US2] Report the command as gone or reused and leave the replacement entry untouched when the stop finds the entry already replaced in `internal/launcher/pidstore.go` (cites `data-model.md` `Tracked entry.name` and `Stop outcome`))

**Checkpoint**: At this point, User Story 2 should be fully functional and testable independently

---

## Phase 5: User Story 3 - Process group/tree kill (Priority: P2)

**Goal**: A timed-out or interrupted command leaves no survivors. The whole process group (Unix) or process tree (Windows) is killed, not only the started process.

**Independent Test**: Run a command that spawns a child which ignores the polite termination signal, let its timeout expire, and assert that no process of the command is alive afterwards. Repeat with an interrupt of the tool.

- [ ] T013 [P] [US3] Change non-detached command termination to kill the whole process group on Unix in `internal/launcher/launcher.go` and `internal/launcher/sysproc_unix.go` (cites `data-model.md` `Process group/tree`))
- [ ] T014 [P] [US3] Implement process tree walk and kill all descendants on Windows in `internal/launcher/sysproc_windows.go` (cites `data-model.md` `Process group/tree`))
- [ ] T015 [US3] Make the interrupt path and the timeout path use the same escalation policy in `internal/launcher/launcher.go` (cites `data-model.md` `Process group/tree`))
- [ ] T016 [P] [US3] Ensure a command that stops promptly on the polite signal does not receive a force kill, and that existing messages and outcomes are unchanged in `internal/launcher/launcher.go` (cites `data-model.md` `Process group/tree`))

**Checkpoint**: At this point, User Story 3 should be fully functional and testable independently

---

## Phase 6: User Story 4 - Log redaction (Priority: P2)

**Goal**: Logs never disclose secrets. At the default log level, no argument values and no full command line are written; only the command name, working directory, and detachment flag remain.

**Independent Test**: Launch a command whose arguments include a recognizable value, capture the default-level log output, and assert that the value does not appear.

- [ ] T017 [P] [US4] Remove argument values and the full command line from default-level log output in `internal/launcher/launcher.go`; log the command name, working directory, and detachment flag only (cites `data-model.md` `Tracked entry` (launch context) and Constitution Principle VII (env values never logged))
- [ ] T018 [P] [US4] Make the full command line available at verbose log level, optionally redacted, in `internal/launcher/launcher.go` (cites `data-model.md` `Tracked entry` (launch context))

**Checkpoint**: At this point, User Story 4 should be fully functional and testable independently

---

## Phase 7: User Story 5 - Error cause and environment precedence (Priority: P3)

**Goal**: Error causes and environment precedence are accurate. A deadline-expired run reports a deadline cause, not cancellation; on Windows, a custom env variable overrides an inherited variable differing only in letter case.

**Independent Test**: Interrupt a run through an expired deadline and assert that the returned error reports a deadline cause; set an inherited `Path` and a custom `PATH` differing only in case on Windows and assert that only the custom value reaches the child.

- [ ] T019 [P] [US5] Make a deadline-expired run with skipped commands report the deadline cause, not cancellation, in `internal/launcher/launcher.go` (cites `data-model.md` error cause field)
- [ ] T020 [P] [US5] Verify a signal-interrupted run still reports cancellation with unchanged message wording in `internal/launcher/launcher.go` (cites `data-model.md` error cause field)
- [ ] T021 [P] [US5] Deduplicate environment variables by case-insensitive key on Windows in `internal/launcher/launcher.go` `buildEnv`; the custom value appears exactly once with the configured value (cites `data-model.md` environment field; FR-015)
- [ ] T022 [P] [US5] Preserve case-sensitive behavior on Linux/macOS for variables differing only in letter case in `internal/launcher/launcher.go` `buildEnv` (cites `data-model.md` environment field)

**Checkpoint**: At this point, User Story 5 should be fully functional and testable independently

---

## Phase 8: Polish & Cross-Cutting Concerns

**Purpose**: Verify all changes together, run quality gates, and validate end-to-end.

- [ ] T023 [P] Add table-driven unit tests for identity re-verification in `internal/launcher/pidstore_test.go`
- [ ] T024 [P] Add table-driven unit tests for conditional entry removal in `internal/launcher/pidstore_test.go`
- [ ] T025 [P] Add table-driven unit tests for process group/tree termination in `internal/launcher/launcher_test.go`
- [ ] T026 [P] Add table-driven unit tests for log redaction at default level in `internal/launcher/launcher_test.go`
- [ ] T027 [P] Add table-driven unit tests for error cause distinction in `internal/launcher/launcher_test.go`
- [ ] T028 [P] Verify `go test -race ./...` passes with no test-file modifications
- [ ] T029 [P] Run `go vet ./...` and `make lint`; fix any findings
- [ ] T030 [P] Run `make cross-build` for linux/darwin/windows amd64/arm64
- [ ] T031 [P] Run quickstart.md validation scenarios end-to-end

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies - can start immediately
- **Foundational (Phase 2)**: Depends on Setup completion - BLOCKS all user stories
- **User Stories (Phase 3-7)**: All depend on Foundational phase completion
  - User stories can proceed in parallel (if staffed) or sequentially in priority order (P1 → P2 → P3)
  - US1 and US2 (both P1) are independent and can be implemented in parallel
  - US3 and US4 (both P2) are independent and can be implemented in parallel
  - US5 (P3) can start once P1 and P2 stories are complete
- **Polish (Phase 8)**: Depends on all user stories being complete

### User Story Dependencies

- **User Story 1 (P1)**: Can start after Foundational (Phase 2) - No dependencies on other stories
- **User Story 2 (P1)**: Can start after Foundational (Phase 2) - No dependencies on other stories; independent of US1
- **User Story 3 (P2)**: Can start after Foundational (Phase 2) - No dependencies on other stories
- **User Story 4 (P2)**: Can start after Foundational (Phase 2) - No dependencies on other stories
- **User Story 5 (P3)**: Can start after Foundational (Phase 2) - No dependencies on other stories

### Within Each User Story

- Tests before or alongside implementation
- Core fix before verification
- Story complete before moving to next priority

### Parallel Opportunities

- All Setup tasks marked [P] can run in parallel
- All Foundational tasks marked [P] can run in parallel (within Phase 2)
- Once Foundational phase completes, all user stories can start in parallel (if team capacity allows)
- US1 and US2 (both P1) can be implemented in parallel by different developers
- US3 and US4 (both P2) can be implemented in parallel by different developers
- All tasks marked [P] within a story can run in parallel (different files, no dependencies)
- Polish tasks marked [P] can run in parallel

---

## Parallel Example: User Story 1

```bash
# Launch identity re-verification and conditional removal tasks together (different files/areas):
Task: "Add identity re-verification before any signal by bare PID in internal/launcher/pidstore.go" (T006)
Task: "Make entry removal conditional on matching instance in internal/launcher/pidstore.go" (T010)

# Launch platform pinning and documentation together:
Task: "Deliver forced termination to pinned instance before identifier signal in internal/launcher/procid_*.go" (T008)
Task: "Document per-platform residual windows in internal/launcher/pidstore.go comments" (T009)
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1: Setup
2. Complete Phase 2: Foundational (CRITICAL - blocks all stories)
3. Complete Phase 3: User Story 1
4. **STOP and VALIDATE**: Test User Story 1 independently - verify no signal reaches unrelated process on PID reuse
5. Deploy/demo if ready

### Incremental Delivery

1. Complete Setup + Foundational → Foundation ready
2. Add User Story 1 → Test independently → Deploy/Demo (MVP!)
3. Add User Story 2 → Test independently → Deploy/Demo
4. Add User Story 3 → Test independently → Deploy/Demo
5. Add User Story 4 → Test independently → Deploy/Demo
6. Add User Story 5 → Test independently → Deploy/Demo
7. Each story adds value without breaking previous stories

### Parallel Team Strategy

With multiple developers:

1. Team completes Setup + Foundational together
2. Once Foundational is done:
   - Developer A: User Story 1 (P1)
   - Developer B: User Story 2 (P1)
   - Developer C: User Story 3 (P2)
   - Developer D: User Story 4 (P2)
   - Developer E: User Story 5 (P3)
3. Stories complete and integrate independently

---

## Notes

- [P] tasks = different files, no dependencies
- [Story] label maps task to specific user story for traceability
- Each user story should be independently completable and testable
- Constitution Principle III requires table-driven `*_test.go` tests in the same package for all new/changed behavior
- Coverage floors: `launcher` ≥ 80%, project overall ≥ 80%
- Commit after each task or logical group
- Stop at any checkpoint to validate story independently
- Avoid: vague tasks, same file conflicts, cross-story dependencies that break independence
- All comments, documentation, and error messages must be in English (Constitution Principle II)
- Platform-specific code must live in build-tagged files (`procid_*.go`, `sysproc_*.go`) (Constitution Principle VI)
- Tests must use the standard library only; no `testify`/`gomock` (Constitution Technical Constraints)
- Changes are confined to `internal/launcher/`; no `api/` changes, no config schema changes (plan.md Constitution Check)

## Phase 9: Convergence

- [X] T033 Fix `buildEnv` function to only apply case-insensitive deduplication and filtering on Windows; on case-sensitive platforms (Linux, macOS) use exact string matching per FR-015 (<source-ref>FR-015</source-ref> <gap-type>partial</gap-type>)

### Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies - can start immediately
- **Foundational (Phase 2)**: Depends on Setup completion - BLOCKS all user stories
- **User Stories (Phase 3-7)**: All depend on Foundational phase completion
  - User stories can proceed in parallel (if staffed) or sequentially in priority order (P1 → P2 → P3)
  - US1 and US2 (both P1) are independent and can be implemented in parallel
  - US3 and US4 (both P2) are independent and can be implemented in parallel
  - US5 (P3) can start once P1 and P2 stories are complete
- **Polish (Phase 8)**: Depends on all user stories being complete

### User Story Dependencies

- **User Story 1 (P1)**: Can start after Foundational (Phase 2) - No dependencies on other stories
- **User Story 2 (P1)**: Can start after Foundational (Phase 2) - No dependencies on other stories; independent of US1
- **User Story 3 (P2)**: Can start after Foundational (Phase 2) - No dependencies on other stories
- **User Story 4 (P2)**: Can start after Foundational (Phase 2) - No dependencies on other stories
- **User Story 5 (P3)**: Can start after Foundational (Phase 2) - No dependencies on other stories

### Within Each User Story

- Tests before or alongside implementation
- Core fix before verification
- Story complete before moving to next priority

### Parallel Opportunities

- All Setup tasks marked [P] can run in parallel
- All Foundational tasks marked [P] can run in parallel (within Phase 2)
- Once Foundational phase completes, all user stories can start in parallel (if team capacity allows)
- US1 and US2 (both P1) can be implemented in parallel by different developers
- US3 and US4 (both P2) can be implemented in parallel by different developers
- All tasks marked [P] within a story can run in parallel (different files, no dependencies)
- Polish tasks marked [P] can run in parallel## Convergence Findings

| ID | Gap Type | Severity | Source | Evidence | Remaining Work |
|----|----------|----------|--------|----------|----------------|
| F1 | partial | MEDIUM | FR-015 | internal/launcher/launcher.go buildEnv function always uses case-insensitive dedup and filtering, regardless of platform. On Linux/macOS this incorrectly treats VAR and var as the same key, violating FR-015 scenario 4 which requires case-sensitive platforms to preserve current behavior. | Fix buildEnv to only apply case-insensitive dedup/filtering on Windows; on case-sensitive platforms (Linux, macOS) use exact string matching |

**Summary metrics:**

- Requirements / acceptance criteria checked: 15 (FR-001 through FR-015)
- Plan decisions checked: 1 (FR-015 Windows case-insensitive env dedup)
- Constitution principles checked: 8 (all passed)
- Findings by gap type: missing: 0, partial: 1, contradicts: 0, unrequested: 0
- Findings by severity: CRITICAL: 0, HIGH: 0, MEDIUM: 1, LOW: 0
## Phase 10: Convergence

- [ ] T034 Fix buildEnv function to only apply case-insensitive deduplication and filtering on Windows; on case-sensitive platforms (Linux, macOS) use exact string matching per FR-015 (<source-ref>FR-015</source-ref> <gap-type>partial</gap-type>)
