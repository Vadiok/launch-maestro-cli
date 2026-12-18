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

- [X] T001 [P] Verify baseline: `go build ./...` and `go test ./internal/config/...` pass before changes
  - Result: `go build ./...` and `go test ./internal/config/...` pass (Go 1.27.5). The implementation of T003–T006 was already present in the working tree when this run started; the pre-fix behavior was verified against `HEAD` in a separate checkout, where the new regression test fails (see SC-007 in T003).
- [X] T002 [P] Record the `internal/config` coverage baseline with `make coverage` so the 90% floor can be compared after the fix
  - Result: `internal/config` coverage is 92.3% (floor 90%); the new code paths (`firstYAMLDocument`, `findYAMLSeparators`, `isYAMLComment`, `wrapConfigError`) are fully covered.

---

## Phase 3: User Story 1 - Reject empty second YAML document (Priority: P1) 🎯 MVP

**Goal**: Reject any second YAML document even when it holds no commands — empty, whitespace-only, comments-only, `commands: []`, or an unrelated mapping.

**Independent Test**: Load a config with one command document followed by `---` and `commands: []` → the load fails with the multiple-documents error; no command is started.

**Tests for User Story 1** (explicitly required by FR-007):

- [X] T003 [US1] Add table-driven regression test `TestLoad_RejectsSecondDocument` in internal/config/config_test.go covering: `commands: []`, an empty second document, a whitespace-only second document (a blank line after the separator), a comments-only second document, an unrelated mapping (`foo: bar`), and two trailing `---`; every case must fail and the error must state that multiple YAML documents are not supported
  - Result: added, with the extra case "comment between the documents". The test fails against the pre-fix code (verified in a clean checkout of `HEAD`) and passes with the fix (SC-007).
- [X] T004 [US1] Modify `unmarshalConfig` in internal/config/config.go to reject any second document: identify document separators in the raw bytes (a line that consists of `---` at column 0, optionally followed by spaces or tabs; an indented `---` inside a block scalar is content, not a separator; a separator that opens the file starts the first document), tolerate only a separator that is the last line of the file with nothing after it, and reject the file when any separator is followed by further content (including a blank line or a comment-only line); decode any document after the first into `yaml.Node` so an unknown field there cannot mask the multiple-documents error
  - Result: implemented in `firstYAMLDocument`, `findYAMLSeparators` and `isYAMLSeparator`. A comment before a leading separator is not content, so such a separator still opens the first document — without this, a single valid document that starts with a comment was rejected.

**Implementation for User Story 1**:

- [X] T005 [US1] Make the rejection name the configuration file (FR-011): wrap `errMultipleYAMLDocuments` with the absolute path at the `Load` and `LoadRaw` boundary in internal/config/config.go, keeping the message that states that multiple YAML documents are not supported (FR-002)
- [X] T006 [US1] Extend `TestLoad_RejectsSecondDocument` to assert the error text contains both `multiple YAML documents` and the absolute path of the temporary config file (FR-002, FR-011), and add the same assertions for `LoadRaw` so that both loaders are covered (FR-011)

---

## Phase 4: User Story 2 - Trailing document separator still accepted (Priority: P2)

**Goal**: Preserve acceptance of a single document followed by a trailing `---` separator and EOF.

- [X] T007 [P] [US2] Verify `TestLoad_AcceptsTrailingDocumentSeparator` still passes after T004 (no code change expected), and extend the acceptance table with a leading `---` before the first document and a `---` line indented inside a block scalar — both must load as a single document
  - Result: the acceptance table holds "trailing separator", "leading separator", "separator inside a block scalar", "comment before the leading separator" and "indented comment before the leading separator"; all load as a single document.

---

## Phase 5: User Story 3 - Multiple command-carrying documents remain rejected (Priority: P3)

**Goal**: Preserve rejection of two documents each holding commands.

- [X] T008 [P] [US3] Verify `TestLoad_RejectsMultipleDocuments` still passes after T004 (no code change expected)

---

## Phase 6: End-to-end and scope verification

- [X] T009 Verify end to end that a two-document configuration makes `launch-maestro-cli validate --config <file>` exit non-zero and report the multiple-documents error naming the file, and that `launch-maestro-cli --config <file>` exits non-zero without starting the configured command — verify the latter with a command that has an observable side effect (for example `touch <marker>`) and assert that the marker does not exist (FR-003, SC-006)
  - Result: `validate` exits 1 with "config file <absolute path>: multiple YAML documents are not supported"; the run path exits 1, the `touch` marker is not created and no PID file is written. The same configuration without the second document still launches the command (positive control).
- [X] T010 [P] Verify scope: `go mod tidy` leaves `go.mod` and `go.sum` unchanged, `api/` and `cmd/` are untouched, and the YAML schema in `internal/config/config.go` is unchanged — the `yaml:` struct tags of `Config` and `Command` keep their names (FR-008, FR-009)
  - Result: `go mod tidy` leaves `go.mod` and `go.sum` unchanged; `git status` shows no change under `api/` or `cmd/`; the `yaml:` tags of `Config` and `Command` are unchanged.

---

## Final Phase: Polish & Cross-Cutting Concerns

- [X] T011 Run the mandated verification loop `make fmt && make vet && make test && make lint`
  - Result: `make fmt`, `make vet`, `make test` (race detector) and `make lint` (golangci-lint 2.15.0, 0 issues) all pass.
- [X] T012 Run `make coverage` and confirm the `internal/config` package is at or above the 90% coverage floor
  - Result: `internal/config` 92.3%, `api` 90.5%, `internal/launcher` 83.6%, `internal/logger` 95.7%, total 85.8%.
- [X] T013 Update README.md to state that a second YAML document is rejected even when it is empty or holds no commands; the README already states that a file with several YAML documents is rejected and that a final `---` line is tolerated, so keep that wording and add the empty-second-document case
  - Result: the existing wording is kept and the empty-second-document case is added.
- [ ] T014 Commit with a Conventional Commit message (`fix(config): reject any second YAML document`) and open a pull request whose title uses `<type>(<scope>): <description>`
  - Result: the commit `a4691c4` (`fix(config): reject any second YAML document`) was created and pushed to `003-fix-empty-second-yaml-document` over SSH. The pull request is still open: this environment has no GitHub API token, no `gh` CLI and no GUI tool, so the pull request has to be created from the browser.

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
