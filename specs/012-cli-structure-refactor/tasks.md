# Tasks: CLI Structure Refactor (REF-08, REF-09, REF-010)

**Input**: Design documents from `/specs/012-cli-structure-refactor/` (plan.md, spec.md, research.md, data-model.md, contracts/, quickstart.md)

**Prerequisites**: plan.md (required), spec.md (required for user stories) — both present.

**Tests**: Test tasks are included: the project constitution (principle III) requires a new package to ship with tests, SC-005 requires tests exercising each exit code, and quickstart.md's automated validation expects `internal/cli` unit tests.

**Organization**: Tasks are grouped by user story from spec.md (US1, US2: P1; US3: P2) to enable independent implementation and testing.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies on incomplete tasks)
- **[Story]**: Which user story this task belongs to
- Include exact file paths in descriptions

## Path Conventions

Go repository layout per plan.md §Project Structure: `cmd/launch-maestro-cli/` (thin entry point), `internal/cli/` (new package), `specs/012-cli-structure-refactor/` (design docs). Constrained fields cite `data-model.md` and its `Entity.field` definitions; the canonical constraint text is NOT restated here.

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Create the `internal/cli` package skeleton without touching behavior.

- [x] T001 Create `internal/cli/cli.go` with the package doc comment describing the subcommand registry and the `internal/cli` package purpose (per plan.md §Project Structure); leave the dispatch map temporarily delegating to nothing new yet — behavior still lives in `cmd/launch-maestro-cli/main.go`
- [x] T002 [P] Create `internal/cli/env.go` by moving the existing shared parsing helpers (`parseEnv`, `parseStringList`, duration wrapper around `config.ParseDurationSeconds`) from `cmd/launch-maestro-cli/main.go` into `internal/cli`, exported or unexported as needed by callers; no logic changes
- [x] T003 [P] Create `internal/cli/flags.go` with the shared flag-registration helper that every subcommand file will call (registers the inherited `-config` flag and shared flag plumbing; identical flag names/defaults/help strings per contracts/cli-command-schema.md invariants)

**Checkpoint**: `internal/cli` compiles; `go test -race ./cmd/...` still green (oracle untouched).

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: The relocation mechanism that ALL user stories depend on: `internal/cli.Run` as the real entry and the thin adapter + re-export shim keeping `main_test.go` unmodified (research.md R1).

- [x] T004 Implement `internal/cli.Run` entry point and the dispatch map in `internal/cli/cli.go`, byte-identical in content to the current dispatch map in `cmd/launch-maestro-cli/main.go` (`main.go:177–186` per contracts/cli-command-schema.md); wire `cmd/launch-maestro-cli/main.go` down to `main()` + minimal wiring that delegates to `internal/cli.Run`
- [x] T005 Add package-level re-exports (thin wrapper functions or type aliases) in `cmd/launch-maestro-cli/main.go` for every identifier that `cmd/launch-maestro-cli/main_test.go` references, so the oracle test file passes byte-for-byte unmodified (research.md R1; verify with `git diff --stat cmd/launch-maestro-cli/main_test.go` showing zero changes)
- [x] T006 Run `go test -race ./...` and confirm the full existing suite (including the 1997-line oracle) passes unmodified — this is the behavior-preservation gate for all subsequent phases

**Checkpoint**: Foundation ready — behavior now enters through `internal/cli`, oracle green.

---

## Phase 3: User Story 1 - Contributors extend a subcommand without touching a monolith (Priority: P1) 🎯 MVP

**Goal**: One file per subcommand in `internal/cli`, each with isolated flag registration; commands built from a single descriptive struct; single PID-path helper; ragged-row-safe table rendering (FR-001, FR-002, FR-007, FR-008, FR-009, FR-010).

**Independent Test**: Add a hypothetical new field to the command-construction struct and confirm only the subcommand's own file and the struct definition change; all existing CLI tests pass unchanged (spec.md User Story 1 Independent Test).

### Implementation for User Story 1

- [x] T007 [P] [US1] Create the `commandSpec` value object in `internal/cli/add.go` with the fields `name`, `cmd`, `args`, `delay`, `timeout`, `detach`, `shell`, `shellPath`, `env`, `cwd`, `dependsOn` exactly as defined in data-model.md §commandSpec (all eleven fields are constrained: types, flag sources, defaults — cite `data-model.md` `commandSpec.*` as canonical)
- [x] T008 [P] [US1] Add struct methods `durations()` and `environment()` to `internal/cli/add.go` grouping the inlined duration/env parsing per data-model.md §commandSpec Methods (`commandSpec.delay`, `commandSpec.timeout`, `commandSpec.env` are the constrained inputs; parse failures must wrap into the existing typed usage error with identical messages) — implements FR-002
- [x] T009 [US1] Change the command-building function to accept the single `commandSpec` (≤2 parameters, FR-001) in `internal/cli/add.go`: `buildCommand(spec)` per data-model.md §commandSpec Construction; eliminate the eleven positional parameters; no call site can misorder arguments (SC-004) — depends on T007, T008
- [x] T010 [P] [US1] Create one file per subcommand in `internal/cli/`: `init.go`, `add.go`, `remove.go`, `stop.go`, `stop_all.go`, `list.go`, `status.go`, `validate.go`, `version.go`, `run.go`, each containing only its own subcommand's wiring and flag registration (FR-007, FR-008; acceptance 1.1); flags registered via the shared helper from T003 with identical names, defaults, and help strings (contracts/cli-command-schema.md invariant 2)
- [x] T011 [P] [US1] Create `internal/cli/paths.go` with the single pure helper `pidStorePath(configPath string) string` replacing the four duplicated `<abs-config-path>.pids.json` construction sites (`main.go:227`, `:548`, `:595`, and the stop path, per data-model.md §PID-store path) — implements FR-009; update all call sites to use it
- [x] T012 [P] [US1] Create `internal/cli/table.go` with `renderTable(headers, rows)` preserving current output byte-for-byte and the ragged-row guard per data-model.md §table.go: rows with fewer columns than the header are padded empty; rows with more columns are truncated to header length; never panics (FR-010) — the pad/truncate rules add the normative detail to FR-010
- [x] T013 [P] [US1] Add table-driven unit tests in `internal/cli/table_test.go` covering ragged rows (shorter, longer than header), empty rows, and byte-identical rendering of current layouts; use `t.TempDir()` / stdlib only (constitution principle III)
- [x] T014 [P] [US1] Add unit tests in `internal/cli/add_test.go` for the `commandSpec` methods: duration parse failures and malformed env items produce the wrapped usage error with today's exact messages (cites data-model.md `commandSpec.delay`/`commandSpec.timeout`/`commandSpec.env`), and a hypothetical added field cannot misorder (spec.md acceptance 2.2)
- [x] T015 [US1] Remove all logic other than `main()` + the oracle shim from `cmd/launch-maestro-cli/main.go` (FR-007); run `go test -race ./...` and the quickstart structural spot-check (`wc -l` — no CLI source file over ~400 lines, SC-002)

**Checkpoint**: User Story 1 fully functional — each subcommand isolated in its own file, struct-based construction in place, oracle green.

---

## Phase 4: User Story 2 - Operators get identical CLI behavior (Priority: P1)

**Goal**: Byte-identical user-visible contract: flags, defaults, help text, output streams, exit codes (FR-011, FR-004, SC-005).

**Independent Test**: Run the full existing CLI test suite unchanged (same files, same assertions, same expected exit codes); README needs no behavioral updates (spec.md User Story 2 Independent Test).

### Tests for User Story 2

- [x] T016 [P] [US2] Add table-driven tests exercising each documented exit code (0 success, 1 operational, 2 usage) in `internal/cli/` covering: success path, unknown subcommand, bad flag, invalid `-delay` value on `add`, missing config file on `validate` — per contracts/error-taxonomy.md and quickstart.md §Manual behavior pass (SC-005); pin interruption resolution (SIGINT/SIGTERM → 0 on clean shutdown, 1 via operational path) by reading and pinning current behavior, not inventing it (research.md R3)

### Implementation for User Story 2

- [x] T017 [US2] Verify the README exit-code table matches the implementation exactly for every documented error condition (FR-004); fix any mismatch in README.md in the same change; no other behavioral README edits (spec.md Assumptions)
- [x] T018 [US2] Confirm dispatch map, flag set, output streams (`stdout` for data, `stderr` for `Error: <err>`), and exit codes are unchanged: run `go test -race ./...` with zero modifications to `cmd/launch-maestro-cli/main_test.go` (`git status` shows it untouched) and complete the quickstart.md §Manual behavior pass
- [x] T019 [US2] Verify cross-platform builds: `make cross-build` (linux, darwin, windows × amd64, arm64, `CGO_ENABLED=0`) succeeds with no build-configuration changes (SC-006)

**Checkpoint**: User Stories 1 AND 2 independently verifiable; behavior-preserving contract closed.

---

## Phase 5: User Story 3 - Future work builds on one classification and layout contract (Priority: P2)

**Goal**: Exactly one error-to-exit-code classification function with the documented usage/operational/interruption contract and the exported-sentinel catalogue (FR-003, FR-004, FR-005, FR-006, SC-003).

**Independent Test**: Search finds no error-classification logic outside the single classification function and no string-based error sniffing anywhere in the CLI; the exit-code table matches implementation (spec.md User Story 3 Independent Test).

### Implementation for User Story 3

- [x] T020 [US3] Create `internal/cli/classify.go` with the single pure function `Classify(err error) int` implementing the exit-code contract per data-model.md §Exit-code classification and contracts/error-taxonomy.md: `err == nil` → 0; `errors.As(err, *usageError)` → 2; everything else → 1; uses only `errors.Is`/`errors.As`, zero message-text sniffing (FR-003); flag-parse errors wrapped as `usageError` at one wrap site per subcommand so the classification is flag-library independent (FR-006)
- [x] T021 [US3] Write the single package doc comment in `internal/cli/classify.go` documenting the usage/operational/interruption exit-code contract in one place (FR-004) and cataloguing every exported sentinel error from `internal/config` and `internal/launcher` with its category (FR-005); keep internal sentinels (`usageError`, `errUnknownCommand`) unexported per contracts/error-taxonomy.md §Sentinel catalogue
- [x] T022 [US3] Replace all remaining classification call sites (former `isUsageError` spread, exit decisions in `main()`/`Run`) with the one `Classify` function; delete the now-dead helpers; the oracle shim in `cmd/launch-maestro-cli/main.go` may re-export `Classify` but must not re-classify
- [x] T023 [US3] Add table-driven unit tests in `internal/cli/classify_test.go`: every sentinel and wrapped variant maps to the documented code; the catalogue lists every exported sentinel; verify with the quickstart grep (`err.Error()` absent from classification in `internal/cli/classify.go`) — SC-003 single-site verification
- [x] T024 [US3] Full quality-gate pass: `make fmt && make vet && make test && make lint` plus `go test -race -coverprofile=coverage.out ./...` — coverage floors hold (config ≥90%, launcher ≥80%, logger ≥70%, overall ≥80%, plan.md §Constraints)

**Checkpoint**: All three user stories complete; single classification and layout contract in place.

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Governance and documentation consistency required by the constitution in the same change set.

- [x] T025 Amend principle I of `.specify/memory/constitution.md`: package list gains `internal/cli`; `cmd/launch-maestro-cli` reduced to entry point + wiring. Record a Sync Impact Report as an HTML comment (MINOR bump 1.2.0 → 1.3.0), obtain maintainer approval, and REMOVE the impact report before committing (research.md R5, constitution §Governance)
- [x] T026 [P] Update `AGENTS.md` package responsibilities table and relevant `.agents/*.md` documents for the new `internal/cli` package and the thin `cmd` entry point (constitution: docs must not contradict; plan.md §Complexity Tracking)
- [x] T027 Run the full quickstart.md validation end-to-end: build, automated validation, structural spot-checks, manual behavior pass, documentation consistency
- [x] T028 Code cleanup: remove the temporary re-export shim only if `main_test.go` still passes without it (research.md R1 allows the shim to persist); verify no dead identifiers remain in `cmd/launch-maestro-cli/main.go`

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — can start immediately.
- **Foundational (Phase 2)**: Depends on Phase 1 — BLOCKS all user stories (oracle relocation gate T006).
- **US1 (Phase 3)**: Depends on Phase 2. T007/T008 parallel; T009 depends on T007+T008; T010–T014 parallel after T003.
- **US2 (Phase 4)**: Depends on Phase 2; can start after US1's per-subcommand split (T010) since exit-code tests target `internal/cli`; strictly, T016–T019 need only the foundation, but running after US1 avoids rework.
- **US3 (Phase 5)**: Depends on Phase 2 and US2 (classification consolidates what the exit-code tests of T016 verify).
- **Polish (Phase 6)**: Depends on all user stories complete.

### User Story Dependencies

- **User Story 1 (P1)**: Can start after Phase 2 — no dependency on other stories.
- **User Story 2 (P1)**: Can start after Phase 2 — behavior-preserving verification is independent in principle; sequencing after US1 minimizes churn.
- **User Story 3 (P2)**: Depends on US2's exit-code pinning (T016) to classify against verified behavior.

### Within Each User Story

- Models/structs before functions that use them
- Subcommand files after the shared flag helper (T003)
- `Classify` after its inputs (usage errors, exit-code tests) exist
- Each checkpoint requires `go test -race ./...` green with the oracle unmodified

### Parallel Opportunities

- T002 ∥ T003 (Phase 1)
- T007 ∥ T008 (then T009) ∥ T010 ∥ T011 ∥ T012 ∥ T013 ∥ T014 (Phase 3, distinct files)
- T016 ∥ T017 ∥ T019 (Phase 4)
- T026 ∥ T027 (Phase 6)

---

## Parallel Example: User Story 1

```bash
# Launch struct definition and parsing-methods tasks together:
Task: "T007 [P] [US1] Create the commandSpec value object in internal/cli/add.go"
Task: "T008 [P] [US1] Add durations()/environment() struct methods in internal/cli/add.go"
# (same file — run sequentially if conflicting; T008 may follow T007 in one pass)

# Launch independent files together:
Task: "T011 [P] [US1] Create internal/cli/paths.go"
Task: "T012 [P] [US1] Create internal/cli/table.go"
Task: "T013 [P] [US1] Create internal/cli/table_test.go"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1: Setup
2. Complete Phase 2: Foundational (T006 oracle-green gate is CRITICAL)
3. Complete Phase 3: User Story 1
4. **STOP and VALIDATE**: per-subcommand isolation + struct construction tested independently; `go test -race ./...` green with oracle unmodified

### Incremental Delivery

1. Setup + Foundational → foundation ready
2. Add US1 → struct + split (MVP!)
3. Add US2 → behavior contract closed (exit codes pinned)
4. Add US3 → single classification contract
5. Polish → constitution amendment, docs, quickstart validation

### Parallel Team Strategy

1. Team completes Setup + Foundational together (T006 gate)
2. Developer A: US1 (T007–T015); Developer B: US2 verification prep (T016) after T010 lands
3. US3 follows once US2's exit codes are pinned

---

## Notes

- [P] tasks = different files, no dependencies
- The behavioral oracle is `cmd/launch-maestro-cli/main_test.go` — it MUST remain byte-for-byte unmodified throughout (FR-011, SC-001)
- Constrained-field citations point at `data-model.md` §commandSpec as the canonical source; tasks do not restate constraint prose
- Verify tests fail/hold appropriately before and after implementation; commit after each task or logical group with Conventional Commits
- Stop at any checkpoint to validate a story independently

---

## Phase 7: Convergence

- [x] T029 Obtain maintainer approval for the principle I amendment and remove the pending Sync Impact Report HTML comment from `.specify/memory/constitution.md` (lines 1–11), completing the removal the amendment procedure requires before committing per T025 / Constitution §Governance (partial)
