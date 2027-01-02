# Tasks: Public `api` Package Hygiene (REF-11)

**Input**: Design documents from `specs/013-api-package-hygiene/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/api.md, quickstart.md

**Tests**: Included — the spec mandates a dedicated nil-guard test (FR-004) and the
constitution requires test-first, race-clean, stdlib-only tests colocated in the
same package.

**Organization**: Tasks are grouped by user story (P1 docs hygiene, P2 nil guard,
P3 signature governance) to enable independent implementation and testing.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (US1, US2, US3)
- Include exact file paths in descriptions

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Project initialization — none required: the Go module, linting
(`.golangci.yml`), formatting (`make fmt`), and test infrastructure already exist in
the repository root. Proceed directly.

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: None — no shared infrastructure is needed; both implementation stories
edit only `api/api.go` and its test files, so they MUST be executed sequentially
(same-file constraint), not in parallel.

**Checkpoint**: Proceed to User Story 1.

---

## Phase 3: User Story 1 - Documentation references only importable symbols (Priority: P1) 🎯 MVP

**Goal**: Every exported doc comment in the `api` package references only
`api`-importable symbols, and the load/edit/save flow plus run contract are
described accurately and consistently.

**Independent Test**: Full-text check (quickstart.md Scenario 1) —
`grep -rn "internal/\|config\.Load" api/*.go | grep -v _test.go` prints nothing;
godoc review (`go doc ./api`) confirms flow and contract accuracy per FR-001/FR-002.

### Implementation for User Story 1

- [X] T001 [US1] Record the doc-comment baseline in `api/api.go`: run the quickstart.md Scenario 1 grep and list every violating exported comment (known: `Validate` references internal `config.Load`; alias comments state internal provenance)
- [X] T002 [US1] Rewrite the `Validate` doc comment in `api/api.go` to describe warning inspection via `Config.Warnings` (data-model.md §Warnings) instead of the internal-only `config.Load`
- [X] T003 [US1] Rewrite the alias doc comments in `api/api.go` (`Config`, `Command`, `StringOrList`, `DelaySeconds`, `TimeoutSeconds`, `HealthCheck`) to describe each type's purpose for consumers without naming the internal package or implying consumers should reach internal types
- [X] T004 [US1] Make the load → edit → save flow description mutually consistent across the `LoadConfig`, `LoadConfigRaw`, `SaveConfig`, `AddCommand`, `RemoveCommand` doc comments in `api/api.go` (per contracts/api.md §Configuration load/edit/save flow; remove the duplicated flow text in `LoadConfig`)
- [X] T005 [US1] Verify the run-contract documentation in `api/api.go` (`NewRunner`, `Run`, package comment) accurately describes config copy at creation, `prepareErr` surfacing on `Run`, and launch-guard matching via `ErrCommandsAlreadyRunning`/`RunningCommandsError` (contracts/api.md §Runner contract); correct wording without changing signatures
- [X] T006 [US1] Re-run the quickstart.md Scenario 1 full-text check and `go doc ./api` review; confirm zero internal references and `make lint` passes (godot)

**Checkpoint**: US1 complete — documentation is consumer-accurate; verify independently before proceeding.

---

## Phase 4: User Story 2 - Nil configuration handled predictably (Priority: P2)

**Goal**: `NewRunner(nil)` returns `(nil, clear error)` with no side effects and no
panic; all call sites and tests updated in the same change.

**Independent Test**: `go test -race ./api/ -run TestNewRunner_NilConfig -v` passes
and the full `go test -race ./api/` suite stays green (quickstart.md Scenario 2).

### Tests for User Story 2 (write first, must fail before implementation)

- [X] T007 [P] [US2] Add `TestNewRunner_NilConfig` to `api/api_test.go`: table-driven cases asserting a descriptive error, a nil runner, and no panic (FR-003/FR-004); confirm it fails before the guard exists

### Implementation for User Story 2

- [X] T008 [US2] Change `NewRunner` in `api/api.go` to return `(*Runner, error)`; add a nil-configuration guard at the top (before options are applied) returning a clear English error per the Runner creation contract in contracts/api.md §`NewRunner` rules (no PID store touched, no callbacks, no launcher constructed)
- [X] T009 [US2] Update every `NewRunner` call site in `api/api_test.go`, `api/sysproc_unix_test.go`, `api/sysproc_windows_test.go` to the two-return form; keep all existing assertions meaningful (FR-004: existing tests remain green)
- [X] T010 [US2] Confirm `copyConfig` is now unreachable with nil cfg via the guard (no defensive duplication needed) and that no other public entry point (`SaveConfig`, `Validate`, `Order`, `AddCommand`, `RemoveCommand`) changed behavior in `api/api.go`

**Checkpoint**: US2 complete — nil guard in place, entire api suite race-clean.

---

## Phase 5: User Story 3 - Signature governance for the future API surface (Priority: P3)

**Goal**: No deprecated wrappers, compat aliases, or duplicate entry points were
introduced; all signatures except the sanctioned `NewRunner` change are untouched
(stop-result surfacing stays deferred to FEA-03).

**Independent Test**: Diff review of `api/api.go` — only `NewRunner`'s signature
changed; `Stop`/`StopUnverified`/`StopAll` still discard stop results exactly as
before (spec §FR-005).

### Verification for User Story 3

- [X] T011 [US3] Review the change diff for `api/api.go` against contracts/api.md: confirm no compat wrappers or aliases exist, no duplicate entry points were added, and `Stop`/`StopUnverified`/`StopAll` signatures are unchanged (FR-005)
- [X] T012 [US3] Confirm the plan and spec text (specs/013-api-package-hygiene/) still state that FEA-03 owns signature reshaping in one breaking change; no spec/plan drift introduced

**Checkpoint**: US3 is a governance constraint verified by review; no code changes belong to it.

---

## Phase 6: Polish & Cross-Cutting Concerns

- [X] T013 [P] Update the `api` usage examples in `README.md` to the two-return `NewRunner` form (FR-007)
- [X] T014 [P] Update `.agents/api-package.md` to the two-return `NewRunner` form and keep it consistent with the new doc-comment wording (FR-007)
- [X] T015 Run the full quality gates: `make fmt && make vet && make test && make lint && make fmt-check` and `go test -race ./...` (SC-003)
- [X] T016 Cross-build check: `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ./...` and `CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build ./...` (SC-003)
- [X] T017 Run all quickstart.md scenarios end-to-end and record outcomes (SC-001..SC-004; SC-004 is the documentation review sign-off)
- [ ] T018 Re-validate the review-gate checklist `specs/013-api-package-hygiene/checklists/api.md` items CHK001–CHK034 against the final change before PR

---

## Dependencies & Execution Order

### Phase Dependencies

- **Phase 1/2**: No tasks; start immediately
- **Phase 3 (US1)**: Doc rewrite of `api/api.go`
- **Phase 4 (US2)**: Same file as US1 — MUST follow US1 sequentially (same-file conflict)
- **Phase 5 (US3)**: Review-only; follows US2 (reviews the final diff)
- **Phase 6 (Polish)**: T013/T014 parallel pair depend on US2's new signature; T015–T018 depend on all stories

### User Story Dependencies

- **User Story 1 (P1)**: no dependencies — start first
- **User Story 2 (P2)**: depends on US1 only because both edit `api/api.go` (no semantic dependency)
- **User Story 3 (P3)**: depends on US1+US2 completing (verifies their combined diff)

### Parallel Opportunities

- T007 (test) is parallelizable within US2 preparation; T013/T014 are parallelizable (different files); otherwise this feature is inherently sequential due to single-file scope

---

## Parallel Example: User Story 2

```bash
# Written before implementation, in parallel with reading contracts:
Task: "Add TestNewRunner_NilConfig to api/api_test.go" (T007)
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete US1 (T001–T006)
2. **STOP and VALIDATE**: run the Scenario 1 grep + godoc review
3. US1 alone resolves the core REF-11 complaint (misleading docs)

### Incremental Delivery

1. US1 → validate docs hygiene (MVP)
2. US2 → validate nil guard under `-race`
3. US3 → governance review of the diff
4. Polish → README/agent-docs consistency, full gates, quickstart sign-off

---

## Notes

- All tests stdlib-only, table-driven, colocated in `api/`; no new dependencies
- Breaking `NewRunner` signature change is sanctioned by the spec's no-consumers assumption (plan.md Constitution Check, Principle VIII waiver)
- Stop-result surfacing is FEA-03 scope — do not "fix" the discarded results in Stop/StopAll
- Commit after each task or logical group; Conventional Commits required

---

## Phase 7: Convergence

- [X] T019 Review and remove or explicitly justify the stale `.worktrees/refactor-api-hygiene/` worktree: its `api/api.go` still carries the pre-change code (single-return `NewRunner` at line 182, no nil guard, pre-REF-11 doc comments) and diverges from the implemented main tree; it is gitignored and invisible to Go tooling, but can misdirect the pre-PR review (T018) and follow-up implement runs per plan: Scale/Scope (unrequested)
- [X] T020 Tighten the quickstart.md Scenario 1 verification command to scan doc-comment lines only (e.g. `grep -h "^[[:space:]]*//" api/api.go | grep "internal/\|config\.Load"` must print nothing): the current command also matches the alias imports and `config.Load`/`config.LoadRaw` delegation calls that the spec's alias assumption requires to stay, so its "must print nothing" expectation is unattainable as written per SC-001 (partial)

## Phase 8: Convergence

- [X] T021 Re-validate every item CHK001–CHK034 in `specs/013-api-package-hygiene/checklists/api.md` against the final implemented change (all 34 items are currently unchecked) and mark each with its verdict before opening the PR per T018/SC-003/SC-004 (partial)
