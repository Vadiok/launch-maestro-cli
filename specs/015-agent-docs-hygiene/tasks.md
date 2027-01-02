---
description: "Task list for REF-14: Agent-facing documentation refresh & repository hygiene"
---

# Tasks: Agent-Facing Documentation Refresh & Repository Hygiene (REF-14)

**Input**: Design documents from `/specs/015-agent-docs-hygiene/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/, quickstart.md (all present)

**Tests**: Not requested — verification is content-based (audit artifact + `make fmt-check`/`make lint` + quickstart scenarios). No test tasks generated.

**Organization**: Tasks grouped by user story (spec.md §User Scenarios). All work is Markdown-only (FR-008).

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to
- Include exact file paths in descriptions

## Path Conventions

Documentation-surface feature: paths are the doc files themselves (AGENTS.md, README.md, `.agents/*.md`, `specs/015-agent-docs-hygiene/*`). No `src/` layout applies.

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Baseline and scaffold before any edits

- [X] T001 Capture verification baseline in the session: run `make fmt-check && make lint` on a clean tree and record exit statuses (evidence for FR-009/SC-005 comparison)
- [X] T002 Create the audit scaffold `specs/015-agent-docs-hygiene/audit.md` with the per-claim table from data-model.md (AuditRecord.claim / verdict / evidence columns) and pre-fill the verified-accurate domains listed in research.md R1 (lock model, termination protocol, per-run state, durations, env expansion, shell, defaults, lint config, API surface)

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Confirm the two already-satisfied requirements so later stories only verify-and-enforce

- [X] T003 Verify FR-002 on disk: `ls .agents/to-do/` shows exactly BUGS.md, FEATURES.md, REFACTORING.md (+ `.gitkeep` infrastructure); record verdict in `specs/015-agent-docs-hygiene/audit.md`
- [X] T004 Verify FR-007 on disk: AGENTS.md links `.agents/dependency-policy.md` (AGENTS.md:68 and :91 per research.md R6); record verdict in `specs/015-agent-docs-hygiene/audit.md`

**Checkpoint**: Baselines and pre-satisfied requirements recorded — user story work can begin in parallel

---

## Phase 3: User Story 1 - Accurate Agent Documentation (Priority: P1) 🎯 MVP

**Goal**: Zero technical claims in AGENTS.md / `.agents/*.md` contradicting current code; audit recorded (FR-004, SC-001).

**Independent Test**: `specs/015-agent-docs-hygiene/audit.md` lists every audited claim with verdict and code evidence; quickstart.md Scenario 4 spot-checks pass.

### Implementation for User Story 1

- [X] T005 [P] [US1] Correct the race-detector claim in `.agents/development-setup.md:33-34`: describe `make test` accurately (no `-race`; race runs are `make coverage` and CI, per Makefile:40-41 and Makefile:72); cite evidence in `specs/015-agent-docs-hygiene/audit.md` (data-model.md AuditRecord.verdict = corrected)
- [X] T006 [P] [US1] Apply the same correction in `.agents/testing-standards.md:32-34`, and reword the coverage floors (config ≥90 / launcher ≥80 / logger ≥70 / overall ≥80) as monitored targets, not enforced gates (research.md R1 item 4)
- [X] T007 [P] [US1] Regenerate the stale project-structure tree in `.agents/development-setup.md:103-143` from the actual tree: include `internal/testutil/`, `internal/launcher/terminate.go`/`pidstore.go`/filelock/shell/env/durations files, `REFACTORING.md` in `.agents/to-do/`, full `api/` file list, `specs/` and `.specify/`
- [X] T008 [P] [US1] Fix the release-tooling claim in `.agents/development-setup.md:234`: replace "GoReleaser (if configured)" with the actual flow (`make release TAG=vX.Y.Z` + `.github/workflows/release.yml`); add the missing `vuln` and `cross-build` CI jobs to the pipeline list (lines 63-68) if space allows
- [X] T009 [P] [US1] Update the structure sketch in `.agents/quick-reference.md:17-26` to include `internal/testutil`
- [X] T010 [US1] Complete the claim-by-claim audit in `specs/015-agent-docs-hygiene/audit.md`: cover every technical claim in AGENTS.md and all `.agents/*.md` (process-management.md, linting-config.md, api-package.md, dependency-policy.md, quick-reference.md, contributing.md, testing-standards.md, development-setup.md) against source; each row has claim, verdict (accurate/corrected), and code evidence (file:line) per data-model.md AuditRecord

**Checkpoint**: All audited claims accurate or corrected with evidence; stories 2-4 may proceed independently

---

## Phase 4: User Story 2 - Root Contains Only Live Artifacts (Priority: P1)

**Goal**: Historical review artifacts gone from root; references repaired (FR-001, SC-002).

**Independent Test**: quickstart.md Scenario 1 passes (no `analysis-report.md`/`remediation-suggestions.md` at root; to-do dir exact) and Scenario 6 passes (no live references).

### Implementation for User Story 2

- [X] T011 [US2] Delete `analysis-report.md` from the repository root (git history is the retrieval path; `remediation-suggestions.md` already absent — record both in `specs/015-agent-docs-hygiene/audit.md`)
- [X] T012 [US2] Reword the artifact reference in `.agents/to-do/REFACTORING.md:385` to past tense ("deleted; see git history") so no live link to the deleted file remains; leave intentional mentions inside `specs/015-agent-docs-hygiene/` untouched

**Checkpoint**: Root clean; no broken references (edge case handled)

---

## Phase 5: User Story 3 - Generated Command Mirrors Documented (Priority: P2)

**Goal**: Docs state `.opencode/commands/` and `.qwen/commands/` are generated mirrors of a single source (FR-003).

**Independent Test**: quickstart.md Scenario 2 passes (grep finds the mirror note naming the manifests).

### Implementation for User Story 3

- [X] T013 [US3] Add a "Generated command mirrors" section to `.agents/development-setup.md` (or AGENTS.md near the tooling section): both directories are generated from the spec-kit CLI (core commands) plus `.specify/extensions/{assess,bug,worktrees}/commands/` (extension commands); never hand-edit; the SHA-256 manifests `.specify/integrations/opencode.manifest.json` and `.specify/integrations/qwen.manifest.json` are the record of truth (data-model.md Generated Command Mirror.manifest); note the known manifest-consistent asymmetry (11 extension commands installed only for opencode) as reported state, not drift to fix (research.md R3)

**Checkpoint**: Mirror provenance documented; mirrors themselves untouched byte-for-byte

---

## Phase 6: User Story 4 - Module Map & Single Platform Matrix (Priority: P2)

**Goal**: Orientation artifacts exist and are linked (FR-005, FR-006, SC-003, SC-004).

**Independent Test**: quickstart.md Scenario 3 passes (both files exist; AGENTS.md and README.md link them; map row count matches `go list ./...`; exactly one matrix).

### Implementation for User Story 4

- [X] T014 [P] [US4] Create `.agents/module-map.md`: one row per package — `api/`, `cmd/launch-maestro-cli/`, `internal/cli/`, `internal/config/`, `internal/launcher/`, `internal/logger/`, `internal/testutil/` — each with responsibility and key files per data-model.md ModuleMap.package/responsibility/key_files (inventory in research.md R4); 100% package coverage is the SC-003 gate
- [X] T015 [P] [US4] Create `.agents/platform-matrix.md`: single matrix consolidating per-OS behavior from README (identity/signal table README.md:249-254, Windows shell caveats README.md:433-444, lock behavior README.md:296-310) and the build-tagged files (`procid_*`, `sysproc_*`, `filelock_*`, `shell*`): rows per data-model.md Platform Capability Matrix.capability with linux/darwin/windows/other-unix cells (supported / degraded / unsupported) and a source-of-truth file reference per capability (research.md R5)
- [X] T016 [US4] Link `.agents/module-map.md` from AGENTS.md (in the package-structure/detailed-instructions area) per data-model.md Documentation Artifact.linked_from (FR-005)
- [X] T017 [US4] Link `.agents/platform-matrix.md` from README.md (near the current per-OS notes), and replace README's restated per-OS tables with links to the matrix so it is the only such matrix (FR-006, acceptance scenario 4.2)

**Checkpoint**: Orientation artifacts published; all FR/SC deliverables in place

---

## Phase 7: Polish & Cross-Cutting Concerns

**Purpose**: Final gates and consistency

- [X] T018 [P] Cross-link sweep: grep all edited docs for references to `.agents/platform-matrix.md` subjects and to the deleted `analysis-report.md`/`remediation-suggestions.md`; ensure other docs reference the matrix by link, not restated tables (data-model.md Link contract C2)
- [X] T019 Confirm FR-008: `git diff --name-only` contains only `*.md` files plus the `analysis-report.md` deletion
- [X] T020 Re-run gates: `make fmt-check && make lint && go build ./...` all exit 0 (FR-009, SC-005)
- [X] T021 Run all six validation scenarios in `specs/015-agent-docs-hygiene/quickstart.md` and record results

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — start immediately
- **Foundational (Phase 2)**: Depends on Phase 1 (audit scaffold needed for verdict recording)
- **User Stories (Phases 3-6)**: All depend on Phase 2; the four stories are independent of each other and can run in parallel
- **Polish (Phase 7)**: Depends on all user stories being complete

### User Story Dependencies

- **US1 (P1)**: After Phase 2 — no other-story dependencies
- **US2 (P1)**: After Phase 2 — no other-story dependencies
- **US3 (P2)**: After Phase 2 — no other-story dependencies
- **US4 (P2)**: After Phase 2 — no other-story dependencies

### Within Each User Story

- Corrections before audit recording (US1: T005-T009 before/alongside T010)
- Deletion before reference repair (US2: T011 before T012)
- Files created before links (US4: T014/T015 before T016/T017)

### Parallel Opportunities

- T005-T009 all touch different `.agents/` files — fully parallel
- US2, US3, US4 phases are disjoint file sets — parallelizable across stories
- T014 and T015 create separate new files — parallel

---

## Parallel Example: User Story 1

```bash
# Launch corrections across distinct files together:
Task: "Correct race-detector claim in .agents/development-setup.md"   # T005
Task: "Correct testing-standards.md claims"                          # T006
Task: "Fix release-tooling claim in .agents/development-setup.md"   # T008
Task: "Update quick-reference.md structure sketch"                   # T009
# Then regenerate the dev-setup tree (T007) and complete the audit (T010).
```

---

## Implementation Strategy

### MVP First (User Story 1 + 2)

Both P1 stories are small; complete US1 (claim corrections + audit) and US2 (deletion + reference repair) for an MVP that removes every stale/misleading artifact. US3 and US4 add the orientation artifacts.

### Incremental Delivery

1. Phase 1-2: baseline + pre-satisfied requirement verification
2. US1: accurate docs + audit → validate via quickstart Scenario 4
3. US2: clean root → validate via Scenarios 1 & 6
4. US3: mirror note → validate via Scenario 2
5. US4: map + matrix + links → validate via Scenario 3
6. Phase 7: cross-link sweep, FR-008 diff check, gates re-run

---

## Notes

- [P] tasks = different files, no dependencies
- [Story] label maps task to spec.md user story for traceability
- FR-008 hard constraint: only Markdown files change; code, Makefile, and mirrors untouched
- Commit after each task or logical group; Conventional Commits (Constitution IV)
- research.md holds the code evidence (file:line) for every correction — implementers must consult it rather than re-auditing from scratch
