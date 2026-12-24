---

description: "Task list for the seven open review defects (BUG-4 … BUG-10)"
---

# Tasks: Fix Remaining Code-Review Bugs

**Input**: Design documents from `/specs/006-fix-review-bugs/`

**Prerequisites**: plan.md (required), spec.md (required for user stories), research.md, data-model.md, contracts/, quickstart.md

**Tests**: Test tasks are included because the specification requires them: FR-021 asks for an automated check for every defect that fails without the fix and passes with it, and the constitution (Principle III) requires a test in the same package for every changed behavior.

**Organization**: Tasks are grouped by user story to enable independent implementation and testing of each story.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (e.g., US1, US2, US3)
- Include exact file paths in descriptions

## Path Conventions

Single Go project at the repository root:

- `internal/config/` — configuration types, YAML parsing, environment expansion, shell invocation
- `internal/launcher/` — process execution, dependencies, context and signal management, tracking file
- `cmd/launch-maestro-cli/` — flag parsing, wiring, graceful shutdown
- `api/` — the public package
- `internal/logger/` — structured logging (not changed by this feature)

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Establish the baseline and the reproduction of the seven defects before anything is changed.

- [X] T001 Verify the baseline of the untouched tree: `make fmt && make vet && make test && make lint` and `make cross-build` must pass — `Makefile` (repository root)
- [X] T002 [P] Record the current, defective behavior of each of the seven defects with the reproduction commands of the quickstart, one defect per command, so that every fix has a "before" — `specs/006-fix-review-bugs/quickstart.md`

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: The shared spines that more than one user story builds on.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete.

- [X] T003 [P] Extend the shared helper in `internal/config/shell.go` with a platform-independent command-line builder: a function that takes the raw command, the arguments and the shell binary and returns the payload, so that the Unix and the Windows files share one signature and the encoder can be tested on every platform (the per-command shell choice is added by T037, not here) (cites `data-model.md` "Shell invocation.cmd" and "Shell invocation.args")
- [X] T004 [P] Introduce the stop-options type and thread it through the internal stop signatures of the store and of the launcher, with the current behavior unchanged as the default (cites `data-model.md` "Stop options.allowUnverified") — `internal/launcher/pidstore.go`, `internal/launcher/launcher.go`
- [X] T005 [P] Add the advisory file-lock helper with its build-tagged platform files: `unix.Flock` on the Unix-like systems, `windows.LockFileEx` on Windows, and a no-op that reports the failure on the other platforms — `internal/launcher/filelock_unix.go`, `internal/launcher/filelock_windows.go`, `internal/launcher/filelock_other.go`

**Checkpoint**: Foundation ready — the user story implementation can now begin.

---

## Phase 3: User Story 1 - Concurrent runs keep every tracked process (Priority: P1) 🎯 MVP

**Goal**: The tracking file keeps every entry when several invocations of the tool write it at the same time (FR-001, FR-002, FR-028).

**Independent Test**: Start several tool invocations that record different commands into the same tracking file at the same time, then verify that every recorded command is still listed afterwards. See `contracts/tracking-file.md`.

### Tests for User Story 1 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [X] T006 [US1] Write the failing test: ten concurrent store instances that record different commands into one file lose no entry, repeated 100 times (SC-002) — `internal/launcher/pidstore_test.go`
- [X] T007 [US1] Write the failing test: a tracking file that cannot be locked produces the warning, is still written and stays readable — `internal/launcher/pidstore_test.go`

### Implementation for User Story 1

- [X] T008 [US1] Serialize the read-modify-write of the tracking file under the lock and merge the entries that were read under the lock into the entries the store already knows, so that the entries of another invocation survive (cites `data-model.md` "Tracking file and lock file", the write sequence and the merge rule) — `internal/launcher/pidstore.go`
- [X] T009 [US1] Warn that the file cannot be locked and that concurrent invocations may lose entries, record the command anyway and leave the file readable and undamaged (FR-028) (cites `data-model.md` "Tracking file and lock file", the rule for a file system that cannot lock) — `internal/launcher/pidstore.go`
- [X] T010 [US1] Verify the story: `go test -race -run TestPIDStore ./internal/launcher/` passes, and the reader never observes a partially written file — `internal/launcher/pidstore_test.go`

**Checkpoint**: At this point, User Story 1 should be fully functional and testable independently.

---

## Phase 4: User Story 2 - Stopping never touches an unrelated process (Priority: P1)

**Goal**: The tool signals only the process it launched, refuses to signal a process whose identity it cannot confirm, and lets the operator override that refusal for one named command (FR-003 … FR-006, FR-027).

**Independent Test**: Prepare tracking entries whose process identifier no longer belongs to the launched process (a reused identifier, and a legacy entry without a verifiable identity), run the stop operation, and verify that no unrelated process was signaled. See `contracts/process-stopping.md`.

### Tests for User Story 2 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [X] T011 [US2] Write the failing tests for the four identity states — tracked, gone, reused and unverifiable — including an entry that carries no start time, and the test that every entry the store writes carries the start time that identifies the process instance (FR-006) — `internal/launcher/pidstore_test.go`
- [X] T012 [US2] Write the failing test: an entry whose identity cannot be verified is signaled only when the override is given, and the loud warning is written before the signal — `internal/launcher/pidstore_test.go`

### Implementation for User Story 2

- [X] T013 [US2] Refuse to signal an entry whose identity cannot be verified, keep the entry in the tracking file, warn and report the command as not stopped (cites `data-model.md` "Tracked process record.startTime", the rule that an entry without a start time is unverifiable, and "Stop options.allowUnverified") — `internal/launcher/pidstore.go`
- [X] T014 [P] [US2] Pin the process instance with a `pidfd` and signal through it, so that an identifier that is recycled after the handle was opened can never receive the signal (cites `data-model.md` "Tracked process record.pid") — `internal/launcher/procid_linux.go`
- [X] T015 [P] [US2] Pin the process instance with a Windows process handle and terminate through it, so that the process object stays the same between the check and the signal — `internal/launcher/procid_windows.go`
- [X] T016 [P] [US2] Fall back to the strongest available check on the remaining platforms: compare the start time again immediately before the signal — `internal/launcher/procid_other.go`
- [X] T017 [US2] Signal the tracked process through the pinned handle and the process group as before (cites `data-model.md` "Tracked process record.pid") — `internal/launcher/pidstore.go`
- [X] T018 [P] [US2] Add the override to the command line as `stop --force-unverified`, with the loud warning before the signal and no override on `stop-all` — `cmd/launch-maestro-cli/main.go`
- [X] T019 [P] [US2] Add the additive public method `StopUnverified(ctx, name)` and keep `Runner.Stop(ctx, name)` unchanged, because the exported surface of a released library is not changed in place (cites `data-model.md` "Stop options.allowUnverified") — `api/api.go`
- [X] T020 [US2] Verify the story: `go test -race ./internal/launcher/ ./api/ ./cmd/launch-maestro-cli/` passes, no unrelated process is signaled in the 100 attempts of SC-003, and in the 100 attempts of SC-004 the process is signaled 0 times without the override, is signaled with the override, and the loud warning is reported in both cases — `internal/launcher/pidstore_test.go`

**Checkpoint**: At this point, User Stories 1 AND 2 should both work independently.

---

## Phase 5: User Story 3 - Windows shell mode passes arguments through unchanged (Priority: P1)

**Goal**: Every argument reaches the command exactly as it was configured, and no argument can start, chain or inject a second command (FR-007 … FR-009, FR-025).

**Independent Test**: Run a command in Windows shell mode with arguments that contain spaces, embedded quotes, percent and exclamation variable syntax and shell metacharacters, and verify that the command receives them byte for byte. See `contracts/shell-mode.md`.

### Tests for User Story 3 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [X] T021 [US3] Write the failing table-driven test for the encoded command line, with the expected payload for spaces, an embedded quote, `%VAR%`, `!VAR!`, `&`, `|`, `<`, `>`, `^`, an empty argument and an argument with a newline, and the test that a raw command string with a pipe, a redirection and a chaining still reaches the shell unchanged (FR-017) — `internal/config/shell_test.go`
- [X] T022 [US3] Write the failing test for the detection of the percent references: a reference to a variable that is set is reported, a reference to a variable that is not set and an exclamation reference are not — `internal/config/shell_test.go`

### Implementation for User Story 3

- [X] T023 [US3] Implement the encoder that serves both parsers: the C runtime rules for the argument, then a caret in front of every metacharacter that lies outside a `cmd.exe` quoted region, with the regions counted the way `cmd.exe` counts them (cites `data-model.md` "Shell invocation.args", the rule that every argument reaches the command exactly as it was configured) — `internal/config/shell.go`
- [X] T024 [US3] Build the Windows payload: the raw command, then the encoded arguments, wrapped in one pair of double quotes and started with `cmd.exe /S /C`, so that a raw command that is a quoted path stays intact — `internal/config/shell_windows.go`
- [X] T025 [US3] Detect the arguments that carry a percent reference to a variable that is set in the environment of the command, where the `env` map of the command takes precedence over the environment of the process (cites `data-model.md` "Shell invocation.args", the rule for the percent references) — `internal/config/shell_windows.go`
- [X] T026 [US3] Warn about those arguments before the command starts and let the run continue (FR-025). The warning names the command, the position of the argument and the reference itself, never the text of the argument, because an argument may carry a value of the command's `env` map and the constitution forbids writing environment values to the log — `internal/launcher/launcher.go`
- [X] T027 [US3] Write the Windows-only verification: decode the encoded command line with `windows.DecomposeCommandLine` — the real `CommandLineToArgvW` — and start a real child process through `cmd.exe` to compare the arguments it receives with the configured ones — `internal/config/shell_windows_test.go`
- [X] T028 [US3] Verify the story: `go test -race ./internal/config/` passes on every platform, and the Windows-only test passes on a Windows host (SC-005) — `internal/config/shell_test.go`

**Checkpoint**: All three P1 stories are now independently functional.

---

## Phase 6: User Story 4 - Environment defaults resolve as documented (Priority: P2)

**Goal**: `${VAR:-default}` uses the default when the variable is unset or empty, a default may contain further references, and an unsupported form is reported by its form instead of by a variable that does not exist (FR-010 … FR-014).

**Independent Test**: Load configurations that use the default-value form with the variable unset, set to an empty value and set to a real value, and verify the expanded result and the reported warnings. See `contracts/environment-expansion.md`.

### Tests for User Story 4 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [X] T029 [US4] Write the failing table-driven test for every form: `$VAR`, `${VAR}`, `${VAR:-default}`, `${VAR:?message}`, `$$`, a `$` that cannot start a name, and an unsupported form (cites `data-model.md` "Environment reference.form") — `internal/config/env_test.go`
- [X] T030 [US4] Write the failing tests for the nested default, for a default that is only evaluated when it is used, for the missing-variable warning that is suppressed when a default is used, and for the preserved behavior of the required form (cites `data-model.md` "Environment reference.operand") — `internal/config/env_test.go`

### Implementation for User Story 4

- [X] T031 [US4] Implement the scanner that recognizes the four forms itself, so that a nested default is possible and an unsupported form is recognizable, with the name taken as the longest run of `[A-Za-z_][A-Za-z0-9_]*` (cites `data-model.md` "Environment reference.form", "Environment reference.name" and "Environment reference.operand") — `internal/config/env.go`
- [X] T032 [US4] Report an unsupported form with a warning that names the form, suppress the missing-variable warning when a default is used, and collect the warnings of the configuration (cites `data-model.md` "Environment reference.raw") — `internal/config/env.go`, `internal/config/config.go`
- [X] T033 [US4] Keep the required form failing the configuration with the same error and the same wrapping, so that the existing behavior is preserved (FR-014) — `internal/config/env.go`
- [X] T034 [US4] Verify the story: `go test -race -run TestResolveEnvVars ./internal/config/` passes, and the default is used in 100% of the cases of SC-006 — `internal/config/env_test.go`

**Checkpoint**: User Story 4 is independently functional.

---

## Phase 7: User Story 5 - Shell mode uses a predictable shell (Priority: P2)

**Goal**: Shell mode runs the command in the documented shell instead of the login shell of the user, and the user can name the shell per command (FR-015 … FR-017, FR-026).

**Independent Test**: Run the same shell-mode configuration under a login shell with different syntax and compare the result with the documented behavior. See `contracts/shell-mode.md`.

### Tests for User Story 5 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [X] T035 [US5] Write the failing test: the default shell is `/bin/sh` and not the shell of the login environment, the named shell is used, and two commands of one configuration may name different shells (cites `data-model.md` "Shell invocation.shellPath") — `internal/config/config_test.go`

### Implementation for User Story 5

- [X] T036 [P] [US5] Add the `shell_path` field next to `shell` and the warning for a field that has no effect, without expanding its value (cites `data-model.md` "Shell invocation.shellPath", the rule that it is not expanded and the rule that it has an effect only together with `shell`) — `internal/config/config.go`
- [X] T037 [US5] Use the chosen shell, and the documented default of the platform when the field is absent: `/bin/sh` on the Unix-like systems, `cmd.exe` on Windows; the shell of the login environment is never consulted (cites `data-model.md` "Shell invocation.shell" and "Shell invocation.shellPath") — `internal/config/shell_unix.go`, `internal/config/shell_windows.go`
- [X] T038 [P] [US5] Add the `--shell_path` flag to `add` and carry the value into the written command, so that a command created from the command line can carry the shell choice (FR-026) — `cmd/launch-maestro-cli/main.go`
- [X] T039 [US5] Verify the story: `go test -race ./internal/config/ ./cmd/launch-maestro-cli/` passes, and the same configuration behaves the same under a login shell with different syntax — `internal/config/config_test.go`

**Checkpoint**: User Story 5 is independently functional.

---

## Phase 8: User Story 6 - An interrupted run reports what happened (Priority: P2)

**Goal**: An interrupted run names every command it did not start, writes each skipped command to the structured log, and ends with a non-zero status (FR-018 … FR-020).

**Independent Test**: Interrupt a run while it waits for dependencies and while it waits for a delay, and verify the exit status and the reported command states. See `contracts/interrupted-runs.md`.

### Tests for User Story 6 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [X] T040 [US6] Write the failing test: the interruption while a dependency is waited for names the skipped command, writes it to the structured log and returns an error that wraps `context.Canceled` — `internal/launcher/launcher_test.go`
- [X] T041 [US6] Write the failing test: the interruption while a delay is waited for starts no process, and no command is started after the interruption — `internal/launcher/launcher_test.go`

### Implementation for User Story 6

- [X] T042 [US6] Report every command that was not started because of the interruption: collect the names, write one structured log entry per skipped command, and return an error that wraps `context.Canceled` and names them (cites `data-model.md` "Command state during a run.skipped-interrupted") — `internal/launcher/launcher.go`
- [X] T043 [US6] Check the context before starting a detached process, so that no process is started after the interruption — `internal/launcher/launcher.go`
- [X] T044 [US6] Print the report on standard error as part of the error message and end the run with a non-zero status, without the success message of a finished run — `cmd/launch-maestro-cli/main.go`
- [X] T045 [US6] Verify the story: `go test -race ./internal/launcher/ ./cmd/launch-maestro-cli/` passes, and the interrupted run ends with a non-zero status in 100% of the scenarios of SC-007 — `internal/launcher/launcher_test.go`

**Checkpoint**: All user stories are now independently functional.

---

## Phase 9: Polish & Cross-Cutting Concerns

**Purpose**: The obligations that span more than one user story.

- [X] T046 Update the README: the forms of the environment expansion, the selection of the shell, the quoting rules of every platform with the limitation that remains, the identity policy of the stop path including the residual risk of the platforms that have no race-free handle (FR-004), the override, the exit status of an interrupted run, and the note that the shell of the login environment is no longer used (FR-022) — `README.md`
- [X] T047 [P] Update the process-management guide with the lock, the identity states and the override — `.agents/process-management.md`
- [X] T048 [P] Update the API guide with the new public method and the fact that `Stop` keeps its signature — `.agents/api-package.md`
- [X] T049 [P] Update the quick reference with the new configuration field and the new flag — `.agents/quick-reference.md`
- [X] T050 [P] Show the new field and the default form in the example configuration — `config.example.yaml`
- [X] T051 Mark BUG-4 … BUG-10 as resolved in the tracker and tick their regression-test entries, leaving BUG-1, BUG-2, BUG-3, the recommendations R1–R21 and the backlog F1–F30 untouched (FR-023) — `.agents/to-do/BUGS.md`
- [X] T052 Run the full verification loop: `make fmt && make vet && make test && make lint` and `make cross-build` must pass, and `make coverage` must show `config` at or above 90%, `launcher` at or above 80%, `logger` at or above 70% and the project at or above 80% — `Makefile` (repository root)
- [X] T053 Run the validation scenario of the quickstart for each of the seven defects and compare the observed output with the expected output of the contracts — `specs/006-fix-review-bugs/quickstart.md`
- [X] T054 Confirm that no commit was created and that the working tree holds only the files of this feature, as FR-024 of the specification requires — `specs/006-fix-review-bugs/spec.md`

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies - can start immediately
- **Foundational (Phase 2)**: Depends on Setup completion - BLOCKS all user stories
- **User Stories (Phase 3+)**: All depend on the Foundational phase completion
  - The stories are ordered by the priority of the specification: US1, US2, US3 (P1), then US4, US5, US6 (P2)
  - They can be worked in parallel only where they do not touch the same file — see the file conflicts below
- **Polish (Final Phase)**: Depends on all the desired user stories being complete

### User Story Dependencies

- **User Story 1 (P1)**: Can start after the Foundational phase - no dependency on another story
- **User Story 2 (P1)**: Can start after the Foundational phase - it writes the tracking file as well, so it benefits from the lock of US1, but it does not require it
- **User Story 3 (P1)**: Can start after the Foundational phase - no dependency on another story
- **User Story 4 (P2)**: Can start after the Foundational phase - no dependency on another story
- **User Story 5 (P2)**: Can start after the Foundational phase - no dependency on another story
- **User Story 6 (P2)**: Can start after the Foundational phase - no dependency on another story

### File conflicts between stories

The stories are independent in behavior but not in files. These pairs must be worked in sequence, not in parallel:

| Stories | Shared file | Order |
|---|---|---|
| US1 and US2 | `internal/launcher/pidstore.go` | US1, then US2 |
| US3 and US5 | `internal/config/shell.go`, `internal/config/shell_windows.go`, `internal/config/shell_unix.go` | US3, then US5 |
| US4 and US5 | `internal/config/config.go` | US4, then US5 |
| US2, US5 and US6 | `cmd/launch-maestro-cli/main.go` | in the phase order above |

### Within Each User Story

- Tests are written and FAIL before the implementation
- The platform-specific files are written after the shared file they implement
- The public surface is changed additively, never in place
- The story is complete before moving to the next priority

### Parallel Opportunities

- T002, T003, T004 and T005 can run in parallel (the files are disjoint)
- T014, T015 and T016 can run in parallel (one file per platform)
- T018 and T019 can run in parallel (the CLI and the public package)
- T036 and T038 can run in parallel (the configuration and the CLI)
- T047, T048, T049 and T050 can run in parallel (four different documents)
- The test tasks of a story can run in parallel with each other only when they touch different files; within one test file they are sequential

---

## Parallel Example: User Story 2

```bash
# Launch the platform-specific process handles together:
Task: "Pin the process instance with a pidfd and signal through it — internal/launcher/procid_linux.go"
Task: "Pin the process instance with a Windows process handle and terminate through it — internal/launcher/procid_windows.go"
Task: "Fall back to the strongest available check on the remaining platforms — internal/launcher/procid_other.go"

# Launch the two user-facing surfaces of the override together:
Task: "Add the override to the command line as stop --force-unverified — cmd/launch-maestro-cli/main.go"
Task: "Add the additive public method StopUnverified(ctx, name) — api/api.go"
```

## Parallel Example: User Story 1

```bash
# The platform-specific lock helper of the Foundational phase runs alone:
Task: "Add the advisory file-lock helper with its build-tagged platform files — internal/launcher/filelock_unix.go, internal/launcher/filelock_windows.go, internal/launcher/filelock_other.go"

# The story itself is sequential: the two test tasks share one file, and the
# implementation tasks change the file the tests pin.
Task: "Write the failing test: concurrent store instances that record different commands into one file lose no entry — internal/launcher/pidstore_test.go"
Task: "Serialize the read-modify-write of the tracking file under the lock — internal/launcher/pidstore.go"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1: Setup
2. Complete Phase 2: Foundational (CRITICAL - blocks all stories)
3. Complete Phase 3: User Story 1
4. **STOP and VALIDATE**: Test User Story 1 independently
5. The P1 set is the real safety value of this feature: US1, US2 and US3 together

### Incremental Delivery

1. Complete Setup + Foundational → Foundation ready
2. Add US1 → Test independently → the tracking file survives concurrent invocations (MVP!)
3. Add US2 → Test independently → no unrelated process is ever signaled
4. Add US3 → Test independently → the arguments arrive unchanged on Windows
5. Add US4 → Test independently → the environment defaults resolve as documented
6. Add US5 → Test independently → the shell of the shell mode is predictable
7. Add US6 → Test independently → an interrupted run reports what it did not start
8. Each story adds value without breaking the previous ones

### Parallel Team Strategy

With multiple developers, and only where the files do not overlap:

1. Team completes Setup + Foundational together
2. Developer A: US1 (`internal/launcher/pidstore.go`)
3. Developer B: US3 (`internal/config/shell*.go`)
4. Developer C: US4 (`internal/config/env.go`, `internal/config/env_test.go`)
5. US2 waits for US1 (`internal/launcher/pidstore.go`), US5 waits for US3 and US4, US6 waits for nothing but shares the CLI file with US2 and US5

---

## Notes

- [P] tasks = different files, no dependencies
- [Story] label maps the task to a specific user story for traceability
- Each user story is independently completable and testable
- Verify that the tests fail before implementing
- **No commit is created for this feature** (FR-024): the work stays in the working tree so that it can be reviewed before it is committed. The usual "commit after each task" step is replaced by a checkpoint that reports the state of the working tree.
- The Windows-only checks of T027 and T028 need a Windows host. The CI of the project runs its test job on Ubuntu only; the recommendation R18 and the backlog item F17 track the restoration of a Windows runner, and both are outside the scope of this feature.
- The reviewer-owned checklist `checklists/safety-and-contracts.md` holds the open requirements-quality questions. Four of them touch the requirements that this task list implements: CHK012 and CHK035 (the exception set of FR-007 is closed in `contracts/shell-mode.md` and in research.md R-010/R-011), CHK013 (the scope of FR-007 for a shell other than `cmd.exe`), CHK034 (the set of commands an interrupted run names, decided in `contracts/interrupted-runs.md`) and CHK036 (the automated check of BUG-5 runs on a Windows host, as described above). They are the reviewer's to close.

## Phase 10: Convergence

- [X] T055 Fix the darwin/other `processHandle` so it exposes `ok` and `confirmed` and `make cross-build` passes for linux, darwin and windows on amd64 and arm64 with CGO_ENABLED=0 (Constitution VI / T052) (contradicts)
- [X] T056 Wire the cmd.exe + C-runtime encoder into the Windows shell invocation (`encodeWindowsCommandLine`, caret escaping of metacharacters outside quoted regions, `cmd.exe /S /C` wrapping) so arguments arrive byte-for-byte and no metacharacter chains a second command (FR-007/FR-008 / T023/T024) (contradicts)
- [X] T057 Fix all `golangci-lint` issues: cyclop on LaunchAll, launchCommand and Stop; nlreturn (5 spots); unused symbols (windowsMetacharacters, isWindowsMetacharacter, encodeWindowsArgument, encodeWindowsCommandLine, percentReferences, osLookupEnv) so `make lint` passes (Constitution IV / T052) (contradicts)
- [X] T058 Surface unsupported environment-reference forms as `Config.Warnings` in `resolveEnvVars` so they are reported by their form instead of silently expanding to empty (FR-013 / T032) (partial)
- [X] T059 Emit the pre-start percent-reference warning on Windows shell mode naming the argument position and the reference (never the argument text), and let the run continue (FR-025 / T026) (missing)
- [X] T060 Add the Windows shell-encoding automated checks: table-driven byte-for-byte cases (spaces, embedded quotes, %VAR%, !VAR!, &, |, <, >, ^, empty argument, newline) plus a Windows-only test decoding with CommandLineToArgvW and starting a real child process through cmd.exe (FR-021 / SC-005 / T021/T022/T027/T028) (missing)
- [X] T061 Document /bin/sh as the default shell, the `shell_path` field, the Windows quoting limits and remaining exception, the stop identity policy and the `--force-unverified` override, and the interrupted-run exit status in README.md, `.agents/process-management.md`, `.agents/api-package.md` and `.agents/quick-reference.md` (FR-009/FR-022 / SC-008 / T046-T049) (missing)
- [X] T062 Reconcile the committed feature branch with the uncommitted-working-tree requirement (FR-024 / T054): the spec and task list require changes to stay uncommitted in the working tree, but BUG-1..BUG-2 commits and a push exist (contradicts)
  - **Reconciliation (deviation note):** the two commits that were already on `origin/006-fix-review-bugs` (`da35a5b`, `826e11b`) stay in the history; rewriting pushed history was rejected as destructive. The changes of this phase stay uncommitted in the working tree, which is what FR-024 requires of them. No further commit or push is made for this feature.
- [X] T063 Add interruption-during-dependency-wait and delay-wait tests: an error naming every skipped command wrapping context.Canceled, one structured log entry per skipped command, a non-zero exit status, and no process started after interruption (FR-018/FR-019/FR-020 / SC-007 / T040/T041) (missing)
- [X] T064 Add unverifiable-identity tests: an entry carried without start time is not signaled and stays in the store with a warning; entries written by Put carry startTime; the `--force-unverified` flag and `StopUnverified` override signal with a loud warning (FR-005/FR-006/FR-027 / SC-004 / T011/T012/T020) (missing)
- [X] T065 Add default-shell tests: `/bin/sh` is used instead of `$SHELL`, a per-command `shell_path` overrides the default, and two commands in one config may name different shells (FR-015/FR-016 / T035) (missing)
- [X] T066 Report stop outcomes truthfully: a process left untouched because its identity is unverifiable (no override) or because its PID was reused must be reported as not stopped, not as "stopped" (FR-005) (contradicts)
- [X] T067 Update `.agents/to-do/BUGS.md` to describe the actual resolved state of BUG-5/BUG-7 etc., keeping BUG-1, BUG-2, BUG-3, R1–R21 and F1–F30 untouched (FR-023 / T051) (contradicts)

## Phase 11: Convergence

- [X] T068 Quote a Windows argument that carries an embedded double quote but no space or tab, so that `cmd.exe` and `CommandLineToArgvW` cannot strip or re-split it, and add table cases plus a Windows-only case for such an argument to the encoder and byte-for-byte checks (FR-007/FR-021 / SC-005 / T021/T028) (partial)
  - **Result**: `encodeWindowsArgument` now quotes an argument that carries any of a space, a tab or a double quote; table cases `say"hi"`, `a"b` and `a"b&c` were added to `internal/config/shell_test.go`, and the Windows-only cases `an embedded quote without a space` and `quotes without spaces` to `internal/config/shell_windows_test.go`.
- [X] T069 Reconcile the delivery form of the feature with FR-024: the working tree is clean and the changes are committed and pushed as `df33b03`, while the requirement demands they stay uncommitted — restore the uncommitted form or record the deviation (FR-024 / T054/T062) (contradicts)
  - **Reconciliation (deviation note):** the changes of the feature were committed as `df33b03` and pushed, and the follow-up note as `9d3e2b8`. Rewriting that pushed history was rejected for the same reason as in T062: it is destructive and it would diverge from `origin/006-fix-review-bugs`. The deviation from FR-024 is therefore recorded here instead of being repaired. The changes of this convergence phase (T068, T070–T073) are left uncommitted in the working tree, which is the form FR-024 requires of them.
- [X] T070 Document in README.md which identity check each platform uses (pidfd on Linux, process handle on Windows, start-time comparison elsewhere) and the residual window that the comparison leaves on platforms without a non-recyclable handle (FR-004 / SC-008 / T046) (partial)
  - **Result**: the `stop` / `stop-all` section of `README.md` now carries a per-platform table (Linux: `pidfd`; Windows: process handle; macOS and other platforms: start-time comparison, with the residual window of one `kill` call) and the fallback when a pinned handle cannot be opened.
- [X] T071 Run the concurrency check of SC-002 for the 100 consecutive repetitions it requires instead of the reduced count, and record the result (SC-002 / T008) (partial)
  - **Result**: `TestPIDStore_ConcurrentStores` now repeats the scenario 100 times by default (20 under `-short`), and `go test -race -count=1 -run TestPIDStore_ConcurrentStores ./internal/launcher/` passed with `ok ... 71.590s` on 2026-12-24: zero entries lost in 100 repetitions of ten concurrent stores, 200 entries each.
- [X] T072 Report a percent reference to a variable that is set to an empty value, which `cmd.exe` still expands, and add a case for it (FR-025 / T026) (partial)
  - **Result**: `PercentReferences` reports a variable that is present in the environment of the command or of the process with an empty value, and the table of `TestPercentReferences` gained the cases `a variable that is set to an empty value` and `a variable of the env map that is set to an empty value`.
- [X] T073 Review the unrequested additions that no requirement asks for — the new `.agents/skills/autofix-lint.md` and the "Auto-fix Commands" section of `.agents/linting-config.md` — and justify or drop them (FR-022 / T046-T049) (unrequested)
  - **Decision**: dropped. FR-022 asks for the documentation of the behavior of the tool, not for a contributor lint workflow, and the two additions repeated each other. `.agents/skills/autofix-lint.md` was removed and the "Auto-fix Commands" section was removed from `.agents/linting-config.md`, which returns to its previous content (with a trailing newline).

## Phase 12: Convergence

- [X] T074 End an interrupted run with a non-zero status even when no command was skipped: `interruptionError` returns `nil` when the skipped list is empty, so a cancellation that arrives after the last command was started leaves the run reporting success — `cmd/launch-maestro-cli/main.go` prints "all commands started, shutting down" and exits 0, which contradicts the row "The last command has already been started when the interruption arrives … the run reports the interruption" of `contracts/interrupted-runs.md` and FR-020 (FR-020 / SC-007 / contracts/interrupted-runs.md "The exit status") (contradicts)
  - **Result**: `Launcher.interruptionError` takes the context and, when no command was skipped, returns `run interrupted: no command was started after the interruption` wrapping `ctx.Err()`; `LaunchAll` passes its context, so an interrupted run never ends with status 0. Covered by `TestLauncher_InterruptionError_InterruptionAfterLastCommandStarted`, `TestLauncher_InterruptionError_RunNotInterrupted` and `TestLauncher_LaunchAll_InterruptedDuringHealthCheck`; reverting the guard fails the first and the third.
- [X] T075 Correct the interrupted-run paragraph of README.md: it states that "commands that were already running are stopped", while only a command that runs without detaching is terminated — a detached process is released and outlives the run, as `contracts/interrupted-runs.md` "What the change does not do" states (FR-022 / SC-008 / contracts/interrupted-runs.md "What the change does not do") (contradicts)
  - **Result**: the paragraph now states that the interruption stops nothing that was already started: a `detach: true` command is released and outlives the run, while a `detach: false` command is a child of the tool and is terminated with the run after the grace period.
- [X] T076 Document the semantics of the default-value form in the environment section of README.md: the default is used when the variable is unset or empty and the value is used when it is non-empty, a reference inside a default is resolved only when the default is actually used, and `$$` is a literal dollar sign — the section lists the forms but states none of these rules (FR-010 / FR-011 / FR-012 / FR-022) (partial)
  - **Result**: the environment section gained five rules — the value of a variable that is set to an empty value (expanded without a warning), the default of `${VAR:-default}` used for an unset or empty variable, the default resolved only when it is used, `${VAR:?message}` failing on an unset or empty variable, and `$$` as a literal dollar sign. Checked against `internal/config/env.go` (`parseReference`, `resolvePlainReference`, `resolveDefaultReference`, `resolveRequiredReference`).
- [X] T077 Add the `--shell_path` row to the `add` command flag table of README.md; the flag exists in `cmd/launch-maestro-cli/main.go` and is documented in `contracts/cli-and-api.md`, but the user documentation does not mention it (FR-026 / FR-022 / contracts/cli-and-api.md "`add --shell_path`") (missing)
  - **Result**: the `add` flag table gained the `--shell_path` row, with the note that the setting has no effect without `--shell`.
- [X] T078 Add the missing automated checks of the per-command shell choice: the warning `command %q: shell_path has no effect unless shell is true` of `shellPathWithoutShell` and the path of `add --shell_path` that carries the value into the written command have no test, although both are new behavior (FR-016 / FR-021 / Constitution III) (missing)
  - **Result**: `TestLoad_WarnsShellPathWithoutShell` covers the warning (three cases, `shell: false`, omitted, `shell: true`), `TestAddCmd_WritesShellPath` checks the written command, and `TestAddCmd_WarnsShellPathWithoutShell` checks the printed warning. The duplicated body of `TestLoad_WarnsTimeoutWithDetach` moved to the shared `assertWarningTable`, which `dupl` required.
- [X] T079 Add the missing automated checks of the interrupted run: the pre-start context check of the detached branch, and the rule that a command skipped because a dependency failed is not part of the interruption report — every test of `internal/launcher/interrupt_test.go` uses `detach: false` and no test interrupts a run that has a failed dependency (FR-018 / FR-019 / FR-021) (missing)
  - **Result**: `TestLauncher_LaunchAll_InterruptedBeforeStartingDetachedCommand` interrupts the delay of a detached command (no PID tracked, one skip entry, no "command started in background"), and `TestLauncher_LaunchAll_DependencyFailureIsNotReportedAsInterruption` checks that the report names `delayed` and `waiting` and the failing command, never `dependent`.
- [X] T080 Add the CLI-level check of the interrupted run: no test asserts that the `run` path prints the report on standard error, writes no success line and returns the error that `main` turns into status 1, so the status of SC-007 has no check above the launcher (SC-007 / FR-020) (missing)
  - **Result**: `run` and `runCommand` take the context, `main` builds it with `signal.NotifyContext` and cancels it before `os.Exit` (required by `gocritic` `exitAfterDefer`). `TestRun_InterruptedReportsCommandsNotStarted` passes an already canceled context and checks the wrapped error, the `error running commands` prefix, the name of the command, the absence of the success line on standard error and the absence of the tracking file.
- [X] T081 Restore the documented verification loop: `make fmt` exits 127 because `goimports` is not installed, so `make fmt && make vet && make test && make lint` of Constitution IV cannot run and the completion of T001 and T052 has no evidence — install the tool and re-run the loop, or record the deviation (Constitution IV / T001 / T052) (partial)
  - **Result**: `goimports` is installed (`go install golang.org/x/tools/cmd/goimports@latest`, `$(go env GOPATH)/bin` on `PATH`). `make fmt && make vet && make test && make lint` passes: coverage api 91.0%, cmd 80.7%, config 94.1%, launcher 84.8%, logger 95.7%, total 87.8%; `golangci-lint` reports 0 issues; `make cross-build` builds the six targets. The loop runs the 100 repetitions of T071 (`internal/launcher` 81.3s).
- [X] T082 Make the sample line of the interrupted run in README.md match the text the CLI prints: the README omits the `error running commands: ` prefix that `cmd/launch-maestro-cli/main.go` adds and the contract shows, and neither sample carries the trailing text of the wrapped `context.Canceled` (FR-022 / SC-008 / contracts/interrupted-runs.md "The report") (partial)
  - **Result**: the sample line of README.md and both samples of `contracts/interrupted-runs.md` "The report" now carry the `error running commands: ` prefix and the `: context canceled` suffix of the wrapped error.
- [X] T083 Report the warnings of the configuration when a command is added: `Config.AddCommand` discards the warnings that `validate` returns and `add` never prints them, so `add --shell_path /bin/bash` without `--shell` writes a setting with no effect and says nothing, although `contracts/cli-and-api.md` documents the warning (FR-016 / Constitution VIII / contracts/cli-and-api.md "`add --shell_path`") (partial)
  - **Result**: `add` prints every warning of the configuration as `warning: <text>` after the file is saved, the shape `validate` uses, so a `shell_path` without `--shell` is reported; `TestAddCmd_WarnsShellPathWithoutShell` checks it.
- [X] T084 Align the warning texts with the contracts: the warnings of the untracked command and of the override name the command only in the `name` attribute (`cmd/launch-maestro-cli/main.go`, `internal/launcher/pidstore.go`), and the lock warning carries the path in the `path` attribute, while `contracts/process-stopping.md` "The messages" and `contracts/tracking-file.md` show the name and the path inside the message — align the code or the contracts (FR-022 / contracts/process-stopping.md "The messages") (partial)
  - **Decision**: the contracts were aligned with the code, because Constitution VII asks for structured attributes: `contracts/process-stopping.md` "The messages" now shows the `msg` texts, states that the name and the pid are attributes, and shows the override warning as a JSON entry; `contracts/tracking-file.md` shows the lock warning with its `path` attribute. The messages and the `pid` attribute of `pidstore.go` and `main.go` were left unchanged.
- [X] T085 State what an interruption during a readiness probe reports: `runCommand` records the command through `markFailed` with `command %q health check failed: context canceled`, so no interruption report is produced, and `contracts/interrupted-runs.md` "The situations" names the probe without saying what the run does — document the case or report it as an interruption (FR-018 / contracts/interrupted-runs.md "The situations") (partial)
  - **Result**: `contracts/interrupted-runs.md` gained the row for the readiness probe and the report without a skipped command, and README.md documents both cases. `TestLauncher_LaunchAll_InterruptedDuringHealthCheck` shows that the command is reported as `command "probed" health check failed: context canceled`, that the run reports the interruption without naming a skipped command and that no skip entry is written.
