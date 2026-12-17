# Feature Specification: Fix PID Store Null-File Panic

**Feature Branch**: `001-fix-pid-null-panic`

**Created**: 2026-12-14

**Status**: Draft

**Input**: User description: "study @.agents/to-do/BUGS.md & fix BUG-1."

## Clarifications

### Session 2026-12-15

- Q: When should a tracking file that contains only `null` be rewritten so that it no longer contains `null`? → A: On the next store write, not when the file is read.
- Q: When the operator stops a command that is not tracked, should the tool fail or report it? → A: Report it as a warning and end successfully — for every untracked command, regardless of the state of the tracking file.
- Q: When the operator stops all commands and nothing is tracked, what should the tool report? → A: A distinct report that there is nothing to stop.
- Q: Should entries whose value is `null` inside an otherwise valid tracking file also be repaired? → A: Yes — the affected entries are dropped and a warning is emitted.
- Q: Which output channel carries the new operator messages? → A: The tool's structured log output on standard error.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Launch survives an unusable tracking file (Priority: P1)

An operator runs the tool while the process-tracking file contains the JSON value
`null` — a state that can be produced by an interrupted write, a manual edit, or
a copy of an empty store. Today the tool terminates with an unrecoverable
runtime failure while recording the first detached process. The operator
expects the run to complete normally: the configured commands start, the
tracking file is left in a usable state, and the failure to read the previous
tracking data is reported as a warning.

**Why this priority**: The defect makes the tool unusable in a state it can
easily reach, and it destroys the run right after processes have been spawned,
which is the worst moment to fail because it can leave untracked background
processes behind.

**Independent Test**: Place a tracking file containing `null`, run the tool with
a configuration that launches one command, and verify that the run finishes
normally, the process is recorded, and a warning is emitted.

**Acceptance Scenarios**:

1. **Given** a tracking file containing only `null`, **When** the operator
   starts the tool with a configuration that launches commands, **Then** the run
   completes without an unrecoverable failure and the configured commands are
   started.
2. **Given** a tracking file containing only `null`, **When** the tool records
   the first detached process, **Then** the process is tracked and can be
   stopped later by name.
3. **Given** a tracking file containing only `null`, **When** the run finishes,
   **Then** the tracking file contains a valid, non-empty set of tracked
   processes rather than `null`.
4. **Given** a tracking file containing only `null`, **When** the run finishes,
   **Then** the operator-visible output contains a warning that names the
   tracking file and states that previous tracking data was not usable.

---

### User Story 2 - Broken files fail explicitly, untracked stops only warn (Priority: P2)

An operator whose tracking file contains genuinely broken content (not valid
JSON, or a JSON value of the wrong shape) expects a clear, explicit error that
names the file and the reason, instead of a silent reset. The tool must keep
that behavior unchanged while fixing the `null` case.

An operator who stops a command that the tool is not tracking — because the
tracking file was unusable, empty, or missing — expects to be told that the
command is not tracked, and expects the invocation to end successfully rather
than to fail. When the operator stops all commands and nothing is tracked, the
tool reports that there is nothing to stop instead of claiming that all
commands stopped.

**Why this priority**: Fixing a crash by silently accepting everything would
hide real data corruption and could orphan running processes, so the explicit
error path for genuinely broken files must survive the fix. Reporting an
untracked command instead of failing keeps a routine situation from presenting
as a failure of the operator's request.

**Independent Test**: Point the tool at a tracking file containing invalid JSON
and at one containing a JSON array, and verify that both are rejected with an
error naming the file and the underlying reason. Stop a command that is not
tracked and verify that a warning is emitted and the invocation ends
successfully; stop all commands with an empty tracking file and verify that the
tool reports that there is nothing to stop.

**Acceptance Scenarios**:

1. **Given** a tracking file containing text that is not valid JSON, **When** the
   tool loads the tracking data, **Then** the run fails with an error that names
   the file and the reason, and no command is started.
2. **Given** a tracking file containing a JSON array, **When** the tool loads
   the tracking data, **Then** the run fails with an error that names the file
   and the reason, and no command is started.
3. **Given** a tracking file that does not exist, **When** the tool loads the
   tracking data, **Then** the run proceeds normally with no tracked processes.
4. **Given** a command that is not tracked, **When** the operator stops it,
   **Then** the tool reports that the command is not tracked as a warning and
   the invocation ends successfully.
5. **Given** no tracked processes, **When** the operator stops all commands,
   **Then** the tool reports that there is nothing to stop and does not report
   that all commands stopped.
6. **Given** a command that is not tracked, **When** the operator stops it,
   **Then** the tracking file on disk is left unchanged.

---

### User Story 3 - Older and empty tracking files keep working (Priority: P3)

An operator upgrading from an earlier release has a tracking file in the older
format, or has an empty file. Both must keep loading without error, and the
older format must keep producing the same tracked processes as before.

**Why this priority**: These paths are already covered by the current behavior
and the regression test suite, but a fix in this area must not silently break
the users who still have old files.

**Independent Test**: Load a tracking file in the older format and an empty
tracking file, and verify that the older format yields the expected tracked
processes and the empty file yields no tracked processes and no error.

**Acceptance Scenarios**:

1. **Given** a tracking file in the older format, **When** the tool loads the
   tracking data, **Then** the tracked processes are recovered exactly as
   before and the run continues normally.
2. **Given** a tracking file that is empty, **When** the tool loads the
   tracking data, **Then** the run continues normally with no tracked processes
   and no error.

---

### Edge Cases

- The tracking file contains `null` with surrounding whitespace or a trailing
  newline — treated the same as exactly `null`.
- The tracking file contains `null` and the operator asks to stop a command:
  the tool reports that the command is not tracked as a warning, ends
  successfully, and leaves the tracking file unchanged.
- The tracking file contains `null` and the operator asks to stop all commands:
  the tool reports that there is nothing to stop and does not report that all
  commands stopped.
- A tracking file is otherwise valid but one of its entries has the value
  `null`: that entry is dropped, the remaining entries are kept, and the
  operator is warned that the tracking file was not fully usable.
- The tracking file contains `null` and is read-only or in a directory the tool
  cannot write to: the run still completes, and the failure to persist the
  tracking data is reported as a warning.
- The tracking file contains `null` and a command is recorded more than once:
  every recording succeeds and the tracking file ends up valid.
- The tracking file contains `null` while another command is already tracked in
  memory: the previously tracked command keeps its entry.
- The tracking file contains `null` and the operator only reads the store (for
  example with a status query): the file on disk is left unchanged and stays
  unusable until the tool next writes the store.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The tool MUST NOT terminate with an unrecoverable runtime failure
  when the process-tracking file contains the JSON value `null`.
- **FR-002**: The tool MUST treat a tracking file containing `null` as an empty
  set of tracked processes and MUST NOT refuse to start the configured commands
  because of it.
- **FR-003**: The tool MUST report the unusable tracking file to the operator as
  a warning through its structured log output on standard error, naming the
  file and stating that the previous tracking data could not be used.
- **FR-004**: After the tool records a process, the tracking file MUST contain a
  valid, non-empty set of tracked processes and MUST NOT contain `null`. The
  repair happens when the store is next written, by recording or removing a
  tracked process, and not when the file is read.
- **FR-005**: Every operation on the tracking store — loading, recording,
  reading, removing, and stopping — MUST complete without an unrecoverable
  failure when the tracking file contained `null`.
- **FR-006**: The tool MUST keep failing with an explicit error that names the
  file and the reason when the tracking file contains content that is not valid
  JSON or is a JSON value of an unsupported shape.
- **FR-007**: The tool MUST keep treating a missing or empty tracking file as
  an empty set of tracked processes without an error.
- **FR-008**: The tool MUST keep supporting the older tracking format and MUST
  recover the same tracked processes from it as before.
- **FR-009**: The tool MUST NOT lose tracked processes that are already known
  when it encounters an unusable tracking file.
- **FR-010**: The fix MUST be covered by an automated regression test that
  reproduces the `null` tracking file and verifies that recording a process
  afterwards succeeds and leaves the tracking file usable.
- **FR-011**: The fix MUST NOT introduce a new runtime dependency.
- **FR-012**: The fix MUST NOT change the public API of the library, the command
  line flags, or the YAML configuration schema.
- **FR-013**: The tool MUST NOT modify the tracking file while only reading it.
  An unusable tracking file is repaired when the store is next written, and
  until then it stays on disk unchanged.
- **FR-014**: When the operator stops a command that is not tracked, the tool
  MUST report that the command is not tracked as a warning through its
  structured log output on standard error and MUST end the invocation
  successfully, regardless of the state of the tracking file.
- **FR-015**: When the operator stops all commands and no process is tracked,
  the tool MUST report that there is nothing to stop and MUST NOT report that
  all commands stopped.
- **FR-016**: When the tracking file contains an entry whose value is `null`,
  the tool MUST drop that entry, MUST keep the remaining entries, and MUST
  report the file as not fully usable through its structured log output on
  standard error.

### Key Entities

- **Process tracking file**: the file the tool uses to remember which detached
  processes belong to it, so they can be stopped after the tool has exited. It
  is keyed by command name.
- **Tracked process entry**: the record for a single command — the identity of
  the running process and, when it is known, the process start time that
  distinguishes the tracked process from an unrelated process that happens to
  reuse the same process id.
- **Unusable tracking file warning**: the operator-visible message emitted
  through the tool's structured log output on standard error when the tracking
  file exists but cannot be interpreted, or when it contains entries with a
  `null` value. It states which file was affected and that the previous
  tracking data was not usable.
- **Unusable tracking entry**: a tracked-process entry whose value is `null`. It
  carries no process identity, so it is dropped when the file is loaded, and
  the file is repaired at the next write.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: In 100 consecutive runs with a tracking file containing `null`,
  zero runs terminate abnormally; every run either starts the configured
  commands or reports a normal, documented error.
- **SC-002**: After every run that records at least one process, the tracking
  file can be read back as a valid, non-empty set of tracked processes in 100%
  of cases.
- **SC-003**: In 100% of runs that encounter an unusable tracking file, the
  operator-visible output contains a warning in the structured log output on
  standard error that names that file.
- **SC-004**: The previously tracked processes of a run are still stoppable by
  name in 100% of runs that encounter an unusable tracking file.
- **SC-005**: Every tracking-file behavior that works today keeps working: zero
  of the existing automated verification checks regress, and the new check for
  the `null` tracking file fails before the fix and passes after it.
- **SC-006**: The operator can recover from the unusable tracking file without
  manual file editing in 100% of cases — the tool keeps working after the
  warning appears, and the file becomes valid on the next write without any
  intervention.
- **SC-007**: The tracking file is not modified by reading alone: in 100% of
  invocations that only read the store, the file on disk is unchanged.
- **SC-008**: Every invocation that stops a command that is not tracked reports
  it as a warning and ends with a successful exit status in 100% of cases.
- **SC-009**: Every invocation that stops all commands with nothing tracked
  reports that there is nothing to stop and never reports that all commands
  stopped, in 100% of cases.
- **SC-010**: A tracking file with an entry whose value is `null` is repaired in
  100% of cases: the affected entry is dropped, the remaining entries are
  kept, and a warning names the file.

## Assumptions

- A tracking file containing `null` is interpreted as "no tracked processes",
  equivalent to an empty file, rather than as a corrupt file that must block
  the launch. This is the recommended behavior in the bug tracker, and it is
  consistent with the existing handling of missing and empty files. The
  alternative — refusing to start — was rejected because it would block a
  recoverable start and because `null` carries no data that could be lost.
- The warning about the unusable tracking file, the report that a command is
  not tracked, and the report that there is nothing to stop are emitted through
  the existing structured logging output on standard error, so they reach
  operators who read the tool's output; no new output channel is introduced.
- The failure to persist tracking data is reported as a warning rather than
  aborting the run, matching the current behavior for write failures. The same
  applies to the repair of an unusable tracking file: a failure to write it
  back is a warning, not a failure.
- The tool's existing behavior for genuinely broken tracking files — an
  explicit error naming the file and the reason — is the intended contract and
  is preserved.
- The defect is fixed in the process-tracking store, which is the single place
  where the unusable file is read.
- Reading the tracking store never modifies the file. The unusable file is
  repaired only when the store is written, so a read-only command such as a
  status query leaves the file untouched.
- Stopping a command that is not tracked is a routine situation, not an
  operator error. The tool reports it and ends successfully, which is a
  deliberate change to the exit status of that invocation; it applies to every
  untracked command, not only to those found in an unusable file.
- The exit status and operator-visible messages of the `stop` and `stop-all`
  commands change as recorded in the Clarifications section. The set of
  commands, the flags, the configuration schema, and the public API of the
  library are unchanged.

## Out of Scope

- The other reported defects in the bug tracker (BUG-2 through BUG-10) and the
  hardening recommendations listed alongside them.
- Changes to the process-tracking file format or to the tracking file path.
- Changes to the public API of the library, to the set of commands or flags of
  the command line interface, or to the YAML configuration schema. The exit
  status and operator-visible messages of the `stop` and `stop-all` commands
  change as recorded in the Clarifications section; nothing else about the
  command line interface changes.
- Changes to the behavior of stopping commands that are tracked, and to the
  order in which tracked commands are stopped.
