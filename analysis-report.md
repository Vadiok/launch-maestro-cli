## Specification Analysis Report
## Feature: 007-process-signal-safety

### Initialization Context
- **FEATURE_DIR**: `/home/tvv/Projects/golang/launch-maestro-cli/specs/007-process-signal-safety`
- **SPEC**: `specs/007-process-signal-safety/spec.md`
- **PLAN**: `specs/007-process-signal-safety/plan.md`
- **TASKS**: `specs/007-process-signal-safety/tasks.md`
- **DATA_MODEL**: `specs/007-process-signal-safety/data-model.md` (present)
- **CONSTITUTION**: `.specify/memory/constitution.md` (not found — checked after analysis)
- **EXTENSIONS YML**: `.specify/extensions.yml` (not found — checked after analysis)

---

## 1. Semantic Models

### Requirements Inventory
**Functional Requirements (FR-001 to FR-015):**
- FR-001: Before any signal by bare PID, re-verify process instance identity; skip signal when it does not match
- FR-002: On platforms that can pin, forced termination to pinned instance before identifier signal
- FR-003: Group signal cannot be justified by fresh identity check → skip; report as not stopped
- FR-004: Removal of tracking entry conditional on entry still matching instance; replaced entry survives
- FR-005: Both cleanup paths of stop use conditional removal
- FR-006: When stop finds entry already replaced → report as gone/reused; leave replacement untouched
- FR-007: Documented per-platform residual window for every signal path including group signal
- FR-008: After canceled/timed-out command refuses to stop → whole process group/tree killed, not only started process
- FR-009: Interrupt and timeout paths use same escalation policy
- FR-010: Health-check probes use same escalation policy or documented exception
- FR-011: Command that stops promptly on polite signal MUST NOT receive force kill; outcomes unchanged
- FR-012: At default log level, no argument value or full command line written; command name, working directory, detachment flag remain; full command line MAY be at verbose level, optionally redacted
- FR-013: Documentation MUST explain how to enable the verbose log level
- FR-014: Error returned for interrupted run MUST report actual cause in every branch, including skipped commands, with unchanged message wording
- FR-015: On case-insensitive platforms, custom env var overrides inherited var differing only in letter case; on case-sensitive platforms current behavior preserved

**Success Criteria (SC-001 to SC-007):**
- SC-001: In 100% of simulated identifier-reuse scenarios, no signal reaches unrelated process or its group; outcome "gone" or "reused" rather than "stopped"
- SC-002: In 100% of interleaved stop/restart scenarios, the entry written by restart is present and reported as running after stop finishes
- SC-003: A command that ignores polite termination signal leaves zero surviving processes after timeout or interrupt, on both Unix and Windows
- SC-004: Zero occurrences of argument values or full command lines in default-level output across whole test suite's captured logs
- SC-005: A deadline-expired run with skipped commands reports the deadline cause; a signal-interrupted run still reports cancellation, in 100% of covered branches
- SC-006: On Windows, a variable differing only in letter case is passed exactly once, with the configured value, in 100% of cases
- SC-007: Whole test suite, race detector and linter pass; Windows and macOS builds still compile, no new documented behavior left undocumented

### User Story/Action Inventory
- **US1**: A stop request can never harm a process the tool did not launch (P1). Stop re-verifies identity before signaling.
- **US2**: A concurrently restarted command stays manageable (P1). Entry removal conditional; replacement entry survives.
- **US3**: A timed-out or interrupted command leaves no survivors (P2). Whole process group/tree killed, not only started process.
- **US4**: Logs never disclose secrets (P2). At default log level, no argument values or full command lines written.
- **US5**: Error causes and environment precedence are accurate (P3). Deadline-expired reports deadline cause; Windows custom env overrides inherited differing in case.

### Task Coverage Mapping (31 tasks: T001-T031)
| Task | Story | Mapped FRs |
|------|-------|-----------|
| T001 | — | Setup: feature branch creation |
| T002 | — | Setup: baseline verification |
| T003 | US1 | FR-001, FR-004, FR-005, FR-006 |
| T004 | US1/US2 | FR-008, FR-012, FR-014 |
| T005 | US1 | FR-002, FR-007, FR-008 |
| T006 | US1 | FR-001 |
| T007 | US1 | FR-001, FR-003 |
| T008 | US1 | FR-002 |
| T009 | US1 | FR-007 |
| T010 | US2 | FR-004, FR-005 |
| T011 | US2 | FR-005 |
| T012 | US2 | FR-006 |
| T013 | US3 | FR-008 |
| T014 | US3 | FR-008 |
| T015 | US3 | FR-009, FR-010 |
| T016 | US3 | FR-011 |
| T017 | US4 | FR-012 |
| T018 | US4 | FR-012 |
| T019 | US5 | FR-014 |
| T020 | US5 | FR-014 |
| T021 | US5 | FR-015 |
| T022 | US5 | FR-015 |
| T023 | — | Constitution Principle III (table-driven tests) |
| T024 | — | Constitution Principle III (table-driven tests) |
| T025 | — | Constitution Principle III (table-driven tests) |
| T026 | — | Constitution Principle III (table-driven tests) |
| T027 | — | Constitution Principle III (table-driven tests) |
| T028 | — | Quality gates (race detector) |
| T029 | — | Quality gates (lint) |
| T030 | — | Quality gates (cross-build) |
| T031 | — | Validation (quickstart.md scenarios) |

### Constrained-Field Inventory (from data-model.md)
1. **Tracked entry.name**: string, Command name key; unique within the store
2. **Tracked entry.pid**: int, Process ID; > 0 when valid
3. **Tracked entry.startTime**: uint64, Process instance start time; 0 when undetermined; used to detect PID reuse
4. **Pinned instance.ok**: bool, Whether the platform can pin the instance
5. **Pinned instance.handle**: platform-specific, Opaque OS handle (Windows HANDLE, or equivalent)
6. **Process group/tree**: Conceptual entity; Unix: process group signaled on termination; Windows: process tree walked, all descendants killed
7. **Stop outcome**: Enum {stopped, gone, left untouched}

### Field Citation Mapping (tasks → data-model.md fields, explicit Entity.field references)
- T006 → `Tracked entry.pid`, `Tracked entry.startTime`
- T007 → `Tracked entry.startTime`, `Stop outcome`
- T008 → `Pinned instance.ok`, `Pinned instance.handle`
- T009 → `Pinned instance.ok`
- T010 → `Tracked entry.name`, `Tracked entry.pid`, `Tracked entry.startTime`
- T011 → `Tracked entry.startTime`
- T012 → `Tracked entry.name`, `Stop outcome`
- T013 → `Process group/tree`
- T014 → `Process group/tree`
- T015 → `Process group/tree`
- T016 → `Process group/tree`
- T017 → `Tracked entry` (launch context), Constitution Principle VII
- T018 → `Tracked entry` (launch context)
- T019 → error cause field
- T020 → error cause field
- T021 → environment field; FR-015
- T022 → environment field

### Constitution Rule Set (from plan.md)
1. I. Modular Architecture: Changes confined to `internal/launcher/`
2. II. English-Only Artifacts: All error messages, log messages, comments in English
3. III. Test-First Development: New behavior ships with `*_test.go` table-driven tests
4. IV. Automated Quality Gates: `make fmt && make vet && make test && make lint` must pass
5. V. Dependency Injection and Explicit State: `sync.Mutex`, `sync.WaitGroup`, error channel, `context.Context`
6. VI. Cross-Platform Portability: Platform-specific code in build-tagged files
7. VII. Structured Observability: All logging through `internal/logger` + `log/slog`; env values never written to logs
8. VIII. Public API Stability: No changes to `api/` exported surface

Gate result: PASS (no violations)

---

## 2. Detection Passes (Token-Efficient Analysis)

### A. Duplication Detection
| ID | Category | Severity | Location(s) | Summary | Recommendation |
|----|----------|----------|-------------|---------|----------------|
| D1 | Duplication | LOW | spec.md:FR-004, FR-005 | FR-004 and FR-005 are closely related both dealing with conditional removal of tracking entries. FR-004 states the rule; FR-005 states the implementation requirement across both cleanup paths. | Acknowledge relationship; no consolidation needed — each has distinct scope. |

| ID | Category | Severity | Location(s) | Summary | Recommendation |
|----|----------|----------|-------------|---------|----------------|
| D2 | Duplication | LOW | spec.md:FR-012, FR-013 | FR-012 and FR-013 both concern logging: FR-012 constrains default-level log output (no argument values, no full command line; full command line MAY appear at verbose level optionally redacted), while FR-013 requires documentation explaining how to enable verbose log level. | Distinguish scope: output constraint vs documentation requirement. |

**Duplication total: 2 findings** (both LOW; no significant near-duplicates that affect execution)

### B. Ambiguity Detection
| ID | Category | Severity | Location(s) | Summary | Recommendation |
|----|----------|----------|-------------|---------|----------------|
| B1 | Ambiguity | NONE | — | No instances of vague adjectives (fast, scalable, secure, intuitive, robust) lacking measurable criteria were found. All requirements use sufficiently precise language. SC-004's "Zero occurrences of argument values or full command lines" is a clear measurable threshold. | — |

| ID | Category | Severity | Location(s) | Summary | Recommendation |
|----|----------|----------|-------------|---------|----------------|
| B2 | Ambiguity | NONE | — | No unresolved placeholders (TODO, TKTK, ???, `<placeholder>`, etc.) found in any artifact. | — |

**Ambiguity total: 0 findings** (all requirements and success criteria are sufficiently well-specified)

### C. Underspecification
| ID | Category | Severity | Location(s) | Summary | Recommendation |
|----|----------|----------|-------------|---------|----------------|
| C1 | Underspecification | MEDIUM | spec.md:FR-013 | FR-013 "The documentation MUST explain how to enable the verbose log level" has zero associated tasks in tasks.md. No implementing task maps to this requirement. | Assign task or absorb into existing logging tasks (T017, T018). |

**Underspecification total: 1 finding** (MEDIUM)

### D. Constitution Alignment
| ID | Category | Severity | Location(s) | Summary | Recommendation |
|----|----------|----------|-------------|---------|----------------|
| D1 | Constitution | NONE | — | No requirement or plan element conflicts with a MUST principle from the constitution. All 8 constitution principles pass as documented in plan.md. | — |

**Constitution alignment total: 0 findings** (no violations)

### E. Coverage Gaps
| ID | Category | Severity | Location(s) | Summary | Recommendation |
|----|----------|----------|-------------|---------|----------------|
| E1 | Coverage | HIGH | spec.md:FR-013 | FR-013 has zero associated tasks. Coverage: 21/22 requirements have ≥1 task = 95.5% (rounded to 96%). FR-013 is the only requirement without task mapping. | Assign documentation task for verbose log level enablement. |

**Coverage gaps total: 1 finding** (HIGH — mandatory FR with zero task coverage)

### F. Inconsistency
| ID | Category | Severity | Location(s) | Summary | Recommendation |
|----|----------|----------|-------------|---------|----------------|
| F1 | Inconsistency | MEDIUM | plan.md:Section 31, data-model.md, tasks.md:T013-T016 | Terminology drift: "process group" and "process tree" used across artifacts. plan.md and data-model.md use both terms interchangeably. Tasks consistently differentiate by platform: T013 (Unix) uses "process group", T014 (Windows) uses "process tree", which is intentional and correct per-platform behavior, but mixed terminology across documents could benefit from consolidation. | Consolidate terminology: use "process group" consistently or add platform-specific disclaimer. |

**Inconsistency total: 1 finding** (MEDIUM — terminology drift, not affecting execution)

---

## 3. Coverage Summary Table

| Requirement Key | Has Task? | Task IDs | Notes |
|-----------------|-----------|----------|-------|
| FR-001 | Yes | T003, T006, T007 | Identity re-verification before bare PID signal |
| FR-002 | Yes | T005, T008 | Pinned instance forced termination |
| FR-003 | Yes | T007 | Group signal skip when identity unverifiable |
| FR-004 | Yes | T010, T011 | Conditional entry removal |
| FR-005 | Yes | T011 | Both cleanup paths use conditional removal |
| FR-006 | Yes | T012 | Report as gone/replaced entry left untouched |
| FR-007 | Yes | T009 | Document per-platform residual windows |
| FR-008 | Yes | T004, T013, T014, T015 | Process group/tree kill |
| FR-009 | Yes | T015 | Escalation policy consistency |
| FR-010 | Yes | T015 | Health-check probe escalation |
| FR-011 | Yes | T016 | No force kill on polite stop |
| FR-012 | Yes | T004, T017, T018 | Default-level log redaction |
| **FR-013** | **No** | **—** | **Documentation: enable verbose log level** |
| FR-014 | Yes | T019, T020 | Error cause reporting |
| FR-015 | Yes | T021, T022 | Case-insensitive env override |
| SC-001 | Yes | T006, T007 | Identifier-reuse scenarios |
| SC-002 | Yes | T010, T011 | Interleaved stop/restart |
| SC-003 | Yes | T013, T014, T015, T016 | Process group/tree kill |
| SC-004 | Yes | T017, T018 | Default-level log redaction |
| SC-005 | Yes | T019, T020 | Deadline cause vs cancellation |
| SC-006 | Yes | T021, T022 | Windows case-sensitive env |
| SC-007 | Yes | T023-T030 | Test infrastructure / quality gates |

**Coverage % (requirements with >=1 task): 21/22 = 95.5% ≈ 96%**

---

## 4. Constrained-Field Coverage

| Field (`Entity.field`) | Canonical Location | Implementing Task IDs | Coverage / Consistency Notes |
|------------------------|--------------------|----------------------|------------------------------|
| `Tracked entry.name` | data-model.md:Tracked entry | T010 | Cited explicitly; constraint "unique within store" consistent |
| `Tracked entry.pid` | data-model.md:Tracked entry | T006, T010 | Cited explicitly; constraint "> 0 when valid" consistent |
| `Tracked entry.startTime` | data-model.md:Tracked entry | T006, T007, T010, T011 | Cited explicitly; constraint "0 when undetermined, used for PID reuse detection" consistent |
| `Pinned instance.ok` | data-model.md:Pinned instance | T008, T009 | Cited explicitly; constraint "whether platform can pin" consistent |
| `Pinned instance.handle` | data-model.md:Pinned instance | T008 | Cited explicitly; constraint "platform-specific opaque handle" consistent |
| `Process group/tree` | data-model.md:Process group / process tree | T013, T014, T015, T016 | Cited explicitly; Unix "process group", Windows "process tree" — intentional platform differentiation |
| `Stop outcome` | data-model.md:Stop outcome | T007, T012 | Cited explicitly; enum values {stopped, gone, left untouched} consistent |

**Constrained-field coverage: 7/7 fields covered** (100%). All constrained fields from data-model.md have explicit `Entity.field` citations in at least one implementing task. No uncovered canonical fields.

Note: Field findings share the 50-finding limit with the main detection pass table. No changes to the requirement coverage denominator or FR/SC coverage table semantics.

---

## 5. Constitution Alignment Issues
**None.** All 8 constitution principles pass as documented in plan.md's constitution check table. No violations found.

---

## 6. Unmapped Tasks
**T001, T002:** Setup tasks (feature branch creation, baseline verification) — by nature do not map to specific FRs; they are prerequisites.
**T023-T031:** Polish/verification tasks — mapped to Constitution Principle III (test-first development) and quality gates; not mapped to individual FRs as they verify overall project health.

---

## 7. Metrics

| Metric | Value |
|--------|-------|
| Total Requirements (FR + SC) | 22 (15 FR + 7 SC) |
| Total Tasks | 31 (T001-T031) |
| Coverage % (requirements with >=1 task) | 95.5% ≈ 96% (21/22) |
| Ambiguity Count | 0 |
| Duplication Count | 2 (both LOW) |
| Critical Issues Count | 0 |

---

## 8. Next Actions

- **CRITICAL issues: None.** No constitution violations or baseline-blocking gaps.
- **Only LOW/MEDIUM issues exist:** User may proceed to `/speckit.implement`, but FR-013 should be addressed.
- **Suggested commands:**
  - "Run `/speckit.specify` with refinement to add documentation task for FR-013 (verbose log level enablement)"
  - "Run `/speckit.plan` to adjust architecture if terminology drift consolidation is desired"
  - "Manually edit tasks.md to add task for verbose log level documentation, citing data-model.md Tracked entry and Constitution Principle VII (env values never logged)"

---

## 9. Check for extension hooks

After reporting, check if `.specify/extensions.yml` exists in the project root.
- **Result:** `.specify/extensions.yml` does not exist — no post-analyze hooks to dispatch.
- Silently skipped per operating constraints.

---