# Feature Specification: CLI Structural Refactor (REF-08, REF-09, REF-10)

**Feature Branch**: `012-cli-refactor-structure`

**Created**: 2026-12-31

**Status**: Draft

**Input**: User description: "Prepare the CLI for extension: replace the positional command-constructor parameters with a struct, consolidate error classification and the exit-code contract, and split the single main file into per-subcommand files with isolated flag registration. Behavior-preserving: the user-visible flag contract must not change in this phase. Scope: REF-08, REF-09, REF-10 in @.agents/to-do/REFACTORING.md."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Struct-based command construction (Priority: P1)

A developer (human or AI agent) adding or changing a field of the `add` command's
options works with a single named struct instead of an 11-argument positional
constructor. The `add` subcommand's flag values are collected into one spec object
and passed to the command constructor, so a new field touches the struct and one
helper instead of every call site, and misordering arguments is no longer possible.

**Why this priority**: This is the entry condition for the rest of the phase; the
struct is the foundation the file split (P3) and the future flag migration build on.

**Independent Test**: Build and run the `add` subcommand with its full set of flags;
all existing `add` behaviors and validation messages are unchanged, and the
constructor takes at most 2 parameters.

**Acceptance Scenarios**:

1. **Given** a config file, **When** the user runs `add` with all duration/env/shell
   options in their previous spellings, **Then** the command succeeds or fails with
   byte-identical messages to the current release.
2. **Given** invalid duration or env inputs, **When** the user runs `add`, **Then**
   the same validation errors and exit codes are produced as before.
3. **Given** the codebase, **When** a maintainer reviews the constructor call sites,
   **Then** no call site passes more than 2 positional parameters to the command
   constructor.

---

### User Story 2 - Single error-classification and exit-code contract (Priority: P2)

A maintainer can determine, from exactly one place in the CLI code, which error
kinds map to which exit codes. All error-to-exit-code decisions flow through one
classification function with a documented contract covering usage errors,
operational errors and interruption. No part of the CLI inspects error message text
to decide an exit code; classification depends only on error types/sentinels, so a
future flag-parsing library swap changes only where parse errors are wrapped, not
how they are classified.

**Why this priority**: Consolidating classification before the file split keeps the
split mechanical; it also unblocks the planned GNU-style flag phase.

**Independent Test**: Run the CLI's error scenarios (bad flags, missing config,
unknown command, interrupted run, operational failures) and compare exit codes to
the documented table; all are produced by one function.

**Acceptance Scenarios**:

1. **Given** any user error (unknown flag, bad value), **When** the CLI exits,
   **Then** the exit code is 2 and the decision was made by the single
   classification function.
2. **Given** an operational error (config load failure, launch failure),
   **When** the CLI exits, **Then** the exit code matches the documented operational
   contract and the same function classified it.
3. **Given** an interruption (Ctrl-C), **When** the CLI exits, **Then** the
   interruption exit code is produced by the same function.
4. **Given** the error-handling code, **When** a maintainer searches for string
   matching on error messages to pick exit codes, **Then** none is found.

---

### User Story 3 - One file per subcommand with isolated flag registration (Priority: P3)

A maintainer editing one subcommand opens one small file: the CLI's single large
entry file is split so that each subcommand (init, add, remove, stop, stop-all,
list, status, validate, version) lives in its own file, plus shared files for the
launch path, flag registration, table rendering, and wiring. Flag registration is
isolated in one shared place so the future flag-library migration touches one file
per subcommand plus the shared helper. The PID-store path is derived by one helper
used everywhere instead of being assembled in four places.

**Why this priority**: Pure structural work; it must come after the struct (P1) and
the taxonomy (P2) so the split moves already-consolidated code.

**Independent Test**: Run the full CLI test suite unchanged; every subcommand
behaves identically, and the entry file contains only wiring.

**Acceptance Scenarios**:

1. **Given** any of the ten subcommands, **When** the user runs it with previously
   valid arguments, **Then** output, output streams and exit codes are identical to
   the current release.
2. **Given** the CLI source tree, **When** a maintainer looks for a subcommand's
   implementation, **Then** it is entirely in its own file, and the wiring file
   contains only dispatch construction.
3. **Given** the four former sites that built the PID-store path, **When** the code
   is reviewed, **Then** all of them call the single shared helper.
4. **Given** a rendered command table with ragged rows, **When** the user runs
   `list`/`status`, **Then** column widths are computed without index panics.

---

### Edge Cases

- What happens when a flag is registered twice or a flag name collides during the
  split? Registration must remain single-ownership (one subcommand, one file) so
  collisions cannot occur; duplicate registration would be a build/test failure.
- What happens when an error passes through several layers before reaching the
  top-level handler? Wrapped errors must still classify to the same exit code as
  the underlying sentinel.
- What happens when the table renderer receives rows of differing column counts?
  Width computation must tolerate ragged rows without crashing.
- What happens when the struct is constructed with conflicting or partially set
  options? Validation semantics must match the previous positional-parameter
  behavior exactly.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The `add` subcommand MUST collect its flag values into a single named
  struct (command spec) passed to the command constructor; the constructor MUST take
  at most 2 parameters.
- **FR-002**: The struct MUST carry grouped helpers for duration and environment
  parsing so raw parsing does not leak into the constructor call sites.
- **FR-003**: The CLI MUST route every exit-code decision through one
  classification function (`classify(err) → exitCode`), covering usage,
  operational and interruption errors.
- **FR-004**: The classification contract and the catalogue of error sentinels MUST
  be documented in one place, and the user-facing exit-code table in the README
  MUST match the implementation.
- **FR-005**: Error classification MUST NOT depend on error message text; it MUST
  be based only on error types/sentinels, and MUST remain independent of any
  specific flag-parsing library.
- **FR-006**: Each existing subcommand (init, add, remove, stop, stop-all, list,
  status, validate, version) MUST live in its own source file, with shared
  `run`/wiring, flag registration, and table rendering in their own files; the
  entry file MUST contain only wiring.
- **FR-007**: Flag registration MUST be isolated so that each subcommand's flags are
  defined in exactly one file, enabling a future flag-library migration to touch one
  file per subcommand plus the shared helper.
- **FR-008**: PID-store path construction MUST happen in one shared helper used by
  all call sites.
- **FR-009**: Table rendering MUST tolerate rows with differing column counts
  without crashing.
- **FR-010**: The user-visible CLI contract (flag names, argument positions,
  output text, output streams, exit codes, dispatch of the ten subcommands) MUST be
  byte-identical to the current release; this phase MUST NOT change any flag or
  add GNU-style parsing.
- **FR-011**: The public Go API and internal packages MAY keep their current
  signatures in this phase; only the CLI package is restructured.

### Key Entities

- **CommandSpec**: The named struct aggregating the `add` subcommand's parsed flag
  values (name, command line, durations, environment, shell/detach options); owns
  small parsing/validation helpers.
- **Exit-code classification**: The single function mapping any CLI error to its
  process exit code, with a documented contract over usage / operational /
  interruption error kinds.
- **Error sentinels**: The exported and internal sentinel error values referenced by
  the classification function, catalogued in one doc comment.
- **Subcommand files**: One file per subcommand, each owning its flag registration
  and execution; a shared flags file and a wiring-only entry file.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: The full existing CLI test suite passes unchanged (no test rewritten
  to accommodate behavior differences), and `go test -race ./...` is green.
- **SC-002**: All lint and formatting checks (`make lint`, `make fmt-check`) pass,
  and Windows/macOS cross-builds compile.
- **SC-003**: Every CLI invocation scenario in the test matrix produces
  byte-identical stdout/stderr and identical exit codes compared to the release
  before this phase.
- **SC-004**: The command constructor's parameter count is at most 2, verified by
  inspection/lint (unparam/dogsled satisfied).
- **SC-005**: Exactly one function in the CLI determines exit codes, verified by
  code search showing no other exit-code decision points and no error-text
  sniffing.
- **SC-006**: Each subcommand's implementation and flag registration live in one
  dedicated file, and the wiring file imports/constructs subcommands without
  containing their logic (target ≤ ~400 lines per file).

## Assumptions

- BUGS.md work (including the typed `usageError`, BUG-18/19/20) is already merged;
  this phase only restructures what remains, per the task descriptions.
- No backward compatibility is required for internal signatures; the project has no
  external consumers, so call sites, tests and docs are updated in the same change
  without deprecated wrappers.
- The future GNU-style flag phase (FEA-20) is out of scope here; only the
  isolation that prepares for it is in scope.
- Existing testing, linting and formatting conventions (`.agents/*`,
  `.golangci.yml`) continue to apply unchanged.
- Dependencies are unchanged in this phase; no new libraries are introduced.
