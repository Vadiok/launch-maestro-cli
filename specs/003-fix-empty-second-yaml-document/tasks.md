# Tasks: Reject Any Second YAML Document

**Input**: Design documents from `/specs/003-fix-empty-second-yaml-document/`

**Prerequisites**: plan.md (required), spec.md (required for user stories), research.md, data-model.md, contracts/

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

**Purpose**: Verify the baseline builds and existing tests pass before any change.

- [ ] T001 [P] Verify baseline: `go build ./...` and `go test ./internal/config/...` pass before changes

---

## Phase 3: User Story 1 - Reject empty second YAML document (Priority: P1) 🎯 MVP

**Goal**: Reject any second YAML document even when it holds no commands — empty, whitespace-only, comments-only, or `commands: []`.

**Independent Test**: Load a config with one command document followed by `---` and `commands: []` → the load fails with the multiple-documents error; no command is started.

**Tests for User Story 1** (explicitly required by FR-007):

- [ ] T002 [US1] Add regression test: second document with `commands: []` is rejected in internal/config/config_test.go

**Implementation for User Story 1**:

- [ ] T003 [US1] Modify `unmarshalConfig` in internal/config/config.go to reject any second YAML document except a bare `---` separator followed by EOF (treat any non-EOF second `decoder.Decode` result as `errMultipleYAMLDocuments`)

---

## Phase 4: User Story 2 - Trailing document separator still accepted (Priority: P2)

**Goal**: Preserve acceptance of a single document followed by a trailing `---` separator and EOF.

**Independent Test**: `TestLoad_AcceptsTrailingDocumentSeparator` passes: one command document + `---` + EOF loads successfully.

- [ ] T004 [P] [US2] Verify `TestLoad_AcceptsTrailingDocumentSeparator` passes in internal/config/config_test.go (no code change)

---

## Phase 5: User Story 3 - Multiple command-carrying documents remain rejected (Priority: P3)

**Goal**: Preserve rejection of two documents each holding commands.

**Independent Test**: `TestLoad_RejectsMultipleDocuments` passes: two command-carrying documents → rejected with multiple-documents error.

- [ ] T005 [P] [US3] Verify `TestLoad_RejectsMultipleDocuments` passes in internal/config/config_test.go (no code change)

---

## Final Phase: Polish & Cross-Cutting Concerns

- [ ] T006 Run `go test -race ./internal/config/...` to confirm all config tests pass after the fix
- [ ] T007 Run `gofmt -l internal/config/` and `go vet ./internal/config/...` to confirm formatting and vet are clean

---

## Dependency Graph (story completion order)

- Phase 1 (Setup, T001) → baseline, no story dependency
- US1 (T002 → T003) → T002 adds the failing regression test, T003 implements the fix; T002 must complete before T003's fix is verified green (red-then-green)
- US2 (T004) → independent of US1; verifies pre-existing behavior is preserved
- US3 (T005) → independent of US1 and US2; verifies pre-existing behavior is preserved
- Final Phase (T006 → T007) → depends on T003 (fix in place); runs full race-detector test suite and vet

Story completion order: US1 → US2 → US3 (P1 first, then P2, then P3), with US2 and US3 independently verifiable once the fix is in.

## Parallel Execution Examples

Tasks that can run in parallel (different files, no dependencies on incomplete tasks):

- `T001` (baseline build/test) runs in parallel with nothing prior — it is the entry point.
- `T004` (verify trailing-separator test) and `T005` (verify multiple-documents test) are independent read-only verifications of `internal/config/config_test.go` and can run in parallel with each other after `T001`.
- `T002` (add regression test) writes `internal/config/config_test.go`, so it must NOT run concurrently with `T004`/`T005` (same file). It runs before `T003`.
- `T006` (race-detector test run) and `T007` (gofmt/vet) both read `internal/config/` after `T003`; they can run in parallel with each other.
Example (after T003 completes):
```sh
go test -race ./internal/config/...   # T006
gofmt -l internal/config/ && go vet ./internal/config/...   # T007
```

## Implementation Strategy (MVP first, incremental delivery)

- **MVP**: User Story 1 (P1) — the core fix in `unmarshalConfig` plus its regression test. Delivers the actual behavior change (reject empty second document).
- **Incremental**: User Stories 2 and 3 (P2, P3) add no new code; they verify existing tests still pass, guarding against regression of the trailing-separator and multiple-command-documents behaviors.
- **Cross-cutting**: Final Phase runs the full race-detector suite and vet to confirm no regressions across the `internal/config` package.

## Data Model Citations

`data-model.md` defines entities (Configuration file, YAML document, Second document, Multiple-documents error) and validation rules (FR-001/FR-005 reject any second document; FR-004 accept trailing separator; FR-006 preserve two-command-doc rejection). These rules have no typed/constrained struct fields with min/max/enum constraints, so no `Entity.field` citations are required. The implementation task T003 maps directly to the validation rules table in `data-model.md`.
