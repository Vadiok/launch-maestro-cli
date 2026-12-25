# Feature Specification: Process-signal and launcher-runtime safety

**Feature Branch**: `007-process-signal-safety`

**Created**: 2026-12-24

**Status**: Draft

**Input**: User description: "analyze @.agents/to-do/BUGS.md & implement "A" & "B" in "Recommended tracks" if bugs are real. Information in this file could contain wrong information, so check out that such bugs are real before any action."

## Scope note

This feature covers **track A (`fix/pidstore-safety`: BUG-01, BUG-02)** and
**track B (`fix/launcher-runtime`: BUG-06, BUG-03, BUG-07, BUG-09)** of
`.agents/to-do/BUGS.md`. Tracks C–F are out of scope.

Every claim in the source document was re-checked against the code before the
specification was written. All six defects were confirmed as real; no claim in
the report was rejected. The verification findings are recorded in
`Assumptions`.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - A stop request can never harm a process the tool did not launch (Priority: P1)

An operator stops a tracked command, or `stop-all` runs over a tracking file.
Between the moment the tool reads the tracking file and the moment it sends an
escalation signal, the tracked process exits and the operating system hands its
numeric identifier to an unrelated process — a database, an editor, another
user's job. Today the escalation signal is addressed by the bare identifier, so
the unrelated process or its whole process group can be killed.

**Why this priority**: This is the only defect in scope that can destroy
unrelated user work. Every other item in scope is wrong behaviour or
information leakage; this one is data loss.

**Independent Test**: With the tracking file holding a process that exits
during the grace period and a replacement process that takes over its
identifier, run a stop for that command and assert that no signal reaches the
replacement process or its process group, and that the command is reported as
gone or reused rather than stopped.

**Acceptance Scenarios**:

1. **Given** a tracked process that exits right after the termination signal
   and whose identifier is reused before the grace period ends, **When** the
   operator stops that command, **Then** the replacement process and its
   process group receive no signal and the operator is told the tracked
   process is gone.
2. **Given** a tracked process on a platform that can pin a process instance,
   **When** the grace period expires, **Then** the forced kill is delivered to
   the pinned instance before any signal addressed by identifier is sent.
3. **Given** an entry whose identity can no longer be confirmed at the moment
   the process group would be signaled, **When** the stop runs, **Then** the
   group signal is skipped and the outcome is reported honestly instead of
   claiming success.
4. **Given** any platform, **When** the operator reads the documented identity
   guarantees, **Then** the documented residual window matches what the tool
   actually does, including the group-signal path.

---

### User Story 2 - A concurrently restarted command stays manageable (Priority: P1)

An operator restarts a configuration while a stop of the previous instance is
still finishing. Today the stop deletes the tracking entry by name without
checking what it is deleting, so the freshly written entry of the new instance
can be removed. The new process keeps running but the tool no longer knows
about it, so it cannot be listed, stopped or reported again.

**Why this priority**: The result is an orphaned, unmanageable process — the
same class of harm as User Story 1 and equally user-visible.

**Independent Test**: Interleave a stop of an old entry with the recording of a
new entry under the same name and assert that the new entry survives and is
still reported as running.

**Acceptance Scenarios**:

1. **Given** an old tracked entry that is being stopped, **When** another
   invocation records a new process under the same command name during the
   stop, **Then** the new entry remains in the tracking file and is reported as
   running.
2. **Given** a stop that finds the tracked process gone or its identifier
   reused, **When** the entry is cleaned up, **Then** an entry that was already
   replaced under the same name is left untouched and the command is reported
   as gone or reused.
3. **Given** a stop that completes normally, **When** the entry is removed,
   **Then** only the entry that matches the instance the stop acted on is
   removed.

---

### User Story 3 - A timed-out or interrupted command leaves no survivors (Priority: P2)

A non-detached command has a timeout, or the operator interrupts the tool. The
command is asked to stop politely; when it refuses, only the process the tool
started is killed, while the children it spawned — the real workload — keep
running. The same configuration stopped through `stop` does not have this
problem, so the two paths disagree.

**Why this priority**: Wrong behaviour under realistic conditions (a wrapper
script that ignores the polite signal), but the operator can still clean up
manually, so it ranks below the two orphan/harm defects.

**Independent Test**: Run a command that spawns a child which ignores the
polite termination signal, let its timeout expire, and assert that no process
of the command is alive afterwards. Repeat with an interrupt of the tool.

**Acceptance Scenarios**:

1. **Given** a command whose children ignore the polite termination signal,
   **When** its timeout expires and the grace period passes, **Then** the whole
   process group (or process tree) is killed and nothing survives.
2. **Given** the same command, **When** the operator interrupts the tool,
   **Then** the same escalation applies.
3. **Given** the health-check probes, **When** the probe policy is decided,
   **Then** either the same escalation applies or the single-process assumption
   is stated in the documentation.
4. **Given** a command that stops promptly on the polite signal, **When** it is
   canceled, **Then** no force kill is sent and the existing behaviour and
   messages are unchanged.

---

### User Story 4 - Logs never disclose secrets (Priority: P2)

An operator passes a token to a command as an argument, typically referencing
an environment variable. The tool writes the expanded argument list and the
full command line at the default log level, so the secret is stored in terminal
scrollback, log files and CI output.

**Why this priority**: A security and privacy defect with lasting exposure, but
it does not destroy work.

**Independent Test**: Launch a command whose arguments include a value that is
not secret-looking but recognizable, capture the default-level log output, and
assert that the value does not appear.

**Acceptance Scenarios**:

1. **Given** a command with arguments derived from environment variables,
   **When** it is launched at the default log level, **Then** no argument value
   and no full command line appears in the output.
2. **Given** the same command, **When** verbose logging is enabled, **Then** the
   full command line is available for diagnosis (optionally redacted).
3. **Given** the documented logging controls, **When** the operator looks for
   them, **Then** the documentation explains how to enable the verbose output.

---

### User Story 5 - Error causes and environment precedence are accurate (Priority: P3)

Library consumers and scripts inspect the error returned for an interrupted
run. When commands were skipped, the reported cause is always "canceled", even
for a run that ended because its deadline expired. Separately, on Windows an
inherited variable and a custom variable that differ only in letter case both
reach the child, so the effective value is unpredictable.

**Why this priority**: Wrong diagnostics and an unpredictable environment are
annoying but do not lose work; both are small, self-contained corrections.

**Independent Test**: Interrupt a run through an expired deadline and assert
that the reported cause matches the deadline; set `Path` in the inherited
environment and `PATH` in the configuration on Windows and assert that the
custom value is the only one the child sees.

**Acceptance Scenarios**:

1. **Given** a run that ends because its deadline expired, **When** commands
   were skipped, **Then** the returned error reports a deadline, not a
   cancellation, and the message wording is unchanged.
2. **Given** a run interrupted by a signal, **When** the error is inspected,
   **Then** it still reports a cancellation and the existing tests pass
   unchanged.
3. **Given** Windows, **When** an inherited variable and a custom variable
   differ only in letter case, **Then** only the custom value reaches the
   child.
4. **Given** a platform where variable names are case-sensitive, **When**
   variables differ only in letter case, **Then** both are passed through as
   before.

---

### Edge Cases

- The tracked process exits and its identifier is reused *between* the identity
  re-check and the group signal: the residual window must be documented per
  platform and must not be described as "none".
- The identity cannot be read at all (permissions, unreadable process table):
  the tool must prefer leaving a process alone over signaling an unknown one.
- The tracking file is replaced under the tool by another invocation: the
  conditional removal must not resurrect or delete unrelated entries.
- A command's own children form a new process group, so the group signal
  reaches only part of the tree: behaviour is unchanged from today and is
  documented as a limitation.
- The force kill succeeds but the process does not disappear within the second
  grace period: the outcome must be reported as a failure, not as success.
- Two stops of the same command run concurrently: one wins, the other reports
  the process as gone or reused.
- A tracked entry carries no recorded instance identity (written by an older
  version): it is never signaled unless the operator explicitly overrides.
- A command's timeout is zero (no timeout): only interruption triggers the
  escalation.
- The verbose log level is enabled: the full command line may be shown, but the
  documented redaction rule still applies where one exists.

## Requirements *(mandatory)*

### Functional Requirements

**Stop-path safety (track A)**

- **FR-001**: Before any signal addressed by bare process identifier — in
  particular before the group escalation and before the group termination
  signal — the tool MUST re-verify that the identifier still belongs to the
  recorded process instance, and MUST skip the signal when it does not.
- **FR-002**: On platforms that can pin a process instance, the forced
  termination MUST be delivered to the pinned instance before any signal
  addressed by identifier is sent.
- **FR-003**: A group signal that cannot be justified by a fresh identity check
  MUST be skipped, and the command MUST be reported as not stopped rather than
  as stopped.
- **FR-004**: Removal of a tracking entry MUST be conditional on the entry still
  matching the instance the stop acted on; an entry that was replaced under the
  same name MUST survive.
- **FR-005**: Both cleanup paths of a stop — the identity inspection and the
  post-stop removal — MUST use the conditional removal.
- **FR-006**: When a stop finds the entry already replaced, the command MUST be
  reported as gone or reused and the replacement entry MUST be left untouched.
- **FR-007**: The documented per-platform identity guarantees MUST state the
  residual window for every signal path the tool uses, including the group
  signal.

**Launch-path safety (track B)**

- **FR-008**: After a canceled or timed-out command refuses to stop within the
  grace period, the whole process group (or process tree on Windows) MUST be
  killed, not only the process the tool started.
- **FR-009**: The interruption path and the timeout path MUST use the same
  escalation policy.
- **FR-010**: Health-check probes MUST either use the same escalation policy or
  carry an explicit documented decision to terminate only the probe process.
- **FR-011**: A command that stops promptly on the polite signal MUST NOT
  receive a force kill, and its existing messages and outcomes MUST be
  unchanged.
- **FR-012**: At the default log level, no argument value and no full command
  line may be written; the command name, working directory and detachment flag
  remain. The full command line MAY be available at a verbose level, optionally
  redacted.
- **FR-013**: The documentation MUST explain how to enable the verbose log
  level.
- **FR-014**: The error returned for an interrupted run MUST report the actual
  cause of the interruption in every branch, including the branch where
  commands were skipped, with unchanged message wording.
- **FR-015**: On platforms where environment variable names are
  case-insensitive, a custom variable MUST override an inherited variable that
  differs only in letter case; on case-sensitive platforms the current
  behaviour MUST be preserved.

### Key Entities

- **Tracked entry**: a command name associated with a process identifier and
  the identity of the process instance it belongs to. Read, replaced and
  removed concurrently by several invocations of the tool.
- **Pinned instance**: the platform-level handle that binds a signal to one
  process instance rather than to a number.
- **Process group / process tree**: the set of processes a single command
  launches; the unit that termination must reach.
- **Stop outcome**: stopped, gone, or left untouched — the operator-visible
  verdict that must match what actually happened.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: In 100% of simulated identifier-reuse scenarios, no signal
  reaches the unrelated process or its group, and the reported outcome is
  "gone" or "reused" rather than "stopped".
- **SC-002**: In 100% of interleaved stop/restart scenarios, the entry written
  by the restart is present and reported as running after the stop finishes.
- **SC-003**: A command that ignores the polite termination signal leaves zero
  surviving processes after its timeout or an interrupt, on both Unix and
  Windows.
- **SC-004**: Zero occurrences of argument values or full command lines in
  default-level output across the whole test suite's captured logs.
- **SC-005**: A deadline-expired run with skipped commands reports the deadline
  cause, and a signal-interrupted run still reports cancellation, in 100% of
  the covered branches.
- **SC-006**: On Windows, a variable differing only in letter case is passed
  exactly once, with the configured value, in 100% of cases.
- **SC-007**: The whole test suite, the race detector and the linter pass, and
  the Windows and macOS builds still compile, with no new documented
  behaviour left undocumented.

## Assumptions

- **Verification outcome**: all six defects were confirmed against the code on
  `main`; no claim was found to be wrong. The unconditional removal, the bare
  identifier escalation, the leader-only kill, the argument logging, the
  hardcoded cause and the case-sensitive environment filtering are all present
  as described.
- **Scope**: only tracks A and B are implemented here. The CLI context, launch
  lock, config rollback, tooling and documentation items of the source document
  are separate features.
- **Platforms**: Linux, macOS and Windows remain supported with the same
  feature set; no platform loses the ability to stop a command.
- **Compatibility**: the tracking file format is unchanged, and entries written
  by older versions keep working with the existing conservative rule that an
  entry without a recorded identity is never signaled without an explicit
  override.
- **Testing seams**: where a defect cannot be reproduced deterministically in a
  test (identifier reuse, log capture, inherited environment), the
  implementation may add internal seams; these are not user-visible and do not
  change the public contract.
- **Documentation**: the README is the operator-facing contract and is updated
  where the guarantees change; agent-facing documentation is only touched if a
  guarantee it states becomes false.
- **Ordering**: the stop-path work lands before the launch-path work, because
  both touch the shared process-signalling helpers and the stop path is the
  higher risk.
