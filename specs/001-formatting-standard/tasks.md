---

description: "Task list for the Project Formatting Standard feature"
---

# Tasks: Project Formatting Standard

**Input**: Design documents from `/specs/001-formatting-standard/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, quickstart.md

**Tests**: Not requested. The spec forbids new tests and requires the existing suite to pass
unchanged (FR-012), so no test tasks are generated; verification tasks use command exit codes
instead.

**Organization**: Tasks are grouped by user story. Because most of the standard already exists in
history (plan §Summary), several tasks verify and repair rather than create; each phase still ends in
an independently checkable state.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (US1–US5)
- Exact file paths appear in every description

## Path Conventions

Single Go module at the repository root; tooling configuration lives at the root, sources under
`api/`, `cmd/`, `internal/`.

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Confirm the configuration baseline the stories build on; change nothing.

- [X] T001 Verify `.golangci.yml` satisfies FR-001/FR-002 and record the result: `version: "2"`, `run.go: "1.27"`, `run.tests: true`, `formatters.enable` containing `gofumpt` and `goimports`, and `formatters.settings.goimports.local-prefixes` equal to `github.com/vadiok/launch-maestro-cli` (`data-model.md` FormattingStandard.schemaVersion, FormattingStandard.goVersion, FormattingStandard.lintTests, FormattingStandard.localImportPrefix)
- [X] T002 [P] Verify `.golangci.yml` formatter extras and exclusions against `data-model.md` FormattingStandard.gofumptExtras, FormattingStandard.importGroups and FormattingStandard.excludedPaths: `gci` sections `standard → default → prefix(module)` with `custom-order: true`, and exclusions covering `bin` and `vendor`
- [X] T003 [P] Verify `.editorconfig` and `.gitattributes` against `data-model.md` FormattingStandard.lineEnding, FormattingStandard.indent and FormattingStandard.finalNewline: LF for all text, tabs for `*.go` and Makefiles, two spaces for YAML/JSON/MD, `* text=auto eol=lf`

**Checkpoint**: Baseline documented; no file modified.

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Repair the broken formatting check that every story's verification depends on.

**⚠️ CRITICAL**: `make fmt-check` currently fails on every run with `Error: unknown flag: --fast`; nothing downstream can be verified until this is fixed.

- [X] T004 Replace the `fmt-check` recipe in `Makefile` with `golangci-lint fmt --diff` so the target is formatting-only, non-mutating, and exits non-zero on deviation (FR-004; `data-model.md` FormattingStandard.localImportPrefix governs which configuration it reads)
- [X] T005 Update the `.PHONY` declaration and `help` output in `Makefile`: add `fmt` and `fmt-check`, and replace the stale "gofmt + goimports" label with an accurate description naming the configured formatters (FR-003, FR-013)
- [X] T006 Run `make fmt-check` on the clean tree and record the exit status (expected 0) as the baseline evidence for SC-002

**Checkpoint**: `make fmt` and `make fmt-check` both behave correctly; the check no longer errors on a clean tree.

---

## Phase 3: User Story 1 - One-command formatting with a reliable check (Priority: P1) 🎯 MVP

**Goal**: A contributor formats with one command and verifies with a second that fails only on formatting.

**Independent Test**: On a clean tree `make fmt` changes nothing; with a formatting-only deviation both `make fmt-check` and `golangci-lint run` fail and name the file; `make fmt` restores compliance.

- [X] T007 [US1] Confirm the `fmt` target in `Makefile` is a no-op on the clean tree: run it, then `git status --porcelain`, and record an empty result as SC-002 evidence
- [X] T008 [US1] Execute quickstart scenario 2 as written in `specs/001-formatting-standard/quickstart.md`: introduce the import-group deviation in `internal/config/config.go`, capture `make fmt-check` and `golangci-lint run ./internal/config/` exit codes and messages, then discard the probe with `git checkout -- internal/config/config.go` (SC-001; `data-model.md` VerificationEvidence)
- [X] T009 [US1] Execute quickstart scenario 3 to prove the fixer restores compliance and the check then exits 0 (SC-001, SC-002)

**Checkpoint**: US1 is independently verifiable with the two Make targets alone.

---

## Phase 4: User Story 2 - Formatting enforced in continuous integration (Priority: P1)

**Goal**: The CI lint job fails on unformatted code with a failure attributable to formatting.

**Independent Test**: A branch containing one unformatted file fails the lint job; the clean branch passes.

- [X] T010 [US2] Add a formatting-check step to the `lint` job in `.github/workflows/ci.yml`, running `make fmt-check` before the `golangci/golangci-lint-action@v9` step and named so the failure reads as a formatting failure (FR-006; pending confirmation of clarify Q3, whose alternative removes this step and relies on the action)
- [X] T011 [US2] Confirm the action's own formatter reporting still works alongside the new step by re-running quickstart scenario 4 and recording both exit codes (`golangci-lint run` already reports `File is not properly formatted (gci)`, verified in plan §Summary)
- [X] T012 [US2] Verify local and CI parity by running the formatting check through the pinned version `go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 fmt --diff` and recording exit 0 on the clean tree (SC-001, FR-006)

**Checkpoint**: CI enforcement is in place and attributable, with parity to the pinned toolchain.

---

## Phase 5: User Story 3 - Tooling change reviewed separately from the bulk reformat (Priority: P2)

**Goal**: Reviewers see tooling/documentation intent apart from mechanical reformatting.

**Independent Test**: The change set has one tooling commit; a second commit appears only if the formatter changes files, and that commit touches Go sources only.

- [X] T013 [US3] Run `golangci-lint fmt` and decide the commit split: if it produces a diff, stage only those Go files for a separate reformat commit; if not, record `34b8bca "Auto formatter"` as the cited reformat commit in the PR description instead of creating an empty commit (FR-011; `data-model.md` ChangeSet.reformatCommit, ChangeSet.ordering)
- [X] T014 [US3] Confirm no test file is touched by either commit: `git diff --name-only -- '*_test.go'` must be empty, and `git show --stat` must show the tooling commit touching only `Makefile`, `.github/workflows/ci.yml`, `README.md`, `AGENTS.md`, `.agents/linting-config.md` (FR-012, SC-004; `data-model.md` ChangeSet.toolingCommit, ChangeSet.forbidden)

**Checkpoint**: The change set is reviewable as intent plus consequence.

---

## Phase 6: User Story 4 - Consistent line endings and indentation across editors and operating systems (Priority: P2)

**Goal**: Every contributor produces the same bytes: LF, tabs for Go, two spaces for YAML/JSON/MD.

**Independent Test**: A file added under an editor honouring the declared rules is stored with LF and the file type's indentation; untouched files do not change.

- [X] T015 [US4] Normalize only the three documentation files edited by this change (`README.md`, `AGENTS.md`, `.agents/linting-config.md`) for final newline and trailing whitespace, leaving every other non-Go file byte-identical (FR-010; clarify Q2 = C; `data-model.md` FormattingStandard.finalNewline)
- [X] T016 [US4] Verify the attributes take effect on a freshly added file: create a temporary file at the repository root, commit it locally, confirm `git ls-files --eol` reports `i/lf` for it, then remove it from history (SC-005)

**Checkpoint**: Line-ending and indentation rules are declared and demonstrably applied.

---

## Phase 7: User Story 5 - Documentation states the standard (Priority: P3)

**Goal**: The three maintained documentation surfaces describe the standard accurately.

**Independent Test**: Reading the docs yields no statement that contradicts `.golangci.yml`, `Makefile` or `ci.yml`.

- [X] T017 [P] [US5] Update the Development section of `README.md` to list `make fmt` and `make fmt-check` with accurate descriptions and name `.golangci.yml` as the authoritative configuration (FR-013, SC-006)
- [X] T018 [P] [US5] Update the Code Style section of `AGENTS.md` to replace "Use `gofmt` and `goimports`" with the enforced standard: `gofumpt`, `goimports` with the module path as local prefix, `gci` grouping, and the fact that `golangci-lint run` and CI fail on formatter findings (FR-014)
- [X] T019 [P] [US5] Rewrite the formatter guidance in `.agents/linting-config.md`: document the `formatters:` block, remove the false "no `formatters:` section, `fmt` is a no-op" claim at line 53, and describe `golangci-lint fmt`, `fmt --diff` and CI reporting (FR-014, FR-015)
- [X] T020 [US5] Execute quickstart scenario 6 to sweep for contradictions across all three documents and the `Makefile` help text, confirming the stale-claim grep returns nothing (SC-006)

**Checkpoint**: Documentation and configuration agree.

---

## Phase 8: Polish & Cross-Cutting Concerns

**Purpose**: Final gate and evidence capture.

- [X] T021 Run the full local gate from the repository root: `make fmt && make vet && make test && make lint`, and record every exit status (constitution IV; `data-model.md` VerificationEvidence)
- [X] T022 Run `go test -race ./...` and record the pass count, confirming SC-003 with zero test-file edits
- [X] T023 [P] Re-run quickstart scenarios 1–8 end to end and append the observed exit codes to the PR description (SC-001 through SC-006)
- [X] T024 [P] Verify the documentation diff contains no non-ASCII artifacts and that new text is English-only (constitution II)

---

## Dependencies & Execution Order

### Phase Dependencies

- **Phase 1 (Setup)**: no dependencies; read-only verification
- **Phase 2 (Foundational)**: independent of Phase 1, blocks Phases 3–8 because every check depends on a working `fmt-check`
- **Phase 3 (US1)**: depends on Phase 2
- **Phase 4 (US2)**: depends on Phase 2; independent of US1's probe tasks
- **Phase 5 (US3)**: depends on Phases 3 and 4, because the commit split happens after all edits
- **Phase 6 (US4)**: depends on Phase 2 only; can run alongside US1
- **Phase 7 (US5)**: depends on Phase 2 (documented commands must be true); independent of US1–US4 edits
- **Phase 8 (Polish)**: depends on all preceding phases

### User Story Dependencies

- **US1 (P1)**: no story dependencies — the MVP
- **US2 (P1)**: needs the repaired `fmt-check` from Phase 2, but not US1's verification tasks
- **US3 (P2)**: needs US1 and US2 complete, since it splits their output into commits
- **US4 (P2)**: independent of US1–US3
- **US5 (P3)**: independent; must be finished before Polish

### Parallel Opportunities

- T001, T002, T003 (Phase 1, three different concerns in two files — run sequentially if editing is involved)
- T004 and T005 touch the same file (`Makefile`) and must not run in parallel
- T010 and T011 both touch `.github/workflows/ci.yml` (sequential)
- T015 (docs normalization) can run in parallel with T010–T012 (CI work) because the files are disjoint
- T017, T018, T019 are three different files and are marked `[P]`
- T023 and T024 are `[P]`

## Parallel Execution Examples

### User Story 1

```text
T007 → T008 → T009   (sequential: each probe depends on the previous tree state)
```

### User Story 5

```text
T017 (README.md)  ┐
T018 (AGENTS.md)  ├─ parallel
T019 (.agents/linting-config.md) ┘
        ↓
T020 (contradiction sweep)
```

### CI and documentation together

```text
T010 (ci.yml)  ─┐
T015 (docs normalization) ─┤ parallel, disjoint files
T017–T019 (three docs) ─────┘
```

## Implementation Strategy

**MVP first**: Phase 1 → Phase 2 → US1. That alone delivers a working format/check pair and proves
SC-001 and SC-002, which are the acceptance criteria that currently fail (`fmt-check` is broken
today).

**Incremental delivery**:

1. Phases 1–2: repair `fmt-check`, fix help text — one small commit-worthy change.
2. US1 + US2: prove the loop and wire CI — still configuration only.
3. US4 + US5: normalize touched docs and align documentation.
4. US3 + Polish: split commits, run the full gate, capture evidence.

**Note on scope**: Because the formatter configuration and the bulk reformat already exist in
history, this task list is dominated by repair, wiring and proof tasks. That is intentional: the
acceptance criteria are behavioral claims about existing tooling, and each one is closed by a recorded
exit status rather than new code.

---

## Recorded Evidence

Captured on 2026-12-24 from the repository root, `golangci-lint` 2.15.0 (the CI pin),
Go 1.27.5, on the tooling commit `eb96aa1`.

| Criterion | Command | Observation |
|-----------|---------|-------------|
| SC-002 | `make fmt` then `git status --porcelain` | exit 0, zero modified files |
| SC-001 (fail) | probe: blank line removed after `"time"` in `internal/config/config.go`, then `make fmt-check` | `make` exit 2 (recipe exit 1); diff names `internal/config/config.go` |
| SC-001 (fail) | same probe, `golangci-lint run ./internal/config/` | exit 1, `internal/config/config.go:15:1: File is not properly formatted (gci)` |
| SC-001 (restore) | `make fmt` then `make fmt-check` | exit 0, 0 issues; tree clean |
| SC-001 / FR-006 | pinned `go run ...@v2.15.0 fmt --diff` | exit 0 on the clean tree (local/CI parity) |
| SC-003 | `make fmt && make vet && make test && make lint` | 0 / 0 / 0 / 0; 393 passing cases, `0 issues` |
| SC-003 | `go test -race ./...` | exit 0, all five packages `ok`; `git diff --name-only -- '*_test.go'` empty |
| SC-004 | `git show --stat --oneline HEAD` | `eb96aa1` touches `Makefile`, `.github/workflows/ci.yml`, `README.md`, `AGENTS.md`, `.agents/linting-config.md`, `.agents/development-setup.md` and `.agents/skills/autofix-lint.md` only; zero `*_test.go`. `golangci-lint fmt` produced no diff, so no reformat commit; `34b8bca` is cited instead |
| SC-005 | CRLF probe file added, committed, `git ls-files --eol` | `i/lf  w/crlf  attr/text=auto eol=lf`; probe removed from history afterwards |
| SC-006 | `grep -n -i "no formatters\|gofmt + goimports"` across the three docs and `Makefile` | exit 1 (no matches) |

---

## Phase 9: Convergence

**Purpose**: Close the gaps found by `/speckit.converge` between the specification, plan and
completed tasks and the current codebase. Ordered by severity; completing these is the job of
`/speckit.implement`.

- [X] T025 Correct the stale formatter note in `.agents/skills/autofix-lint.md:25`, which still claims the project has no `formatters:` section and that `fmt` is a no-op: describe `golangci-lint fmt` as applying the configured `gofumpt`, `goimports` and `gci` formatters, and `golangci-lint fmt --diff` as the non-mutating check per FR-015 (contradicts)
- [X] T026 Replace the "gofmt + goimports" label on `make fmt` in `.agents/development-setup.md:39` with the enforced formatter set and add `make fmt-check` to that command list, matching `Makefile:17-18` per FR-014 (contradicts)
- [X] T027 Add the formatting gate to the "CI Pipeline" list and the pre-commit checklist in `.agents/development-setup.md:60-69`, so the lint job's `make fmt-check` step (`.github/workflows/ci.yml:59-62`) is documented as a required check per FR-014 (partial)
- [X] T028 Update the editor setup in `.agents/development-setup.md:75-88` so the recommended format-on-save configuration applies the enforced standard (`gofumpt`, `goimports` with the module prefix, `gci` grouping) instead of `"go.formatTool": "goimports"` alone per FR-014 (partial)
- [X] T029 Remove or replace the reference to `make install-tools` in `.agents/development-setup.md:11`, which does not exist in `Makefile`, so the setup guide documents only real targets per FR-014 (contradicts)
- [X] T030 Make the `fmt` and `fmt-check` recipes in `Makefile` report a clear, actionable message when `golangci-lint` is not on `PATH`, instead of failing with a bare "No such file or directory" in the shell's locale per the missing-toolchain edge case in spec.md (partial)
- [X] T031 Draft the PR description for this change set: cite the tooling commit `1ee37cd`, cite `34b8bca "Auto formatter"` as the reformat commit (`golangci-lint fmt` produced no diff), and include the exit codes recorded in the Recorded Evidence table per T013 and T023 (missing)

---

## Phase 10: Convergence

**Purpose**: Close the single gap left after the Phase 9 work. Completing this is the job of
`/speckit.implement`.

- [X] T032 Squash the follow-up commit `281021e` (agent-doc alignment plus the `Makefile` toolchain guard) into the tooling commit `1ee37cd`, keeping the spec-only commits `70cedda` and `583a9bb` separate, so the change set is exactly one tooling commit plus the cited reformat commit `34b8bca` as required by SC-004 (partial)

---

## Phase 11: Convergence

**Purpose**: Repair the commit references invalidated by the T032 squash. Completing this is the
job of `/speckit.implement`.

- [X] T033 Update the commit references in `specs/001-formatting-standard/pr-description.md` (change-set table and the SC-004 evidence row) and in the Recorded Evidence table of `tasks.md` to name the tooling commit `eb96aa1` and the bookkeeping commit `88c5668`, correct the tooling commit's file list to the seven files it now contains, and delete the sentence claiming a separate later correction commit, because `1ee37cd` is no longer reachable from the branch per T031 and SC-004 (contradicts)
