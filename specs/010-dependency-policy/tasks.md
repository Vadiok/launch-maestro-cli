# Tasks: Dependency Policy and Binary-Size Budget

**Input**: Design documents from `/specs/010-dependency-policy/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/measurement-contract.md, quickstart.md

**Tests**: Not requested — this feature adds documentation and a Makefile target only; validation follows quickstart.md scenarios. No test tasks generated.

**Organization**: Tasks are grouped by user story (spec.md User Stories 1–4).

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: User story this task belongs to (US1–US4)
- Exact file paths in every description

## Path Conventions

Repository root paths: `.agents/`, `AGENTS.md`, `README.md`, `Makefile`. No Go source is changed.

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Confirm baseline inputs; no new project structure needed (documentation feature).

- [X] T001 Record current `go.mod` dependency versions and Go version to use as accepted-set data (read `go.mod`; no file changes yet)
- [X] T002 [P] Verify current `Makefile` `build`/`cross-build` flag set and `BUILD_DIR`/naming variables for reuse in the `size` target (read `Makefile`; no file changes yet)

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: The reproducible measurement path must exist before any baseline, budget, or policy section referencing it can be written.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete.

- [X] T003 Add `make size` target to `Makefile`: build linux/amd64 and windows/amd64 binaries with `CGO_ENABLED=0` and production flags (`-trimpath -ldflags "-s -w"` plus version stamping with the date stamp pinned or omitted for determinism), report per-platform uncompressed byte counts on stdout per the contract in `specs/010-dependency-policy/contracts/measurement-contract.md`; add `size` to `.PHONY` and the `help` text
- [X] T004 Run `make size` twice on the unchanged tree and confirm identical byte counts (SC-002 reproducibility gate); record the two numbers for the baseline task

**Checkpoint**: Measurement path ready — user story implementation can begin.

---

## Phase 3: User Story 1 - Maintainer evaluates a candidate library (Priority: P1) 🎯 MVP

**Goal**: The policy document exists with mechanically applicable acceptance criteria, the accepted set, and the rejected set with recorded reasons.

**Independent Test**: quickstart.md Scenario 1 (criteria sections present, criteria applicable to a rejected candidate reproduce the recorded decision).

### Implementation for User Story 1

- [X] T005 [US1] Create `.agents/dependency-policy.md` with the acceptance criteria section stating the FR-002 criteria: actively maintained; GPL-3.0-compatible license; no native (C/cgo) code; minimal transitive dependencies; replaces more project code than it adds; does not change documented user-facing contracts — each criterion written so a reviewer reaches an explicit accept/reject decision (spec.md FR-001, FR-002; all in English per FR-012)
- [X] T006 [US1] Add the accepted set section to `.agents/dependency-policy.md`: the three current dependencies with exact pinned versions from T001, their role, and acceptance reason, per `data-model.md` `Accepted set entry` fields (module path, version, role, reason)
- [X] T007 [US1] Add the rejected set section to `.agents/dependency-policy.md` with all six FR-004 candidates (`spf13/cobra`, `mvdan.cc/sh/v3`, `shirou/gopsutil/v4`, `drone/envsubst`, `olekukonko/tablewriter`, `google/renameio/v2`), each with named failing criteria, size estimate where measured, and revisit conditions per `data-model.md` `Rejected set entry` fields; include re-evaluation/removal rules for accepted entries (spec.md Edge Case 3)
- [X] T008 [US1] Add to `.agents/dependency-policy.md` the delta-reporting rule (FR-007): every dependency-touching change reports a measured size delta against the recorded baseline, with recorded justification required for any exception (per `data-model.md` `Size delta`)

**Checkpoint**: Policy criteria + both sets complete and independently reviewable.

---

## Phase 4: User Story 2 - Maintainer measures binary size reproducibly (Priority: P1)

**Goal**: A single documented command measures production binary size, and the baseline is recorded.

**Independent Test**: quickstart.md Scenario 2 (`make size` twice → identical counts; linux/amd64 equals recorded baseline).

### Implementation for User Story 2

- [X] T009 [US2] Add the measurement instructions section to `.agents/dependency-policy.md`: document `make size` as the single reproducible command, the platforms (linux/amd64, windows/amd64), the production flags, and uncompressed byte semantics (FR-005, contract `specs/010-dependency-policy/contracts/measurement-contract.md`)
- [X] T010 [US2] Record the size baseline in `.agents/dependency-policy.md` using the T004 numbers: per-platform byte counts, date, Go version, build flags — per `data-model.md` `Size baseline` fields — plus the baseline lifecycle rules: re-record at merge time of each accepted dependency; invalidate and re-measure when the measurement configuration changes (FR-006, spec.md Edge Cases 2 and 5)
- [X] T011 [US2] Add the per-package attribution path to `.agents/dependency-policy.md`: `go tool nm -size` as primary, `go-size-analyzer` as optional non-dependency; tie it to the FR-011 trigger (explaining a delta) (see `data-model.md` `Dependency policy document` → attribution section)

**Checkpoint**: Measurement + baseline complete and independently checkable.

---

## Phase 5: User Story 3 - Reviewer enforces the size budget (Priority: P2)

**Goal**: The policy states the numeric budget and the enforcement/justification rules.

**Independent Test**: quickstart.md Scenario 4 (budget rule applied to a rejected candidate's estimate forces the recorded justification requirement).

### Implementation for User Story 3

- [X] T012 [US3] Add the size budget section to `.agents/dependency-policy.md`: 200 KB (0.2 MB) total for the accepted set of planned migrations (REF-15/16/17), uncompressed byte basis, per `data-model.md` `Size budget` fields; state manual review enforcement (no CI gate this phase) and the precedence rule that a passing candidate whose delta exceeds the budget still requires the size criterion to be evaluated and a recorded justification to merge (FR-008, SC-004, spec.md Edge Case 1)

**Checkpoint**: Budget decision rule complete.

---

## Phase 6: User Story 4 - Contributor discovers the policy from project docs (Priority: P3)

**Goal**: One-hop navigation from top-level agent instructions to the full policy.

**Independent Test**: quickstart.md Scenario 3 (AGENTS.md link present, no stale pointers).

### Implementation for User Story 4

- [X] T013 [US4] Add a dependency-policy row/link to `AGENTS.md` (Detailed Instructions table and/or Core Rules) stating that new dependencies are permitted only per `.agents/dependency-policy.md` (FR-009, SC-005)
- [X] T014 [P] [US4] Update the stale `.agents/dependencies.md` filename references in `.agents/to-do/REFACTORING.md` (REF-18 area and checklist) to `.agents/dependency-policy.md` per `specs/010-dependency-policy/research.md` decision R2
- [X] T015 [P] [US4] Add an optional contributor-facing pointer to the policy in `README.md` near the build/contribution instructions (one line, no behavior claims)

**Checkpoint**: Policy discoverable from top-level docs.

---

## Phase 7: Polish & Cross-Cutting Concerns

**Purpose**: Final consistency and quality gates.

- [X] T016 Re-read `.agents/dependency-policy.md` end to end against `specs/010-dependency-policy/quickstart.md` Scenario 1 checklist: all seven sections present, English-only, no placeholder text (FR-012, SC-005)
- [X] T017 Run the full gate: `make fmt && make vet && make test && make lint` (constitution principle IV) and `make size` once more; confirm no code changes and identical byte counts to the recorded baseline
- [X] T018 Run quickstart.md Scenarios 1–4 in order and record outcomes; any failure loops back to the owning task above

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: no dependencies; T001/T002 parallel.
- **Foundational (Phase 2)**: after Setup; T004 depends on T003. BLOCKS US2/US3 content (baseline, budget numbers) and is naturally done before the policy doc is written.
- **US1 (Phase 3)**: depends only on T001 (accepted-set versions); can proceed in parallel with Phase 2, but the policy file's measurement/baseline/budget sections (T009–T012) require T004.
- **US2 (Phase 4)**: depends on T003/T004 (baseline numbers) and T005 (file exists).
- **US3 (Phase 5)**: depends on T010 (baseline to compare against).
- **US4 (Phase 6)**: depends on T005–T012 (link target complete); T013–T015 parallel.
- **Polish (Phase 7)**: after all stories.

### User Story Dependencies

- **US1**: independent testable increment (criteria + sets).
- **US2**: needs the measurement path (foundational), not US1 content.
- **US3**: needs US2's recorded baseline.
- **US4**: needs US1–US3 content to exist as the link target.

### Parallel Opportunities

- T001 ∥ T002; T014 ∥ T015 (different files); T006 ∥ T007 ∥ (T005 must precede them — same file, sequential writes).
- Note: most policy-document tasks write the same file (`.agents/dependency-policy.md`) — implement sequentially in listed order despite story independence.

---

## Parallel Example: User Story 4

```bash
# Different files — run together after US1–US3 content exists:
Task: "T013 Add link in AGENTS.md"
Task: "T014 Fix REFACTORING.md filename references"
Task: "T015 Add README pointer"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Phase 1 + Phase 2 (measurement path).
2. US1 (criteria + sets) — the core REF-18 gate.
3. **STOP and VALIDATE**: quickstart.md Scenario 1.

### Incremental Delivery

1. Foundation → US1 (MVP) → US2 (baseline) → US3 (budget) → US4 (discoverability) → Polish.
2. Each story adds a complete, independently checkable policy section.

---

## Notes

- [P] tasks = different files, no dependencies
- `.agents/dependency-policy.md` tasks are same-file: execute in ID order, never in parallel
- All recorded reasons in English (FR-012)
- Commit after each task or logical group (Conventional Commits, constitution principle IV)
