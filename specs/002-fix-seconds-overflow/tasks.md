# Tasks: Reject Out-of-Range Delay and Timeout Values

**Input**: Design documents from `/specs/002-fix-seconds-overflow/`

**Prerequisites**: plan.md (required), spec.md (required for user stories), research.md, data-model.md, contracts/

**Tests**: Test tasks are included because FR-011 explicitly requires automated regression tests for an out-of-range `delay`, an out-of-range `timeout`, an out-of-range health-check value and an out-of-range command-line value.

**Organization**: Tasks are grouped by user story to enable independent implementation and testing of each story.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies on incomplete tasks)
- **[Story]**: Which user story this task belongs to (e.g., US1, US2, US3)
- Include exact file paths in descriptions

## Path Conventions

- **Single project**: repository root is the Go module root; source under `internal/config/`, `cmd/launch-maestro-cli/` and `api/`

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Verify the baseline builds and the existing tests pass before any change.

- [x] T001 [P] Verify the baseline: `go build ./...` and `go test ./internal/config/... ./cmd/launch-maestro-cli/... ./api/...` pass before any change
- [x] T002 [P] Record the accepted range in the README: the bounds of the representable duration range (`Representable duration range.lower_bound` and `Representable duration range.upper_bound` in data-model.md) and the error text of the rejection report (`Rejection report.accepted_range` in data-model.md) in README.md

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: The guarded conversion and the report it produces. No user story work can begin until this phase is complete.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

- [x] T003 Create the guarded parser in internal/config/durations.go: `ParseDurationSeconds(value string) (time.Duration, error)` that calls the existing `ParseSeconds` and then rejects a value whose nanosecond product is not strictly below `2^63` nanoseconds (`Representable duration range.upper_bound` in data-model.md) or is a positive value below one nanosecond (`Representable duration range.lower_bound` in data-model.md)
- [x] T004 Create the sentinel `ErrSecondsOutOfRange` and the named error type `DurationRangeError` in internal/config/durations.go, wrapping the sentinel so a caller can match it with `errors.Is` (err113 in .golangci.yml)
- [x] T005 Create the violation type `DurationViolation` in internal/config/durations.go, carrying the setting name (`Duration setting.setting` and `Out-of-range duration.setting` in data-model.md), the value as the operator wrote it (`Duration setting.value` and `Out-of-range duration.value` in data-model.md), the command it belongs to (`Duration setting.command` and `Out-of-range duration.command` in data-model.md) and the reason the value was refused (`Out-of-range duration.reason` in data-model.md)
- [x] T006 Add table-driven tests for the boundaries and the report in internal/config/durations_test.go: the largest accepted value (9223372036.854775 seconds), the first rejected value (9223372036.854776 seconds), a positive value below one nanosecond, 1.5 nanoseconds rounded down to one nanosecond, zero, and the message that names every violation and the accepted range (`Rejection report.violations` and `Rejection report.accepted_range` in data-model.md)

**Checkpoint**: Foundation ready — the guarded parser and the report exist and are covered by tests

---

## Phase 3: User Story 1 - Out-of-range delay and timeout values are refused instead of ignored (Priority: P1) 🎯 MVP

**Goal**: A configuration file whose `delay` or `timeout` cannot be honored as a length of time is refused with an explicit error that names the setting, the value as written, the command and the accepted range; no command is started.

**Independent Test**: Load a configuration whose `delay` is `1e10`, whose `timeout` is `1e10`, and one that holds both, and verify that each load fails with one aggregated rejection error that lists every violation (`Rejection report.violations` in data-model.md) and that no command is started.

### Tests for User Story 1 (explicitly required by FR-011) ⚠️

> **NOTE**: Write these tests FIRST, ensure they FAIL before implementation

- [x] T007 [US1] Add a failing regression test for an out-of-range `delay` and an out-of-range `timeout` in internal/config/config_test.go, asserting the error names the setting, the value and the command
- [x] T008 [US1] Add a failing regression test that two out-of-range values in different commands are reported in a single error in internal/config/config_test.go (`Rejection report.violations` in data-model.md)
- [x] T028 [US1] Add a regression test in cmd/launch-maestro-cli/main_test.go that runs the launch path (`run`) with a configuration whose `delay` is `1e10`: the run fails with the rejection error, no PID store file is created and no child process is started (FR-002, FR-011, SC-003)
- [x] T030 [US1] Extend the out-of-range regression table in internal/config/config_test.go with the YAML spellings the specification requires — a quoted string, an explicit `!!float` tag and a very large number of digits — and assert that each is refused with the value as written (FR-001, SC-013, spec.md Edge Cases)

### Implementation for User Story 1

- [x] T009 [US1] Add the collecting pass in internal/config/config.go: walk the YAML node tree of the first document and collect every duration whose value is outside the accepted range, with the setting (`Duration setting.setting` and `Out-of-range duration.setting` in data-model.md), the value as written (`Duration setting.value` and `Out-of-range duration.value` in data-model.md), the owning command (`Duration setting.command` and `Out-of-range duration.command` in data-model.md) and the reason (`Out-of-range duration.reason` in data-model.md)
- [x] T010 [US1] Change `unmarshalConfig` in internal/config/config.go to return the aggregated `DurationRangeError` when the collecting pass found violations, and to run the strict decoding only when it found none
- [x] T011 [US1] Change `DelaySeconds.UnmarshalYAML` in internal/config/config.go to use the guarded parser of T003, so a setting the collecting pass missed is still refused instead of being accepted (FR-010)
- [x] T012 [US1] Apply the guard in `Load` and `LoadRaw` in internal/config/config.go so that the public library path refuses the same file (FR-019); the strict decoding must still reject unknown fields and a second document

**Checkpoint**: At this point, User Story 1 should be fully functional and testable independently

---

## Phase 4: User Story 2 - The same guard covers health-check timings and the command line (Priority: P2)

**Goal**: An out-of-range `health_check.interval` or `health_check.timeout` is refused like a `delay` or a `timeout`, and a command-line `--delay` or `--timeout` outside the range is refused without touching the configuration file.

**Independent Test**: Load a configuration with an out-of-range `health_check.timeout` and one with an out-of-range `health_check.interval`; then attempt to add a command with an out-of-range `--delay` and with an out-of-range `--timeout`. Verify that each attempt is refused with an explicit message and that the configuration file on disk is unchanged.

### Tests for User Story 2 (explicitly required by FR-011) ⚠️

- [x] T013 [US2] Add a failing regression test for an out-of-range `health_check.interval` and an out-of-range `health_check.timeout` in internal/config/config_test.go
- [x] T014 [P] [US2] Add failing regression tests for an out-of-range `--delay` and an out-of-range `--timeout` in cmd/launch-maestro-cli/main_test.go, asserting that the configuration file on disk is byte-for-byte unchanged after a refused addition
- [x] T029 [US2] Add regression tests in cmd/launch-maestro-cli/main_test.go that `add` and `remove` refuse a configuration file which already holds an out-of-range duration: both report the rejected setting and value and leave the file byte-for-byte unchanged (FR-010, SC-008)

### Implementation for User Story 2

- [x] T015 [US2] Extend the collecting pass in internal/config/config.go to the `health_check.interval` and `health_check.timeout` settings (`Duration setting.setting` and `Out-of-range duration.setting` in data-model.md)
- [x] T016 [US2] Change `buildCommand` in cmd/launch-maestro-cli/main.go to use the guarded parser of T003 for `--delay` and `--timeout`, so a refused option is reported before the command is added and the file is never written (FR-007)
- [x] T017 [US2] Add the regression test `TestStopAllCmd_StopsWithRefusedConfig` in cmd/launch-maestro-cli/main_test.go: `stop-all` still stops the tracked processes without dependency order when the configuration is refused, and the warning names the refused values (FR-018, SC-015)

**Checkpoint**: At this point, User Stories 1 AND 2 should both work independently

---

## Phase 5: User Story 3 - Valid durations keep working exactly as before (Priority: P3)

**Goal**: Ordinary values — whole seconds, fractional seconds, zero and the values at the upper bound — keep being accepted and honored exactly as before, and the values that are already refused stay refused with the same errors.

**Independent Test**: Load configurations with `delay: 1`, `delay: 0.5`, `delay: 0`, a delay at the largest representable magnitude, and with non-numeric, infinite and negative values. Verify that the valid ones are accepted unchanged and that the invalid ones are still rejected.

### Tests for User Story 3 (explicitly required by FR-011) ⚠️

- [x] T018 [US3] Add a table-driven test that the valid durations are accepted and honored unchanged, and that the already-refused values keep their existing errors, in internal/config/config_test.go
- [x] T019 [P] [US3] Add a test that a program reading the same file through the public library receives the same explicit rejection in api/api_test.go (FR-019)

### Implementation for User Story 3

- [x] T020 [US3] Verify that the strict decoding path of `unmarshalConfig` in internal/config/config.go still rejects unknown fields, a second document and the existing invalid duration values exactly as before (FR-008, FR-009), and that the duration defaults still apply only to an unset value, never to a refused one (`Duration default.applies_to` in data-model.md)

**Checkpoint**: All user stories should now be independently functional

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Improvements that affect multiple user stories

- [x] T021 Remove the BUG-2 section from .agents/to-do/BUGS.md, tick its item in the suggested regression test checklist and drop its row from the P1 prioritized fix plan; keep the title, the other sections and the remaining rows untouched
- [x] T022 [P] Run `gofmt -l .` and `go vet ./...` and confirm the formatting and the vet are clean
- [x] T023 [P] Run `go test -race -coverprofile=coverage.out ./...` and confirm the coverage floors of the constitution hold: `config` at least 90%, `launcher` at least 80%, `logger` at least 70%, the project overall at least 80%
- [x] T024 [P] Run `golangci-lint run ./...` and confirm the enabled linter set passes
- [x] T031 Record the behavior change for the next release: the repository has no CHANGELOG file, so record the change next to the accepted range in README.md and lift it into the GitHub release notes when the next tag is cut (plan.md required action #3, constitution principle VIII; mirrors specs/001/tasks.md T023)
- [x] T032 Verify that the change touches neither the dependency set nor the public surface: `go mod tidy` leaves go.mod and go.sum unchanged, the exported surface of github.com/vadiok/launch-maestro-cli/api is unchanged (`go doc -all` compared before and after), and the command-line flag set in cmd/launch-maestro-cli/main.go is unchanged (FR-012, FR-013)
- [x] T025 [P] Run `make cross-build` and confirm the build still succeeds for linux, darwin and windows
- [x] T026 [P] Run the validation scenarios of specs/002-fix-seconds-overflow/quickstart.md against the built binary
- [x] T027 Mark every task of this file as done and report the result (the original implementation pass; the remediation tasks T028-T032 remain open)

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies - can start immediately
- **Foundational (Phase 2)**: Depends on Setup completion - BLOCKS all user stories
- **User Stories (Phase 3+)**: All depend on Foundational phase completion
  - User stories can then proceed in parallel (if staffed), except for the work in internal/config/config.go: T015 (US2) extends the collecting pass created by T009 and T010 (US1), so it follows them
  - Or sequentially in priority order (P1 → P2 → P3)
- **Polish (Final Phase)**: Depends on all desired user stories being complete

### User Story Dependencies

- **User Story 1 (P1)**: Can start after Foundational (Phase 2) - No dependencies on other stories
- **User Story 2 (P2)**: Can start after Foundational (Phase 2) - Builds on the guard of US1 but must be independently testable; the collecting-pass work in internal/config/config.go (T015) follows T009 and T010
- **User Story 3 (P3)**: Can start after Foundational (Phase 2) - Pins the behavior of US1 and US2 but must be independently testable

### Within Each User Story

- Tests (if included) MUST be written and FAIL before implementation
- Models before services
- Services before endpoints
- Core implementation before integration
- Story complete before moving to next priority

### Parallel Opportunities

- All Setup tasks marked [P] can run in parallel
- The Foundational tasks T003, T004 and T005 all edit internal/config/durations.go and run sequentially; only T006 (internal/config/durations_test.go) can run in parallel with them
- Once Foundational phase completes, all user stories can start in parallel (if team capacity allows), except for the work in internal/config/config.go: T015 follows T009 and T010
- Tests marked [P] may run in parallel only when they edit different files: T014 edits cmd/launch-maestro-cli/main_test.go, while T007, T008, T013 and T018 all edit internal/config/config_test.go; the pending T028 and T029 share cmd/launch-maestro-cli/main_test.go with T014, and T030 shares internal/config/config_test.go with the earlier test tasks
- Different user stories can be worked on in parallel by different team members, except for the work in internal/config/config.go: T015 follows T009 and T010

---

## Parallel Example: User Story 1

```bash
# Launch all tests for User Story 1 together:
Task: "Add a failing regression test for an out-of-range `delay` and an out-of-range `timeout` in internal/config/config_test.go"
Task: "Add a failing regression test that two out-of-range values in different commands are reported in a single error in internal/config/config_test.go"

# Launch the story implementation after the tests fail:
Task: "Add the collecting pass in internal/config/config.go"
Task: "Change `unmarshalConfig` in internal/config/config.go to return the aggregated `DurationRangeError`"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1: Setup
2. Complete Phase 2: Foundational (CRITICAL - blocks all stories)
3. Complete Phase 3: User Story 1
4. **STOP and VALIDATE**: Test User Story 1 independently
5. Deploy/demo if ready

### Incremental Delivery

1. Complete Setup + Foundational → Foundation ready
2. Add User Story 1 → Test independently → Deploy/Demo (MVP!)
3. Add User Story 2 → Test independently → Deploy/Demo
4. Add User Story 3 → Test independently → Deploy/Demo
5. Each story adds value without breaking previous stories

### Parallel Team Strategy

With multiple developers:

1. Team completes Setup + Foundational together
2. Once Foundational is done:
   - Developer A: User Story 1
   - Developer B: User Story 2
   - Developer C: User Story 3
3. Stories complete and integrate independently

---

## Notes

- [P] tasks = different files, no dependencies
- [Story] label maps task to specific user story for traceability
- Each user story should be independently completable and testable
- Verify tests fail before implementing
- Stop at any checkpoint to validate story independently
- Avoid: vague tasks, same file conflicts, cross-story dependencies that break independence

---

## Phase 7: Convergence

**Purpose**: Close the gaps the convergence assessment found between the specification and the current implementation.

- [x] T033 Refuse a positive duration whose literal underflows to zero (for example `1e-400`, or a decimal with 400 zeros) as an out-of-range duration in the shared guard in internal/config/durations.go, so that the configuration-file path (the collecting pass in internal/config/config.go) and the `--delay`/`--timeout` command-line path both reject it, while an explicit `0` stays accepted and the contract of `ParseSeconds` stays unchanged, and add the regression tests for both paths in internal/config/config_test.go and cmd/launch-maestro-cli/main_test.go per FR-001, FR-006, FR-015, FR-016, SC-011, SC-016, US1/AC6 (partial)
- [x] T034 State the accepted range in the out-of-range rejection of the shared guard in internal/config/durations.go, so that the refusal of `--delay` and `--timeout` carries the same `accepted range: 0.000000001s to 9223372036.854775s` text as the configuration-file report, and add a regression test that asserts the range in the refused addition in cmd/launch-maestro-cli/main_test.go per FR-003, SC-013 (partial)
