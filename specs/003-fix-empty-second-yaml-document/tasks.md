# Tasks: Reject Any Second YAML Document

**Input**: Design documents from `/specs/003-fix-empty-second-yaml-document/`

**Prerequisites**: plan.md (required), spec.md (required for user stories), research.md, data-model.md

**Tests**: Test tasks are included because FR-007 explicitly requires an automated regression test reproducing a second document with empty commands, plus tests for the trailing-separator and empty-second-document cases.

**Organization**: Tasks are grouped by user story to enable independent implementation and testing of each story.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies on incomplete tasks)
- **[Story]**: Which user story this task belongs to (e.g., US1, US2, US3)
- Include exact file paths in descriptions

## Path Conventions

- **Single project**: repository root is the Go module root; source under `internal/config/`

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Verify the baseline builds, existing tests pass, and record the coverage baseline before any change.

- [ ] T001 [P] Verify baseline: `go build ./...` and `go test ./internal/config/...` pass before changes
- [ ] T002 [P] Record the `internal/config` coverage baseline with `make coverage` so the 90% floor can be compared after the fix

---

## Phase 3: User Story 1 - Reject empty second YAML document (Priority: P1) 🎯 MVP

**Goal**: Reject any second YAML document even when it holds no commands — empty, whitespace-only, comments-only, `commands: []`, or an unrelated mapping.

**Independent Test**: Load a config with one command document followed by `---` and `commands: []` → the load fails with the multiple-documents error; no command is started.

**Tests for User Story 1** (explicitly required by FR-007):

- [ ] T003 [US1] Add table-driven regression test `TestLoad_RejectsSecondDocument` in internal/config/config_test.go covering: `commands: []`, an empty second document, a whitespace-only second document, a comments-only second document, an unrelated mapping (`foo: bar`), and two trailing `---`; every case must fail
- [ ] T004 [US1] Modify `unmarshalConfig` in internal/config/config.go to reject any second document: treat the file as multi-document when a `---` separator is followed by anything, and tolerate only a `---` that is the final line of the file; decode any document after the first into `yaml.Node` so an unknown field there cannot mask the multiple-documents error

**Implementation for User Story 1**:

- [ ] T005 [US1] Make the rejection name the configuration file (FR-002, FR-011): wrap `errMultipleYAMLDocuments` with the absolute path at the `Load` and `LoadRaw` boundary in internal/config/config.go
- [ ] T006 [US1] Extend `TestLoad_RejectsSecondDocument` to assert the error text contains both `multiple YAML documents` and the absolute path of the temporary config file (FR-002, FR-011)

---

## Phase 4: User Story 2 - Trailing document separator still accepted (Priority: P2)

**Goal**: Preserve acceptance of a single document followed by a trailing `---` separator and EOF.

- [ ] T007 [P] [US2] Verify `TestLoad_AcceptsTrailingDocumentSeparator` still passes after T004 (no code change expected)

---

## Phase 5: User Story 3 - Multiple command-carrying documents remain rejected (Priority: P3)

**Goal**: Preserve rejection of two documents each holding commands.

- [ ] T008 [P] [US3] Verify `TestLoad_RejectsMultipleDocuments` still passes after T004 (no code change expected)

---

## Phase 6: End-to-end and scope verification

- [ ] T009 Verify end to end that a two-document configuration makes `validate` exit non-zero, reports the multiple-documents error naming the file, and starts no command (FR-003, SC-006)
- [ ] T010 [P] Verify scope: `go mod tidy` leaves `go.mod` and `go.sum` unchanged, and `api/` and `cmd/` are untouched (FR-008, FR-009)

---

## Final Phase: Polish & Cross-Cutting Concerns

- [ ] T011 Run the mandated verification loop `make fmt && make vet && make test && make lint`
- [ ] T012 Run `make coverage` and confirm the `internal/config` package is at or above the 90% coverage floor
- [ ] T013 Update README.md to document that any second YAML document is rejected and that a final `---` line is tolerated
- [ ] T014 Commit with a Conventional Commit message (`fix(config): reject any second YAML document`) and open a pull request whose title uses `<type>(<scope>): <description>`

---

## Dependency Graph (story completion order)

- Phase 1 (Setup, T001 → T002) → baseline and coverage reference, no story dependency
- US1 (T003 → T004 → T005 → T006) → T003 adds the failing regression test, T004 implements the fix, T005 names the file in the error, T006 pins the error text; the chain runs red-then-green
- US2 (T007) → verifies pre-existing trailing-separator acceptance after the fix; depends on T004
- US3 (T008) → verifies pre-existing two-document rejection after the fix; depends on T004
- Phase 6 (T009, T010) → T009 needs the fix and the named error (T004, T005); T010 is independent of the fix
- Final Phase (T011 → T012 → T013 → T014) → depends on T004; runs the mandated gate chain, checks the coverage floor, updates the documentation, and raises the pull request

Story completion order: US1 → US2 → US3 (P1 first, then P2, then P3), with US2 and US3 independently verifiable once the fix is in.

## Parallel Execution Examples

Tasks that can run in parallel (different files, no dependencies on incomplete tasks):

- `T001` (baseline build/test) and `T002` (coverage baseline) run in parallel with nothing prior — they are the entry points.
- `T002` (coverage baseline) and `T010` (scope verification) are independent read-only checks and can run in parallel with each other after `T001`.
- `T003` (add regression test) writes `internal/config/config_test.go`, so it must NOT run concurrently with `T007`/`T008` (same file). It runs before `T004`.
- `T004` and `T005` both write `internal/config/config.go`, so they must run sequentially; `T006` follows `T005`.
- `T009` and `T010` can run in parallel after `T005`.
- `T011` and `T012` both read the repository after `T004`; they can run in parallel with each other, and `T013`/`T014` follow them.
Example (after T004 completes):
```sh
make fmt && make vet && make test && make lint   # T011
make coverage                                       # T012
```

## Implementation Strategy (MVP first, incremental delivery)

- **MVP**: User Story 1 (P1) — the core fix in `unmarshalConfig` plus its regression test and the file-naming wrapper. Delivers the actual behavior change (reject empty second document).
- **Incremental**: User Stories 2 and 3 (P2, P3) add no new code; they verify existing tests still pass, guarding against regression of the trailing-separator and multiple-command-documents behaviors.
- **Cross-cutting**: Phase 6 and the Final Phase run the end-to-end check, the mandated quality-gate chain, the coverage floor, and the documentation update.

## Data Model Citations

`data-model.md` defines entities (Configuration file, YAML document, Second document, Multiple-documents error) and validation rules (FR-001/FR-005 reject any second document; FR-004 accept a final `---` line; FR-006 preserve two-command-doc rejection; FR-011 name the absolute path of the loaded file). These rules have no typed/constrained struct fields with min/max/enum constraints, so no `Entity.field` citations are required. The implementation tasks T003–T006 map directly to the validation rules table in `data-model.md`.
