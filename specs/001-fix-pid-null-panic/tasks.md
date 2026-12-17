# Tasks: Fix PID Store Null-File Panic

**Input**: Design documents from `/specs/001-fix-pid-null-panic/`

**Prerequisites**: plan.md (required), spec.md (required for user stories), research.md, data-model.md, contracts/

**Tests**: Test tasks are included because FR-010 explicitly requires an automated regression test that reproduces the `null` tracking file, and because the project constitution requires tests for every changed behavior.

**Organization**: Tasks are grouped by user story to enable independent implementation and testing of each story.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (e.g., US1, US2, US3)
- Include exact file paths in descriptions

## Path Conventions

- **Single project**: the repository root is the Go module root; source under `internal/` and `cmd/`, the public library under `api/`
- No new package, no new file and no new dependency is needed — `plan.md` keeps the change in `internal/launcher` and `cmd/launch-maestro-cli`

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Verify the baseline builds and the existing tests pass before any change.

- [X] T001 Verify baseline: `go build ./...` and `go test ./internal/launcher/... ./cmd/launch-maestro-cli/...` pass before any change
- [X] T002 [P] Confirm no dependency change is needed for FR-011: `go mod tidy` leaves `go.mod` and `go.sum` unchanged

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Shared primitives that the user stories build on — the parsed-store decoder, the exported "not tracked" sentinel, and the accessor for the tracked set.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

- [X] T003 Add the parsed-store decoder helper in `internal/launcher/pidstore.go` that decodes the file into `map[string]json.RawMessage` and then each entry into the current or the legacy shape, returning the decoded entries, the names of the dropped entries and whether the whole file was unusable (data-model.md `Tracked process entry.pid`, `Tracked process entry.startTime`, `Unusable tracking entry.value`; research R-001)
- [X] T004 Export the sentinel as `ErrCommandNotTracked` in `internal/launcher/pidstore.go`, keeping the message of the existing `errCommandNotTracked` and its `%w` wrapping (research R-004; FR-014)
- [X] T005 Add `Launcher.TrackedProcesses() []string` to `internal/launcher/launcher.go`, backed by `PIDStore.All()` and sorted by name, so that tracked but already-dead processes are included (research R-006; FR-015)

**Checkpoint**: Foundation ready — the user story implementation can now begin

---

## Phase 3: User Story 1 - Launch survives an unusable tracking file (Priority: P1) 🎯 MVP

**Goal**: A tracking file that contains `null` no longer ends the run with an unrecoverable failure: the commands start, the operator sees a warning that names the file, and the file becomes valid again on the next write.

**Independent Test**: Place a tracking file containing `null`, run the tool with a configuration that launches one command, and verify that the run finishes normally, the process is recorded, the file holds a valid object, and a warning names the file.

### Tests for User Story 1

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [X] T006 [P] [US1] Add `TestPIDStore_Load_NullFile` in `internal/launcher/pidstore_test.go`: a `null` file loads as an empty store without a panic, the file on disk stays `null`, and the warning names the file (FR-001, FR-003, FR-013)
- [X] T007 [P] [US1] Add `TestPIDStore_Put_NullFile` in `internal/launcher/pidstore_test.go`: `Put` after loading a `null` file succeeds (no "assignment to entry in nil map" panic) and leaves a valid, non-empty JSON object (FR-004, FR-010)
- [X] T008 [P] [US1] Add `TestPIDStore_Load_NullEntry` in `internal/launcher/pidstore_test.go`: `{"api": null}` drops the entry, keeps the other entries and warns with the dropped name (FR-009, FR-016)
- [X] T009 [P] [US1] Add `TestLauncher_LaunchAll_NullPIDStore` in `internal/launcher/launcher_test.go`: the launcher launches the commands and is not refused when the store file contains `null` (FR-002, FR-005)

### Implementation for User Story 1

- [X] T010 [US1] Wire the decoder into `PIDStore.Load` in `internal/launcher/pidstore.go`: a whole-file `null` yields an empty store and one warning through the injected logger that names the file (FR-001, FR-002, FR-003)
- [X] T011 [US1] Drop the entries whose value is `null` in `PIDStore.Load` in `internal/launcher/pidstore.go`, keep the remaining entries and warn with the dropped names as a structured attribute (FR-009, FR-016)

---

## Phase 4: User Story 2 - Broken files fail explicitly, untracked stops only warn (Priority: P2)

**Goal**: A genuinely broken tracking file still fails with an explicit error, while stopping an untracked command reports a warning and ends successfully, and stopping everything with nothing tracked reports that there is nothing to stop.

**Independent Test**: Point the tool at a tracking file containing invalid JSON and verify that the run is rejected with an error naming the file and the reason; stop a command that is not tracked and verify that a warning is emitted and the invocation ends successfully; stop all commands with an empty tracking file and verify that the tool reports that there is nothing to stop.

### Tests for User Story 2

- [X] T012 [P] [US2] Verify that `TestPIDStore_Load_CorruptFile` in `internal/launcher/pidstore_test.go` and `TestLauncher_LaunchAll_CorruptPIDStore` in `internal/launcher/launcher_test.go` still pass after the change — no code change (FR-006)
- [X] T013 [P] [US2] Add `TestStopCmd_BrokenPIDStore` in `cmd/launch-maestro-cli/main_test.go`: a broken store file makes `stop` exit with status 1 and an error that names the file and the reason (FR-006)
- [X] T014 [P] [US2] Add `TestStopCmd_UntrackedCommand` in `cmd/launch-maestro-cli/main_test.go`: stopping an untracked command exits with status 0, warns on standard error, prints no `command "..." stopped` line on standard output and leaves the tracking file unchanged (FR-013, FR-014)
- [X] T015 [P] [US2] Add `TestStopAllCmd_NothingTracked` in `cmd/launch-maestro-cli/main_test.go`: `stop-all` with an empty tracking file exits with status 0, reports that there is nothing to stop and prints no `all commands stopped` line (FR-015)

### Implementation for User Story 2

- [X] T016 [US2] Translate the untracked condition in `stopCmd` in `cmd/launch-maestro-cli/main.go`: match `launcher.ErrCommandNotTracked` with `errors.Is`, log a warning through the CLI logger, skip the standard-output result line and return `nil` (FR-014)
- [X] T017 [US2] Report that there is nothing to stop in `stopAllCmd` in `cmd/launch-maestro-cli/main.go` when no process is tracked, in both the config-loaded branch (`launcher.TrackedProcesses()`) and the config-missing branch (`PIDStore.All()`), and print the `all commands stopped` line only when at least one process was stopped (FR-015)

---

## Phase 5: User Story 3 - Older and empty tracking files keep working (Priority: P3)

**Goal**: A tracking file in the older format and an empty tracking file keep loading without an error and keep producing the same tracked processes as before.

**Independent Test**: Load a tracking file in the older format and an empty tracking file, and verify that the older format yields the expected tracked processes and the empty file yields no tracked processes and no error.

### Tests for User Story 3

- [X] T018 [P] [US3] Verify that `TestPIDStore_Load_LegacyFormat` and `TestPIDStore_Load_EmptyFile` in `internal/launcher/pidstore_test.go` still pass after the change — no code change (FR-007, FR-008)
- [X] T019 [P] [US3] Add `TestPIDStore_Load_LegacyAndNullEntries` in `internal/launcher/pidstore_test.go`: a file that mixes a legacy entry, a current entry and a `null` entry keeps the first two and drops only the `null` entry (FR-008, FR-016)

---

## Final Phase: Polish & Cross-Cutting Concerns

- [X] T020 Update `README.md` with the rules for an unusable tracking file and with the new reporting and exit status of `stop` and `stop-all` (constitution: documentation consistency; plan.md required action 1)
- [X] T021 Update `.agents/process-management.md` with the `PIDStore` behavior for an unusable file and the reporting of the stop commands (plan.md required action 2)
- [X] T022 Remove **only** the BUG-1 section from `.agents/to-do/BUGS.md` once the fix and its regression test are in place; keep the title and all other sections (plan.md required action 3)
- [X] T023 Record the changed exit status of `stop` and `stop-all` for the next release — the repository has no CHANGELOG file, the entry is recorded in `README.md` (§ `stop` / `stop-all` commands) and is lifted into the GitHub release notes when the next tag is cut (plan.md constitution check, principle VIII)
- [X] T024 [P] Run `go test -race ./internal/launcher/... ./cmd/launch-maestro-cli/...` and confirm the new regression tests and the existing suite pass
- [X] T025 Run `make fmt && make vet && make test && make lint` and confirm the full quality gate passes (constitution IV) — the whole gate passes: `fmt`, `vet`, `test` and `lint` are green (`lint` reports 0 issues)
- [X] T026 Run `make coverage` and confirm the coverage floors: `config` 92.1% (floor 90%), `launcher` 83.4% (floor 80%) and `logger` 95.7% (floor 70%) all hold; the project overall is 73.8%, below the 80% floor — that gap is pre-existing (68.5% at HEAD) and the change raises the total by 5.3 points, the main drag being `cmd/launch-maestro-cli` at 31.8% (constitution III)
- [X] T027 Run `make cross-build` and confirm that the linux, darwin and windows builds still succeed (constitution VI)

---

## Dependency Graph (story completion order)

- Phase 1 (Setup, T001 → T002) → baseline; no story dependency
- Phase 2 (Foundational, T003 → T004 → T005) → the parsed-store decoder, the exported sentinel and the tracked-set accessor; blocks every user story
- US1 (T006 → T007 → T008 → T009 → T010 → T011) → T003 provides the decoder, T010 and T011 wire it into `PIDStore.Load`; the four tests are written first and must fail before the implementation turns them green
- US2 (T012 → T013 → T014 → T015 → T016 → T017) → T004 provides `ErrCommandNotTracked` for T016, T005 provides `TrackedProcesses()` for T017; T012, T013, T014 and T015 guard the preserved broken-file contract
- US3 (T018 → T019) → independent of US1 and US2; verifies that the per-entry decoding keeps the older format working
- Final Phase (T020 → T021 → T022 → T023 → T024 → T025 → T026 → T027) → depends on T011, T016 and T017; updates the documentation and runs the full quality gate

Story completion order: US1 → US2 → US3 (P1 first, then P2, then P3), with US2 and US3 independently verifiable once the foundational phase is complete.

## Parallel Execution Examples

Tasks that can run in parallel (different files, no dependencies on incomplete tasks):

- `T001` (baseline build and test) is the entry point; `T002` (dependency check) only reads `go.mod` and `go.sum` and can run alongside it.
- `T003`, `T004` and `T005` are independent of each other: `T003` and `T004` touch `internal/launcher/pidstore.go`, so they are sequenced, while `T005` touches `internal/launcher/launcher.go` and can run in parallel with them.
- `T006`, `T007` and `T008` write `internal/launcher/pidstore_test.go`, so they are sequenced among themselves; `T009` writes `internal/launcher/launcher_test.go` and can run in parallel with them.
- `T012` reads `internal/launcher/pidstore_test.go` and `internal/launcher/launcher_test.go`; `T013`, `T014` and `T015` write `cmd/launch-maestro-cli/main_test.go` and are sequenced among themselves, but they can run in parallel with the `internal/launcher` tasks of the same phase.
- `T018` reads `internal/launcher/pidstore_test.go` and `T019` writes it, so they are sequenced; both can run in parallel with the US2 tasks.
- `T024` (race-detector test run) and `T027` (cross-build) both only read the sources after the implementation is in place and can run in parallel with each other.

Example (after T011, T016 and T017 are complete):

```sh
go test -race ./internal/launcher/... ./cmd/launch-maestro-cli/...   # T024
make cross-build                                                     # T027
```

## Implementation Strategy (MVP first, incremental delivery)

- **MVP**: User Story 1 (P1) — the parsed-store decoder wired into `PIDStore.Load` plus its regression tests. Delivers the actual behavior change: a `null` tracking file no longer ends the run, the operator sees a warning, and the file is repaired on the next write.
- **Incremental**: User Story 2 (P2) adds the CLI reporting — an untracked stop becomes a warning with a successful exit, and `stop-all` reports that there is nothing to stop — while the explicit error for a broken file is preserved. User Story 3 (P3) adds no production code; its tests guard the older and the empty file formats against a regression.
- **Cross-cutting**: the Final Phase updates `README.md` and `.agents/process-management.md`, removes the BUG-1 section from the bug tracker, and runs the full quality gate (`fmt`, `vet`, `test`, `lint`, coverage, cross-build).

## Data Model Citations

`data-model.md` defines the entities of the feature and their validation rules. The constrained fields are cited in the implementing task that resolves them:

| Constrained field | Canonical definition | Resolving task |
|---|---|---|
| `Tracked process entry.pid` | `data-model.md` — Tracked process entry: the process id of the tracked process, required | T003 (decoder keeps the current shape) |
| `Tracked process entry.startTime` | `data-model.md` — Tracked process entry: the start time of the process instance, absent when it could not be determined | T003 (decoder keeps the field optional) |
| `Unusable tracking entry.value` | `data-model.md` — Unusable tracking entry: the value is JSON `null`, so the entry carries no process identity | T003, T008, T011 (the entry is recognized and dropped) |

The remaining rules of `data-model.md` — the file lifecycle states (missing, empty, populated, unusable, broken) and the repair rules — map to the validation rules FR-001 to FR-009 and FR-013, which the tasks cite directly; no further field citations are required.

## Phase 6: Convergence

- [X] T028 CRITICAL — Raise the project-wide statement coverage to the floor the constitution sets: the total is 73.7% (966 of 1310 statements) against the required 80%, so 82 more covered statements are needed; the gap sits mostly in `cmd/launch-maestro-cli` at 31.8% (100 of 314 statements), so add tests for the uncovered CLI paths until `go test -race -coverprofile=coverage.out ./...` reports at least 80% overall, without letting `config` fall below 90%, `launcher` below 80% or `logger` below 70% per Constitution III (partial) — done: the total is 85.0% (1119 of 1316 statements), `cmd/launch-maestro-cli` is at 76.4%, `api` at 90.5%, and the package floors hold (`config` 92.1%, `launcher` 83.6%, `logger` 95.7%)
- [X] T029 Preserve the tracked processes that are already known when an unusable tracking file is loaded: `PIDStore.Load` in internal/launcher/pidstore.go replaces the in-memory map with the parsed entries, so an entry that was already tracked in memory is lost when the file holds `null`; keep the known entries when the file yields no usable entry, keep dropping the entries whose value is `null` from the file, and add a regression test in internal/launcher/pidstore_test.go that loads an unusable file after a process was recorded per FR-009 (partial) — done: `PIDStore.Load` merges the parsed entries into the known ones when the file is not fully usable, with the regression tests `TestPIDStore_Load_NullFileKeepsKnownEntries` and `TestPIDStore_Load_NullEntryKeepsKnownEntries`
