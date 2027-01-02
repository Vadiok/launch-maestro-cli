# Feature Specification: CLI Structure Refactor (REF-08, REF-09, REF-10)

**Feature Branch**: `[012-cli-structure-refactor]`

**Created**: 2026-01-02

**Status**: Draft

**Input**: User description: "Prepare the CLI for extension: replace the positional command-constructor parameters with a struct, consolidate error classification and the exit-code contract, and split the single main file into per-subcommand files with isolated flag registration. Behavior-preserving: the user-visible flag contract must not change in this phase. Scope: REF-08, REF-09, REF-10 in .agents/to-do/REFACTORING.md."

## Clarifications

### Session 2027-01-02

- Q: Should the per-subcommand files and shared CLI helpers stay in the existing `cmd/launch-maestro-cli` package, or move into a new `internal/` package (e.g., `internal/cli`) with `cmd` reduced to a thin entry point? → A: Option B — new `internal/cli` package holds subcommand definitions, flag registration, shared helpers, and error classification; `cmd/launch-maestro-cli` keeps only the `main()` entry point and minimal wiring.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Contributors extend a subcommand without touching a monolith (Priority: P1)

A developer (human or AI agent) who needs to add or adjust a flag for one subcommand can open a single small file for that subcommand, see all of its flag registration in one isolated place, and make the change without reading or editing a ~950-line main file. The command's construction takes a single descriptive struct instead of eleven positional parameters, so adding a field cannot silently misorder arguments at existing call sites.

**Why this priority**: The monolithic file and the positional constructor are the two structural blockers for every future CLI change; removing them first makes all later work safer and smaller.

**Independent Test**: Can be fully verified by adding a hypothetical new field to the command-construction struct and confirming only the subcommand's own file and the struct definition change; all existing CLI tests pass unchanged.

**Acceptance Scenarios**:

1. **Given** the CLI source is split into one file per subcommand, **When** a contributor opens the file for any one subcommand, **Then** it contains that subcommand's wiring and nothing from the other subcommands.
2. **Given** a command is constructed from a spec struct, **When** a new field is added to the struct, **Then** no call site can silently bind values to the wrong field (positional misordering is structurally impossible).
3. **Given** the flag registration for a subcommand is isolated, **When** the future flag-library migration (FEA-20) begins, **Then** only one file per subcommand plus the shared flag helper need to change.

### User Story 2 - Operators get identical CLI behavior (Priority: P1)

An operator or script invoking the CLI after this refactor observes exactly the same commands, flags, defaults, help text, output streams, and exit codes as before. Nothing about the user-visible contract changes in this phase; only the internal structure of the CLI code improves.

**Why this priority**: This refactor is explicitly behavior-preserving; any observable change is a defect. Users must be able to upgrade without touching their scripts.

**Independent Test**: Run the full existing CLI test suite unchanged (same test files, same assertions, same expected exit codes) and confirm it passes without modification; README documentation requires no behavioral updates.

**Acceptance Scenarios**:

1. **Given** any existing subcommand invocation, **When** the user runs it against the refactored binary, **Then** flags, defaults, output text, streams, and exit codes are byte-identical to the previous version.
2. **Given** the documented exit-code table in the README, **When** each documented error condition is triggered, **Then** the same exit code as documented is produced.
3. **Given** the existing CLI test files, **When** the test suite runs, **Then** every test passes without any test being rewritten to accommodate the refactor.

### User Story 3 - Future work builds on one classification and layout contract (Priority: P2)

A future contributor implementing the GNU-style flag migration (FEA-20) or any new error type finds a single place that classifies every error into an exit code, with the usage/operational/interruption contract documented once, and a catalogue of all exported error sentinels. No error anywhere is classified by inspecting its message text.

**Why this priority**: Consolidated classification and documentation make the next feature phase a localized change; this value only materializes once stories 1–2 land, but it is the stated purpose of the refactor.

**Independent Test**: Verify by attempting to find any error-classification logic outside the single classification function, and any string-based error sniffing anywhere in the CLI; there must be none, and the exit-code table must match the implementation.

**Acceptance Scenarios**:

1. **Given** any error returned by configuration loading, launching, or signal handling, **When** the CLI decides the process exit code, **Then** that decision is made by one classification function.
2. **Given** the error taxonomy documentation, **When** a contributor reads it, **Then** it states in one place which error categories map to which exit codes and lists every exported sentinel error.
3. **Given** the classification is independent of the flag-parsing library in use, **When** the flag library is swapped later, **Then** only where parse errors are wrapped changes, not how they are classified.

### Edge Cases

- What happens when a subcommand shares helpers (path construction, table rendering) with others? Shared helpers live in dedicated shared files, so no subcommand file duplicates logic such as PID-store path construction (built today in four places).
- How does the refactor handle ragged rows in table rendering? The shared rendering helper must tolerate rows with differing column counts without panicking.
- What happens to the dispatch map and exit codes during the split? They must remain exactly as before — wiring stays in one place and remains unchanged.
- What happens if a test asserts on file layout or internal function signatures? The project has no external Go consumers, so internal signatures may change freely, but test assertions on user-visible behavior must pass unchanged.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The CLI MUST construct commands from a single descriptive struct (the existing flag-holding struct or a dedicated command-spec struct), with the command-building function accepting at most 2 parameters, and behavior MUST be identical to today.
- **FR-002**: Duration and environment parsing currently inlined at the construction site MUST be grouped as small helpers on that struct.
- **FR-003**: The CLI MUST classify every error to an exit code through exactly one classification function; no error MUST be classified by inspecting error message text anywhere.
- **FR-004**: The usage/operational/interruption exit-code contract MUST be documented in one place in the code, and the README exit-code table MUST match the implementation exactly.
- **FR-005**: All exported sentinel errors MUST be catalogued in one doc comment; internal sentinels MUST remain unexported.
- **FR-006**: Error classification MUST be independent of the flag-parsing library, so a future library swap changes only where parse errors are wrapped, not how they are classified.
- **FR-007**: The CLI source MUST be split so that `cmd/launch-maestro-cli` retains only the `main()` entry point and minimal wiring; subcommand definitions, flag registration, shared helpers, and error classification MUST move into a new `internal/cli` package, where each subcommand (init, add, remove, stop, stop-all, list, status, validate, version, run) lives in its own file.
- **FR-008**: Flag registration MUST be isolated in one shared place so that each subcommand's flags are registered next to its own definition in `internal/cli`; a future migration touches one file per subcommand plus the shared helper.
- **FR-009**: PID-store path construction MUST happen in exactly one helper used everywhere; the four current duplicated construction sites MUST be eliminated.
- **FR-010**: Table rendering MUST guard against ragged rows (rows with fewer columns than the header).
- **FR-011**: The dispatch map, user-visible flag contract, output streams, and exit codes MUST remain unchanged from the current version; all existing CLI tests MUST pass without modification.
- **FR-012**: The refactor MUST NOT introduce new runtime dependencies.

### Key Entities

- **Command spec (struct)**: The single value object carrying all fields needed to build a command (names, flags, durations, environment), replacing eleven positional parameters.
- **Error classification (function)**: The single decision point mapping any error to its process exit code, implementing the documented usage/operational/interruption contract.
- **Exit-code contract**: The documented mapping between error categories (usage errors, operational failures, interruption) and process exit codes.
- **PID-store path**: The derived location of the PID tracking file, computed by one shared helper from the configuration path.
- **Subcommand file**: One self-contained source file per CLI subcommand holding its wiring and flag registration.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: All existing CLI tests pass unchanged (no test file modified in behavior-affecting ways) and the full quality gates (`make test`, `make lint`, `make fmt-check`, race-detector test run) are green.
- **SC-002**: The CLI main file contains wiring only, and no single CLI source file exceeds roughly 400 lines.
- **SC-003**: Exactly one function performs error-to-exit-code classification, and exactly one helper constructs the PID-store path (verified by search finding no duplicates).
- **SC-004**: The command-building function accepts at most 2 parameters, and no call site can misorder command-construction arguments.
- **SC-005**: The documented exit-code table matches implementation behavior for every documented error condition, verified by tests exercising each exit code.
- **SC-006**: Cross-platform builds for all supported platforms compile without changes to build configuration.

## Assumptions

- Scope is strictly REF-08, REF-09, REF-10 from `.agents/to-do/REFACTORING.md`; other REFACTORING tasks (launcher, pidstore, config splits, dependency changes) are out of scope.
- The package split introduces a new `internal/cli` package (subcommands, flag registration, shared helpers, error classification); `cmd/launch-maestro-cli` keeps only the `main()` entry point and minimal wiring. This extends the constitution's package list (principle I) without changing any other package boundary.
- BUGS.md fixes (BUG-18/19/20, including the typed usage error) are already merged; this refactor consolidates what remains and does not re-fix bugs.
- No backward compatibility is required for internal Go signatures (no external consumers exist); call sites, tests and docs are updated in the same change without deprecated wrappers.
- The user-visible flag contract changes only in the later FEATURES phase (FEA-20); this phase must be behavior-preserving, so README needs no behavioral change beyond consistency of the exit-code table.
- Comments, errors, and documentation are English-only per project constitution; quality gates (`make fmt`, `make vet`, `make test`, `make lint`) apply to the change.
- Existing tests continue to serve as the behavioral oracle: they are the definition of "identical behavior" for this phase.
