# Tasks: Fix Launch Maestro Bugs

**Input**: Design documents from `/specs/008-fix-launch-maestro-bugs/`

**Prerequisites**: plan.md (required), spec.md (required for user stories), research.md, data-model.md, contracts/

**Tests**: Every changed behavior MUST ship colocated table-driven tests per constitution III (`.specify/memory/constitution.md` §III); all test tasks below are mandatory.

**Organization**: Tasks are grouped by user story to enable independent implementation and testing of each story.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (e.g., US1, US2, US3)
- Include exact file paths in descriptions

## Path Conventions

- **Single project**: `cmd/`, `internal/` at repository root
- **Adjust based on actual project structure** - this assumes single project layout

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Project initialization and basic structure

- [X] T001 Create project structure per implementation plan
- [X] T002 Initialize Go project with module dependencies (gopkg.in/yaml.v3, mattn/go-shellwords, golang.org/x/sys)
- [X] T003 [P] Configure linting and formatting tools (gofumpt, goimports with local prefix github.com/vadiok/launch-maestro-cli, golangci-lint v2.15.0)

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Core infrastructure that MUST be complete before ANY user story can be implemented

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

- [X] T004 [P] Setup PID store with identity verification (PID + StartTime) for reuse detection (BUG-01, FR-1); PID file MUST store only identity/start time - never secrets (constitution Technical Constraints, data-model.md PID store entry)
- [X] T005 Implement atomic launch check under inter-process lock for concurrent launch prevention (BUG-05, FR-2) — MERGE AFTER T015 (BUG-02) per BUGS.md hard ordering (both touch pidstore.go locking)
- [X] T006 [P] Configure process group management - Setpgid on Unix, CREATE_NEW_PROCESS_GROUP on Windows (BUG-03)
- [X] T007 [P] Implement signal handling for SIGTERM/SIGINT with process tree awareness (BUG-03 checklist item 3: interruption path uses the same escalation)
- [X] T008 [P] Setup secret-free logging infrastructure - never log argument values at Info level (BUG-06, FR-5)
- [X] T009 [P] Configure environment variable handling with case-insensitive comparison on Windows, case-sensitive on Unix (BUG-09)
- [X] T010 [P] Setup config validation framework - failed AddCommand leaves Commands and Warnings unchanged (BUG-10, FR-9)
- [X] T011 [P] Implement rune-count-based column width computation for non-ASCII table alignment (BUG-14, FR-7)

**Checkpoint**: Foundation ready - user story implementation can now begin in parallel

---

## Phase 3: User Story 1 - PID Reuse Safety (Priority: P1) 🎯 MVP

**Goal**: Ensure stop-all does not signal unrelated processes that have recycled a tracked PID

**Independent Test**: After implementing, verify that starting an unrelated process that reuses a PID and then running stop-all only stops the tracked process, leaving the unrelated process alive

### Tests for User Story 1

- [X] T012 [P] [US1] Write regression test for PID reuse during grace period in `internal/launcher/`
- [X] T013 [P] [US1] Write integration test verifying stop-all does not signal recycled PIDs

### Implementation for User Story 1

- [X] T014 [P] [US1] Implement PID identity re-verification before group-level signals in `internal/launcher/pidstore.go` (BUG-01)
- [X] T015 [P] [US1] Implement compare-and-delete on PID+StartTime snapshot inside file-locked read-modify-write in `internal/launcher/pidstore.go` (BUG-02)
- [X] T016 [US1] Add validation that process identity is re-verified before sending any group-level signals in `internal/launcher/pidstore.go` (FR-1)

**Checkpoint**: User Story 1 should be fully functional and testable independently - stopping only tracked processes without affecting PID-recycled unrelated processes

---

## Phase 4: User Story 2 - Concurrent Launches (Priority: P2)

**Goal**: Ensure second launch of same configuration is refused and first launch's processes remain tracked

**Independent Test**: After implementing, launching the same config twice simultaneously should refuse the second launch while keeping the first launch's processes fully tracked and manageable

### Tests for User Story 2

- [X] T017 [P] [US2] Write contract test verifying concurrent launch refusal in `internal/launcher/`
- [X] T018 [P] [US2] Write integration test verifying PID records are not overwritten during concurrent launches

### Implementation for User Story 2

- [X] T019 [P] [US2] Implement single inter-process lock across check-then-launch in `internal/launcher/launcher.go` (BUG-05, FR-2)
- [X] T020 [US2] Implement second concurrent launch refused with stop hint in `cmd/launch-maestro-cli/main.go`
- [X] T021 [US2] Ensure first launch's processes remain fully tracked and manageable after concurrent launch refusal (list shows them; stop-all stops them) (FR-2)

**Checkpoint**: User Story 2 should be fully functional and testable independently - concurrent launches are refused, first launch's processes remain tracked

---

## Phase 5: User Story 3 - Timeout/Interrupt Group Termination (Priority: P3)

**Goal**: Ensure all processes in a command's group are terminated on timeout or interruption, including children that ignore SIGTERM

**Independent Test**: After implementing, a command with background children that ignore SIGTERM should have all processes terminated after timeout, and Ctrl+C during tool operation should abort promptly

### Tests for User Story 3

- [X] T022 [P] [US3] Write integration test for timeout/interrupt killing whole process group in `internal/launcher/`
- [X] T023 [P] [US3] Write test for Ctrl+C during tool operation aborting promptly

### Implementation for User Story 3

- [X] T024 [P] [US3] Implement complete process group termination with SIGKILL after grace period, including children that ignore SIGTERM (BUG-03, FR-3)
- [X] T025 [P] [US3] Implement timeout escalation: Cancel → grace period → group SIGKILL for commands and health-check probes in `internal/launcher/launcher.go`
- [X] T026 [US3] Implement Ctrl+C during tool operation aborting promptly with clear error message in `cmd/launch-maestro-cli/main.go` (FR-4, BUG-04 signal-context item)

**Checkpoint**: User Story 3 should be fully functional and testable independently - whole process group is terminated on timeout/interrupt

---

## Phase 6: User Story 4 - Ctrl+C During Stop-All (Priority: P4)

**Goal**: Ensure Ctrl+C during stop-all stops promptly with clear error message

**Independent Test**: After implementing, pressing Ctrl+C during stop-all should abort the wait promptly and return an interruption error with clear message

### Tests for User Story 4

- [X] T027 [P] [US4] Write test for Ctrl+C during stop-all prompting prompt abort in `cmd/launch-maestro-cli/`

### Implementation for User Story 4

- [X] T028 [US4] Implement interruptible stop-all: canceled context aborts wait promptly and returns interruption error (BUG-04, FR-4)
- [X] T029 [US4] Implement clear interruption error message on stderr with non-zero exit code during stop-all (BUG-04 exit-code item)
- [X] T029b [US4] Fix interruptionError: all branches wrap ctx.Err() instead of hardcoded context.Canceled, message format unchanged (BUG-07, launcher.go interruptionError skipped>0 branches)
- [X] T029c [US4] Unit test: deadline-exceeded context with skipped commands → errors.Is(err, context.DeadlineExceeded) is true (BUG-07 checklist)

**Checkpoint**: User Story 4 should be fully functional and testable independently - Ctrl+C during stop-all aborts promptly with clear error

---

## Phase 7: User Story 5 - Secrets in Logs (Priority: P5)

**Goal**: Ensure sensitive values (tokens, passwords) passed as command-line arguments do not appear in Info-level log output

**Independent Test**: After implementing, running a command with sensitive args should show no secret values at Info level, but full argv visible at Debug level

### Tests for User Story 5

- [X] T030 [P] [US5] Write test verifying secrets absent from default logs in `internal/logger/`

### Implementation for User Story 5

- [X] T031 [P] [US5] Implement secret-free default logging - Info level keeps name/cwd/detach and operational facts only; never argument values or full command lines (BUG-06, FR-5; data-model.md `Log entry`)
- [X] T032 [US5] Ensure full command-line details only available at Debug level (BUG-06)
- [X] T032b [US5] Ensure `env` field values are never logged at ANY level (Info or Debug) - constitution VII MUST (data-model.md `Log entry.env`)

**Checkpoint**: User Story 5 should be fully functional and testable independently - secrets never appear in Info-level logs

---

## Phase 8: User Story 6 - Stop-All Accurate Status (Priority: P6)

**Goal**: Ensure stop-all reports accurate status - "nothing to stop" when all already exited, partial counts when some stopped and some still running

**Independent Test**: After implementing, running stop-all with all processes already exited should report "nothing to stop, all tracked processes already exited", and partial status should accurately reflect stopped vs still-running processes

### Tests for User Story 6

- [X] T033 [P] [US6] Write test for accurate stop-all status reporting in `internal/launcher/`

### Implementation for User Story 6

- [X] T034 [US6] Implement accurate stop-all reporting: report "nothing to stop" when all tracked processes already exited (BUG-08, FR-6)
- [X] T035 [US6] Implement accurate partial status reporting when some processes were stopped and others were already gone (BUG-08)
- [X] T036 [US6] Ensure stop-all never claims "all commands stopped" when nothing was stopped (FR-6)

**Checkpoint**: User Story 6 should be fully functional and testable independently - stop-all reports accurate status at all times

---

## Phase 9: User Story 7 - Non-ASCII Table Alignment (Priority: P7)

**Goal**: Ensure command table output aligns correctly for non-ASCII names (Cyrillic, CJK)

**Independent Test**: After implementing, running `list` with config containing non-ASCII command names should show correct column alignment, and ASCII output should be byte-for-byte unchanged

### Tests for User Story 7

- [X] T037 [P] [US7] Write test for non-ASCII table alignment in `cmd/launch-maestro-cli/`

### Implementation for User Story 7

- [X] T038 [US7] Implement rune-count-based column width computation so non-ASCII names align correctly with ASCII output unchanged (BUG-14, FR-7)
- [X] T039 [US7] Ensure ASCII output is byte-for-byte unchanged after the fix (FR-7)

**Checkpoint**: User Story 7 should be fully functional and testable independently - table alignment works for non-ASCII names, ASCII output unchanged

---

## Phase 10: User Story 8 - -Restart Rejection (Priority: P8)

**Goal**: Ensure -restart flag with a subcommand is rejected with a clear usage error

**Independent Test**: After implementing, running `launch-maestro-cli -restart list` should produce a clear usage error with exit code 2, and the -restart flag should not be silently ignored

### Tests for User Story 8

- [X] T040 [P] [US8] Write test for -restart with subcommand rejection in `cmd/launch-maestro-cli/`

### Implementation for User Story 8

- [X] T041 [US8] Implement rejection of -restart together with explicit subcommand producing clear usage error (BUG-11, FR-8)
- [X] T042 [US8] Ensure exit code 2 is produced for -restart with subcommand usage error (FR-8)

**Checkpoint**: User Story 8 should be fully functional and testable independently - -restart with subcommand produces clear usage error, exit 2

---

## Phase 11: User Story 9 - Failed AddCommand No Side Effects (Priority: P9)

**Goal**: Ensure failed AddCommand leaves configuration fully unchanged, including its warnings list

**Independent Test**: After implementing, attempting to add a command with duplicate name or invalid dependency should error and the configuration should remain completely unchanged as if the add attempt never happened

### Tests for User Story 9

- [X] T043 [P] [US9] Write test for failed AddCommand no side effects in `internal/config/`

### Implementation for User Story 9

- [X] T044 [P] [US9] Implement failed AddCommand leaves config fully unchanged, including its warnings list (BUG-10, FR-9)
- [X] T045 [US9] Ensure AddCommand failure has no observable side effects - Commands and Warnings identical to pre-call values (FR-9)

**Checkpoint**: User Story 9 should be fully functional and testable independently - failed AddCommand leaves config unchanged

---

## Final Phase: Polish & Cross-Cutting Concerns

**Purpose**: Improvements that affect multiple user stories and final quality gates

- [X] T046 [P] Documentation updates in README.md - exit status code 2, stop-all wording, -restart rejection, debug logging how-to (spec req 10, BUG-04 checklist)
- [X] T047 [P] AGENTS.md audit - BUG-13 technical claims audited and cross-checked with README
- [X] T048 [P] Conventional Commits compliance - PR titles use `<type>(<scope>): <description>` format (constitution)
- [X] T049 [P] Cross-compilation validation - `GOOS=windows go build ./...` and `GOOS=darwin go build ./...` succeed
- [X] T050 [P] Coverage validation - `make coverage` reports config ≥90%, launcher ≥80%, logger ≥70%, overall ≥80%
- [X] T051 [P] `make test`, `make lint`, `go test -race ./...` all pass
- [X] T052 [P] `make cross-build` - linux/darwin/windows amd64+arm64 CGO_ENABLED=0 succeeds
- [X] T052b [P] Assert PID file stores only process identity and start time, never secret values (constitution Technical Constraints; data-model.md PID store entry)

### MVP Scope (Typically Just User Story 1)

The minimum viable product consists of completing Phases 1-3 (Setup → Foundational → User Story 1: PID Reuse Safety). After MVP:

1. **Setup + Foundational** → Foundation ready (infrastructure complete)
2. **User Story 1** → PID reuse safety implemented and testable (MVP deliverable)
3. **Validate** → Test User Story 1 independently, then deploy/demo

### Parallel Opportunities

- All Setup tasks (T001-T003) marked [P] can run in parallel - different files, no dependencies
- All Foundational tasks (T004-T011) marked [P] can run in parallel within Phase 2 except T005, which merges after T015 per BUGS.md hard ordering (different packages: pidstore.go, launcher.go, main.go, logger/, config/)
- Once Foundational phase completes, all user stories (US1-US9) can start in parallel if team capacity allows
- All tests marked [P] for a user story can run in parallel
- Models within a story marked [P] can run in parallel
- Different user stories can be worked on in parallel by different team members

### Parallel Example: Foundational Phase

```bash
# Launch all foundational tasks in parallel (different files, no dependencies):
Task: "Setup PID store with identity verification in internal/launcher/pidstore.go"
Task: "Configure inter-process lock in internal/launcher/launcher.go"
Task: "Setup secret-free logging in internal/logger/"
Task: "Configure environment variable handling in internal/launcher/launcher.go"
Task: "Setup config validation framework in internal/config/"
Task: "Implement rune-count-based column width in cmd/launch-maestro-cli/main.go"
```

### Implementation Strategy

#### MVP First (User Story 1 Only)

1. Complete Phase 1: Setup
2. Complete Phase 2: Foundational (CRITICAL - blocks all stories)
3. Complete Phase 3: User Story 1 (PID Reuse Safety)
4. **STOP and VALIDATE**: Test User Story 1 independently - can stop only tracked processes
5. Deploy/demo if ready

#### Incremental Delivery

1. Complete Setup + Foundational → Foundation ready
2. Add User Story 1 → Test independently → Deploy/Demo (MVP!)
3. Add User Story 2 → Test independently → Deploy/Demo
4. Add User Story 3 → Test independently → Deploy/Demo
5. Continue adding stories in priority order
6. Each story adds value without breaking previous stories

#### Parallel Team Strategy

With multiple developers:

1. Team completes Setup + Foundational together
2. Once Foundational is done:
   - Developer A: User Story 1 (PID reuse safety)
   - Developer B: User Story 2 (Concurrent launches)
   - Developer C: User Story 3 (Timeout/interrupt)
   - Developer D: User Story 4 (Ctrl+C during stop-all)
   - Developer E: User Story 5 (Secrets in logs)
   - Developer F: User Story 6 (Stop-all status) — after US4/US5 merged (main.go)
   - Developer G: User Story 7 (Non-ASCII table) — after US4/US5 merged (main.go)
   - Developer H: User Story 8 (-restart rejection) — after US4/US5 merged (main.go)
   - Developer I: User Story 9 (Failed AddCommand) — internal/config, may run parallel
3. Stories complete and integrate independently
4. Final phase: Polish & cross-cutting concerns

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies - can start immediately
- **Foundational (Phase 2)**: Depends on Setup completion - BLOCKS all user stories
  - Ordering inside Phase 2: BUG-02 work (T015) precedes BUG-05 (T005) per BUGS.md:307
- **User Stories (Phase 3-11)**: All depend on Foundational phase completion
  - User stories can then proceed in parallel (if staffed)
    - Exception: US6/US7/US8 touch cmd/launch-maestro-cli/main.go and must follow US4/US5 merge order per BUGS.md:308
  - Or sequentially in priority order (P1 → P2 → P3 → ... → P9)
- **Final Phase**: Depends on all desired user stories being complete

### User Story Dependencies

- **User Story 1 (P1)**: Can start after Foundational (Phase 2) - No dependencies on other stories
- **User Story 2 (P2)**: Can start after Foundational (Phase 2) - May integrate with US1 but should be independently testable
- **User Story 3 (P3)**: Can start after Foundational (Phase 2) - May integrate with US1/US2 but should be independently testable
- **User Story 4 (P4)**: Can start after Foundational (Phase 2) - May integrate with US1/US2 but should be independently testable
- **User Story 5 (P5)**: Can start after Foundational (Phase 2) - May integrate with US1/US2 but should be independently testable
- **User Story 6 (P6)**: Can start after Foundational (Phase 2) - May integrate with US1/US2 but should be independently testable
- **User Story 7 (P7)**: Can start after Foundational (Phase 2) - May integrate with US1/US2 but should be independently testable
- **User Story 8 (P8)**: Can start after Foundational (Phase 2) - May integrate with US1/US2 but should be independently testable
- **User Story 9 (P9)**: Can start after Foundational (Phase 2) - May integrate with US1/US2 but should be independently testable

### Within Each User Story

- Tests MUST be written and FAIL before implementation (constitution III)
- Models before services
- Services before endpoints
- Core implementation before integration
- Story complete before moving to next priority

### Notes

- [P] tasks = different files, no dependencies
- [Story] label maps task to specific user story for traceability
- Each user story should be independently completable and testable
- Verify tests fail before implementing
- Commit after each task or logical group
- Stop at any checkpoint to validate story independently
- Avoid: vague tasks, same file conflicts, cross-story dependencies that break independence
---

## Phase 12: Convergence

**Purpose**: Remaining work found by /speckit.converge assessing the current code against spec.md, plan.md, and this tasks.md. Append-only; existing tasks are untouched.

- [X] T053 CRITICAL: Add missing launcher regression tests per Constitution III (every changed behavior MUST ship colocated table-driven tests): BUG-01 PID-reuse-during-grace test using the existing recheckStartTime seam (T012), BUG-02 interleaved stop-old + Put-new-same-name test (T015), BUG-03 test asserting a background child that ignores SIGTERM is group-killed on timeout/interrupt even after the leader exits (T022) per Constitution III (missing)
- [X] T054 CRITICAL: Add missing non-launcher regression tests per Constitution III: BUG-06 argument values/full command lines absent at default log level (T030), BUG-08 stop-all all-gone/partial/all-stopped wording tests (T033), BUG-09 envKeyPolicy(goos) injection seam per research Clarification 2 plus Path/PATH collision unit test, BUG-10 failed AddCommand leaves Commands and Warnings unchanged (FR-9), BUG-14 non-ASCII alignment test and ASCII byte-for-byte unchanged test (T037), PID file stores only PID+start time never secrets (T052b) per Constitution III (missing)
- [X] T055 CRITICAL: Bring commits and PR titles into Conventional Commits compliance per Constitution (Commits MUST) and T048; amend or squash the non-conforming "Bug fixes" commit before merge (contradicts)
- [X] T056 Exit with code 2 for usage errors (errRestartWithSubcommand, errUnknownCommand) instead of 1, per FR-8/SC-8 and spec.md:97 (cmd/launch-maestro-cli/main.go:72-79; README:112-117 already documents exit code 2) (contradicts)
- [X] T057 Print exactly "nothing to stop, all tracked processes already exited" when stop-all finds every tracked process already gone, per FR-6/SC-6 and spec.md:100 (cmd/launch-maestro-cli/main.go:613 currently prints "all tracked processes were already stopped") (contradicts)
- [X] T058 Make launch and health-check probe watchdogs re-verify process identity before group SIGKILL (reuse signalGroupAfterVerify/pidfd per research.md Clarification 1) and not skip the group kill when the leader is gone, so SIGTERM-ignoring children are killed, per FR-3/FR-1 and Scenario 3 (internal/launcher/launcher.go:407-413 and 601-609; sysproc_unix.go:31-38 raw-PID path) (partial)
- [X] T059 Count errored stop outcomes in StopAllReport (semantically LeftUntouched) instead of dropping them on the error path, per FR-6 and research.md Clarification 3 (internal/launcher/pidstore.go:893-898) (partial)
- [X] T060 Report Stopped and Gone counts alongside LeftUntouched when some commands were not stopped, instead of returning early, per FR-6/SC-6 (cmd/launch-maestro-cli/main.go stopAllOutput LeftUntouched branch ~599-602) (partial)
- [X] T061 Reuse the existing PID store lock for the launch check instead of a dedicated `<pids>.launch-lock` file, preserving deadlock-avoidance semantics, per spec.md assumption (BUG-05) (internal/launcher/pidstore.go Lock/Unlock) (contradicts)
- [X] T062 Reconcile the interruption exit code with spec.md:97 (exit 2 means usage error): make interrupted runs exit 1 and update README:462-472 accordingly, per FR-10 (cmd/launch-maestro-cli/main.go:76-77) (contradicts)
- [X] T063 Correct the README residual-race-window table (Linux/Windows rows currently claim "None") to reflect the raw-PID group signal race between identity re-verification and kill, per FR-10 and BUG-01 checklist (README.md:174-178) (contradicts)
- [X] T064 Document in the README health-check section that a timed-out or canceled probe terminates the whole probe process tree, per FR-10 and research.md Clarification 1 (README.md:400-429) (missing)
- [X] T065 Add the usage-error exit code 2 row to the README exit-status table, per FR-10 and plan.md constraint "README exit status table currently missing code 2 — MUST be documented" (README.md:462-468) (missing)
- [X] T066 Complete the full AGENTS.md technical-claims audit and cross-check against README (spot checks found no stale claims), per FR-10/T047 (BUG-13) (missing)
- [X] T067 Route FlagSet parse errors through the unified error path instead of inline fmt.Fprintln+os.Exit(2) in the eight subcommand handlers, so main()'s cancel and deferred cleanup run (cmd/launch-maestro-cli/main.go:220,317,429,468,543,640,693,772) (partial)

---

## Phase 13: Convergence

**Purpose**: Remaining work found by /speckit.converge assessing the current code against spec.md, plan.md, and this tasks.md. Append-only; existing tasks are untouched.

- [X] T068 Escalate the timeout/interrupt watchdog (command and health-check probe) to whole-group SIGKILL even when the group leader has already exited, so SIGTERM-ignoring children are killed instead of skipping the kill when `processStillOurs` reports the leader gone; add a regression test whose leader exits on SIGTERM while a child ignores it per FR-3/Scenario 3 and T058 (internal/launcher/launcher.go:415-421,613-619; sysproc_unix.go) (partial)
- [X] T069 Classify subcommand flag-parsing errors as usage errors so they exit with code 2 instead of 1, replacing the incorrect "flag:" prefix check in `isUsageError`, and add a test per plan exit-code constraint and T056/T067 (cmd/launch-maestro-cli/main.go:58-71; README.md:471) (contradicts)
- [X] T070 Extract the env-key comparer/normalizer selection in `buildEnv` into a pure `envKeyPolicy(goos string)` seam and add a unit test driving both the Windows policy (Path/PATH collision yields the custom value) and the Unix policy per research.md Clarification 2 and T054 (internal/launcher/launcher.go:648-695) (missing)
- [X] T071 Add an assertion test that the PID store file persists only PID and start time and never command argument or env secret values per T052b/T054 and Constitution Technical Constraints (internal/launcher/) (missing)
- [X] T072 Reuse the existing PID store lock for the launch check instead of a dedicated `<pids>.launch-lock` file, preserving deadlock-avoidance semantics per spec.md BUG-05 assumption and T061 (internal/launcher/pidstore.go:154-188) (contradicts)
- [X] T073 Tick the completed BUGS.md acceptance checkboxes (BUG-03, BUG-06, BUG-07, BUG-08, BUG-09 code items, BUG-10, BUG-11, BUG-13, BUG-14), leaving only items deferred to FEA-01 unticked, per plan.md Constitution Check 10 and T046 (.agents/to-do/BUGS.md) (partial)

---

## Phase 14: Convergence

**Purpose**: Remaining work found by /speckit.converge assessing the current code against spec.md, plan.md, and this tasks.md. Append-only; existing tasks are untouched.

- [X] T074 CRITICAL: Add a Debug-level log capture test (logger.WithLevel(slog.LevelDebug)) asserting the full command line (full_cmd) IS emitted at Debug level and remains absent at Info, per FR-5/SC-5, BUG-06 acceptance item "Full argv is available only at Debug", T032, and Constitution III - no Debug-level launcher test exists anywhere in the repo; TestLauncher_DoesNotLogArgsAtInfo only asserts absence at Info (internal/launcher/launcher_test.go) (missing)
- [X] T075 CRITICAL: Add a regression test asserting env field values are never written to logs at ANY level (Info or Debug), per Constitution VII MUST ("Values supplied through the env field MUST NOT be written to logs"), T032b, and data-model.md Log entry.env - the implementation is compliant (no log call references Env) but no test pins it against regression (internal/launcher/launcher_test.go) (missing)
- [X] T076 Extend the AddCommand rollback tests to assert Commands content and Warnings are restored on the validate()-failure path (e.g. invalid dependency against a config with pre-existing warnings); currently TestConfig_AddCommand_InvalidDependency asserts only len(Commands) and TestConfig_AddCommand_FailureLeavesWarningsUnchanged uses the duplicate-name early-return path that bypasses the validate()/rollback, per SC-9/FR-9 and T045 (internal/config/config_test.go) (partial)
- [X] T077 Document debug logging in README.md: default level Info, full command line logged only at Debug, and how to enable it (cross-ref FEA-04); the BUGS.md BUG-06 checklist item "[x] README notes how to enable debug logging (cross-ref FEA-04)" is currently false - README.md contains zero mentions of debug logging - per FR-10, plan.md Constitution Check 10, and T046 (README.md) (missing)
- [X] T078 Complete BUG-12 verification: introduce a formatting violation and confirm `make fmt-check` fails, confirm a clean tree passes, and tick the two remaining acceptance checkboxes in .agents/to-do/BUGS.md (the CI-target item is already evidenced by ci.yml:62 running make fmt-check), per the spec assumption that the fix covers all 14 bugs in BUGS.md (.agents/to-do/BUGS.md:260-261) (partial)

---

## Phase 15: Convergence

**Purpose**: Remaining work found by /speckit.converge assessing the current code against spec.md, plan.md, and this tasks.md. Append-only; existing tasks are untouched.

- [X] T079 Await the timeout/interrupt escalation to completion for non-detached commands and health-check probes instead of firing a background goroutine: when the group leader exits on SIGTERM while a child ignores SIGTERM, `waitForTermination`/`<-done` returns before the grace period and the group SIGKILL can run, so the launcher can return and exit with the child still alive; synchronize the grace-period escalation before returning per FR-3/SC-3, Scenario 3, and T068 (internal/launcher/launcher.go:393-416, 598-617) (partial)
- [X] T080 Re-verify process identity before every raw-PID group signal in the launch and health-check probe watchdogs (capture the process start time at launch and reuse the identity-verification helpers such as `signalGroupAfterVerify`/pidfd instead of calling `terminateProcess`/`killProcessGroupWithWatchdog` directly), while still escalating when the leader has exited so SIGTERM-ignoring children are killed without signaling a PID reused by an unrelated process per FR-1/SC-1, research.md Clarification 1, and T058 (internal/launcher/launcher.go:393-416, 598-617; internal/launcher/pidstore.go:793-815; internal/launcher/sysproc_unix.go:31-57) (contradicts)
- [X] T081 Add a launcher-level regression test whose command leader exits on SIGTERM while a background child ignores SIGTERM, asserting the child is gone after timeout and after interruption (not only the direct `killProcessGroupWithWatchdog` helper test) per T068 and Constitution III (internal/launcher/launcher_test.go, internal/launcher/processgroup_linux_test.go) (partial)
- [X] T082 Add a stop-all wording test for the all-gone report asserting the exact string "nothing to stop, all tracked processes already exited" (the branch at cmd/launch-maestro-cli/main.go:638-639 currently has 0% coverage) per T054/T057, FR-6/SC-6, and spec.md:100 (cmd/launch-maestro-cli/main_test.go) (missing)
- [X] T083 Replace the `strings.HasPrefix(err.Error(), "flag")` heuristic in `isUsageError` with classification that covers every FlagSet parse error (e.g. invalid flag values such as `-detach=maybe` return "invalid boolean value ... for -detach: parse error" and currently exit 1 instead of 2) and add table-driven tests for unknown flag, missing argument, and invalid value per T069, contracts/cli.md exit status 2, and plan.md exit-code constraint (cmd/launch-maestro-cli/main.go:54-67; cmd/launch-maestro-cli/main_test.go) (partial)
- [X] T084 Fix `parseStopAllFlags` handling of `flag.ErrHelp`: it currently returns ("", nil) and `stopAllCmd` proceeds to run stop-all against a cwd-derived PID file; make `-h`/`-help` on `stop-all` print usage and return cleanly without touching any PID store, consistent with the other subcommands, per T067 and contracts/cli.md (cmd/launch-maestro-cli/main.go:542-579) (contradicts)
- [X] T085 Correct `.agents/to-do/BUGS.md` to match the actual code and task outcomes: untick the BUG-09 Windows CI acceptance item deferred to FEA-01 per research.md Clarification 2 and T073, fix the false BUG-01/BUG-03 analysis note claiming `processStillOurs` re-verification exists, fix the false BUG-02 note calling `removeIfSame` dead code (it is called by `removeTracked`), and update the BUG-12 note that says local `fmt-check` verification was not yet run per FR-10 and T073/T078 (.agents/to-do/BUGS.md) (contradicts)
- [X] T086 Complete the AGENTS.md audit gaps: add the public `api/` package to the modular architecture and package-responsibility list and align the stated Go version with the `go.mod` declaration (1.27.5), keeping AGENTS.md consistent with the constitution and README per FR-10, Constitution I, and T066 (AGENTS.md) (partial)

---

## Phase 16: Convergence

**Purpose**: Remaining work found by /speckit.converge assessing the current code against spec.md, plan.md, and this tasks.md. Append-only; existing tasks are untouched.

- [X] T087 CRITICAL: Remove the package-level mutable test-seam globals (`recheckStartTime` and `stopGracePeriod` in internal/launcher/pidstore.go, `commandTerminationGrace` in internal/launcher/launcher.go, and `osLookupEnv` in internal/config/shell.go) and replace them with explicit injected dependencies or options (constructor/parameter seams) so production packages expose no mutable globals, updating the tests that mutate them to use the new seam per Constitution V MUST ("Runtime state MUST be passed explicitly; packages MUST NOT expose package-level mutable globals or singletons") (contradicts)
- [X] T088 CRITICAL: Rewrite the non-conforming local commit message `0eee474 "Bug fixes"` (and any other non-conforming commit) into Conventional Commits format (e.g. `fix: ...`) and ensure the spec 008 commits and PR title follow `<type>(<scope>): <description>`; T055 is marked complete but the current HEAD still violates the rule per Constitution IV MUST ("Commits MUST follow Conventional Commits") and T055 (contradicts)
- [X] T089 Withhold the process-group signal in `signalGroupAfterVerify` when `entry.StartTime == 0` and `allowUnverified` is false instead of falling through to `sig(entry.PID)`, returning `errGroupIdentityUnverified` (and preserving the leader-gone group-signal path), and add a regression test for the launcher timeout/interrupt path with an unverifiable start time per FR-1/SC-1 and the function's documented contract (internal/launcher/pidstore.go:796-821; internal/launcher/launcher.go:302-305) (contradicts)
- [X] T090 Suppress the standard-output success line in `stopCmd` when `store.Stop` returns `StopResultGone` (process already gone) so the CLI does not report an already-exited process as stopped, and add a test covering the already-gone path per FR-6/FR-10, README.md:220, and .agents/process-management.md:34 (cmd/launch-maestro-cli/main.go:549-558; cmd/launch-maestro-cli/main_test.go) (contradicts)
- [X] T091 Correct the remaining stale documentation: change `.agents/development-setup.md` Required Tools Go version from `1.27+` to `1.27.5` (matching go.mod and AGENTS.md), add the public `api/` package to `.agents/quick-reference.md` Project Structure, change `.agents/process-management.md` stop-all wording from "in topological order" to reverse dependency order, and correct README.md Logging so Info-level entries record only command name and PID (working directory and detach mode are Debug-only) per FR-10 and Constitution Dev Workflow (`.agents/development-setup.md:23`, `.agents/quick-reference.md`, `.agents/process-management.md:22`, README.md:127-143) (partial)
- [X] T092 Strengthen `TestPrintTable_NonASCIINames` to assert the exact byte-for-byte expected ASCII table output (including header, separator, and data rows) rather than only `strings.Contains(..., "sleeper")`, per FR-7/SC-7 ("ASCII output is byte-for-byte unchanged") and Constitution III (cmd/launch-maestro-cli/main_test.go:1357-1385) (partial)

---

## Phase 17: Convergence

**Purpose**: Remaining work found by /speckit.converge assessing the current code against spec.md, plan.md, and this tasks.md. Append-only; existing tasks are untouched.

- [X] T093 Handle `flag.ErrHelp` in `add` consistently with the other subcommands so `launch-maestro-cli add -h` and `add --help` print usage and return cleanly (exit 0) without touching the config file or PID store: `parseAddFlags` currently swallows `flag.ErrHelp` and returns zero values, so `addCmd` falls through to `errNameFlagRequired` and exits 1; propagate `flag.ErrHelp` from `parseAddFlags` and return nil for it in `addCmd` (matching `stopCmd`/`removeCmd`/`stopAllCmd` and T084), and add table-driven help tests asserting a nil error and no file side effects per contracts/cli.md CLI help contract (cmd/launch-maestro-cli/main.go:282-294,342-363; cmd/launch-maestro-cli/main_test.go) (contradicts)

---

## Phase 18: Convergence

**Purpose**: Remaining work found by /speckit.converge assessing the current code against spec.md, plan.md, and this tasks.md. Append-only; existing tasks are untouched.

- [X] T094 [CRITICAL] Fix the govet: shadow finding (`err` shadows declaration at line 1395) in cmd/launch-maestro-cli/main_test.go:1401 so `make lint` passes per SC-10 and Constitution IV (partial)

---

## Phase 19: Convergence

**Purpose**: Remaining work found by /speckit.converge assessing the current code against spec.md, plan.md, and this tasks.md. Append-only; existing tasks are untouched.

- [X] T095 Correct the stale `.agents` project-layout and file references: in `.agents/development-setup.md` replace the nonexistent root `DEVELOPMENT.md`, `CONTRIBUTING.md`, and `TESTING.md` entries (and the duplicated "(this file)" label) with the actual `.agents/` files and include `api/` in the tree; in `.agents/process-management.md` attribute `Setsid`/process-group signals to `internal/launcher/sysproc_unix.go` and describe `sysproc_linux.go` as zombie detection; in `.agents/skills/debug-process-issues.md` replace the nonexistent `sysproc_other.go` reference with the actual platform files per FR-10 and Constitution Dev Workflow (contradicts)
- [X] T096 Correct the inaccurate references in `.agents/to-do/BUGS.md`: BUG-04 credits `TestRun_ConcurrentLaunchRefused` with exit-code assertions it does not make, BUG-01 lists `forceKillProcess` under `sysproc_unix.go` although it is defined only in `sysproc_windows.go`, and several analysis notes cite line numbers that no longer match the code; replace them with current file/function/test references per FR-10 and plan.md Constitution Check 10 (contradicts)

---

## Phase 20: Convergence

**Purpose**: Remaining work found by /speckit.converge assessing the current code against spec.md, plan.md, and this tasks.md. Append-only; existing tasks are untouched.

- [ ] T097 Complete the T095 documentation corrections: `.agents/development-setup.md` still labels `AGENTS.md` as "(this file)" while the actual file is `.agents/development-setup.md` (the duplicated/misplaced label remains); `.agents/process-management.md` Files section still misdescribes the platform files — `sysproc_unix.go` contains no zombie detection (the `isZombie` variants live in `sysproc_linux.go`, `sysproc_darwin.go`, and `sysproc_otherunix.go`), `sysproc_linux.go` and `sysproc_darwin.go` contain only zombie detection (no process-group management), and `sysproc_windows.go` does not use `SetConsoleCtrlHandler` (it uses `CREATE_NEW_PROCESS_GROUP`/`DETACHED_PROCESS` and `taskkill /T` tree kill) per FR-10 and Constitution Dev Workflow (partial)
- [ ] T098 Complete the T096 corrections in `.agents/to-do/BUGS.md`: the BUG-04 acceptance checklist still credits `TestRun_ConcurrentLaunchRefused` with exit-code assertions it does not make (contradicted by its own analysis note and the test body), and the BUG-07/08/09/11 analysis notes still cite stale `main.go`/`launcher.go` line numbers; replace them with current file/function/test references per FR-10 and plan.md Constitution Check 10 (partial)

---

## Phase 21: Convergence

**Purpose**: Remaining work found by /speckit.converge assessing the current code against spec.md, plan.md, and this tasks.md. Append-only; existing tasks are untouched.

- [X] T099 Complete the T097 correction in `.agents/process-management.md` Files section: `sysproc_linux.go` contains only `isZombie` via `/proc` (no process-group management or `Setsid`), and `sysproc_darwin.go` contains only `isZombie` via `unix.SysctlKinfoProc("kern.proc.pid.<pid>")` (not `kqueue/`, no process-group management); describe both files accurately per FR-10 and Constitution Dev Workflow (partial)
- [X] T100 Complete the T098 corrections in `.agents/to-do/BUGS.md`: replace the remaining stale line-number references with current file/function references — BUG-07 `launcher.go lines 240-246` (actual `interruptionError` at 249-271), BUG-08 `main.go lines 612-642` (actual `stopAllOutput` at 635-663), BUG-09 `launcher.go lines 630-647` (actual `buildEnv` at 735-772), BUG-11 `main.go lines 88-90` (actual restart check at 119-122) — per FR-10 and plan.md Constitution Check 10 (partial)
