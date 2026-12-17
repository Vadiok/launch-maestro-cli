# Feature Specification: Reject Out-of-Range Delay and Timeout Values

**Feature Branch**: `002-fix-seconds-overflow`

**Created**: 2026-12-15

**Status**: Draft

**Input**: User description: "study @.agents/to-do/BUGS.md & fix BUG-2."

## Clarifications

### Session 2026-12-15

- Q: What is the largest delay or timeout value the tool should accept? → A: Accept up to the largest representable length of time (about 9.22 billion seconds, roughly 292 years); reject only values the tool cannot represent.
- Q: If a configuration file already contains an out-of-range value, should the editing commands still work on that file? → A: Reject the file for every command, including `add` and `remove`; the operator repairs the offending number by hand.
- Q: Should a positive delay or timeout that is too small to be represented also be rejected? → A: Reject it with the same explicit error, so every configured duration is either honored or refused.
- Q: Should a negative duration supplied by a program through the public library API also be refused? → A: No — leave it out of scope; the public library keeps accepting what it accepts today, and the case is tracked separately.
- Q: When several settings in one file hold out-of-range values, should the tool report all of them at once or stop at the first? → A: Report every offending setting in one message, so the operator fixes them all in one pass.

### Session 2026-12-16

- Q: Should the `stop` command still stop the tracked processes when the configuration file contains an out-of-range duration value? → A: Yes — stop every tracked process without dependency order, the existing fallback, and report the rejected values as a warning.
- Q: Should a duration that falls inside the accepted range but cannot be represented exactly, such as 1.5 nanoseconds, be rejected or accepted and rounded down? → A: Accept it; refuse only a value that collapses to no delay at all or that overflows, so the smallest accepted value is one nanosecond.
- Q: Should a configuration file with an out-of-range duration also be rejected when a program loads it through the public library instead of the command line? → A: Yes — the library rejects an out-of-range file too; the exported API surface and the in-memory contract stay unchanged.
- Q: What exactly should the rejection message show about the rejected value? → A: The value as the operator wrote it, together with the accepted range.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Out-of-range delay and timeout values are refused instead of ignored (Priority: P1)

An operator writes a configuration in which a `delay` or a `timeout` holds a
number of seconds that cannot be represented as a length of time — either far
too large, for example `1e10` (ten billion seconds), or so small that it
disappears entirely. Today the tool accepts the file and then behaves as if
the operator had written nothing at all: the delay is skipped, and the timeout
is switched off, so the command runs without any bound. The operator expects
the tool to refuse the configuration with a clear message that names the
offending setting and the value that was rejected, and to start nothing at all.

**Why this priority**: The tool currently does the opposite of what the operator
asked for, and it does so silently. A disabled timeout is the dangerous half of
this defect: a command that was supposed to be bounded runs without a bound,
and the operator gets no signal that anything went wrong.

**Independent Test**: Load a configuration whose `delay` is `1e10`, whose
`timeout` is `1e10`, and whose `delay` is smaller than one nanosecond
(0.000000001 seconds), and verify that each load fails with an explicit
message and that no command is started.

**Acceptance Scenarios**:

1. **Given** a configuration with `delay: 1e10`, **When** the operator loads
   it, **Then** the load fails with an error that names the `delay` setting and
   the rejected value, and no command is started.
2. **Given** a configuration with `timeout: 1e10` on a command that runs in the
   foreground, **When** the operator loads it, **Then** the load fails with an
   error that names the `timeout` setting and the rejected value, and no
   command is started.
3. **Given** a configuration with `timeout: 1e10` on a detached command, **When**
   the operator loads it, **Then** the load fails with the same explicit error
   as in the foreground case, and no command is started.
4. **Given** a configuration whose `delay` or `timeout` is only slightly above
   the representable limit, **When** the operator loads it, **Then** the load
   fails with an explicit error rather than accepting a value that cannot be
   honored.
5. **Given** a configuration with an out-of-range `delay` or `timeout`, **When**
   the operator loads it, **Then** the tool does not silently substitute a
   default for the rejected setting and does not start any command.
6. **Given** a configuration with a positive `delay` or `timeout` smaller than
   one nanosecond (0.000000001 seconds), **When** the operator loads it, **Then**
   the load fails with the same explicit error as an oversized value, rather
   than rounding the value down to no delay or no timeout.
7. **Given** a configuration with two out-of-range values in different
   commands, **When** the operator loads it, **Then** a single report names
   both settings, both rejected values, and the command each one belongs to.

---

### User Story 2 - The same guard covers health-check timings and the command line (Priority: P2)

An operator who configures a readiness probe — the `health_check.interval` and
`health_check.timeout` settings — expects the same protection as for `delay`
and `timeout`: an out-of-range value must be refused, not reinterpreted.
Today an out-of-range probe interval silently becomes a one-second interval,
and an out-of-range probe timeout removes the bound on the readiness wait
entirely, so a service that will never become ready is waited on forever.

An operator who adds a command from the command line with `--delay` or
`--timeout` expects the same refusal: the command must not be added, and the
configuration file on disk must be left exactly as it was.

**Why this priority**: These settings are entered through the same mechanism
and carry the same failure mode, and a probe without a bound is worse than a
disabled one because the tool waits on a service that will never become ready.
Covering the command-line path in the same change keeps the two ways of
expressing the same setting consistent.

**Independent Test**: Load a configuration with an out-of-range
`health_check.timeout` and one with an out-of-range `health_check.interval`;
then attempt to add a command with an out-of-range `--delay` and with an
out-of-range `--timeout`. Verify that each attempt is refused with an explicit
message and that the configuration file on disk is unchanged.

**Acceptance Scenarios**:

1. **Given** a configuration with `health_check.timeout: 1e10`, **When** the
   operator loads it, **Then** the load fails with an error that names the
   `health_check.timeout` setting and the rejected value, and no command is
   started.
2. **Given** a configuration with `health_check.interval: 1e10`, **When** the
   operator loads it, **Then** the load fails with an error that names the
   `health_check.interval` setting and the rejected value.
3. **Given** a configuration file, **When** the operator adds a command with
   `--delay 1e10`, **Then** the addition is refused with an explicit error, the
   command is not added, and the configuration file on disk is unchanged.
4. **Given** a configuration file, **When** the operator adds a command with
   `--timeout 1e10`, **Then** the addition is refused with an explicit error,
   the command is not added, and the configuration file on disk is unchanged.
5. **Given** a configuration file, **When** the operator adds a command with an
   out-of-range `--delay` or `--timeout`, **Then** the tool does not write a
   negative or otherwise altered number into the configuration file.

---

### User Story 3 - Valid durations keep working exactly as before (Priority: P3)

An operator whose configuration holds ordinary values — whole seconds,
fractional seconds such as `0.5`, and values at the largest magnitude the tool
can represent — expects the tool to keep accepting them and to behave in
exactly the same way. The values that are rejected for being unparseable,
non-numeric, infinite, or negative are also rejected today, and that behavior
must not change.

**Why this priority**: A guard that is too eager is worse than the defect it
fixes, because it would block configurations that work today. This story pins
the boundary from both sides so that the new rejection cannot bleed into valid
values.

**Independent Test**: Load configurations with `delay: 1`, `delay: 0.5`,
`delay: 0`, a delay at the largest representable magnitude, and with
non-numeric, infinite, and negative values. Verify that the valid ones are
accepted unchanged and that the invalid ones are still rejected.

**Acceptance Scenarios**:

1. **Given** a configuration with `delay: 1` or `delay: 0.5`, **When** the
   operator loads it, **Then** the load succeeds and the delay is honored
   exactly as before the fix.
2. **Given** a configuration with `delay: 0`, **When** the operator loads it,
   **Then** the load succeeds and the command starts without waiting, exactly as
   before the fix.
3. **Given** a configuration whose `delay` or `timeout` holds the largest
   representable magnitude, **When** the operator loads it, **Then** the load
   succeeds and the value is accepted unchanged.
4. **Given** a configuration whose `delay` or `timeout` is not a number, is
   infinite, or is negative, **When** the operator loads it, **Then** the load
   is rejected with the same kind of explicit error as before the fix.

---

### Edge Cases

- A value exactly at the largest representable magnitude is accepted; the first
  value above it is rejected.
- A value written in scientific notation (`1e10`), in exponential form, or with
  a very large number of digits is rejected the same way as any other
  out-of-range value.
- The same number is written as a plain number and as a quoted string: both
  forms are accepted or rejected on the same basis, so that the numeric and the
  string spelling of a setting never disagree.
- A number written with an explicit numeric tag (`!!float 1e10`) is rejected
  just like the untagged spelling.
- A value a fraction of a second above the largest representable magnitude is
  rejected; the magnitude itself is accepted.
- A negative number produced by an out-of-range value never reaches the
  configuration file: a refused `add` leaves the file byte-for-byte unchanged.
- An out-of-range value in one command does not mask the presence of further
  out-of-range values in the same file: the load fails, and a single report
  names every offending setting, the value that was rejected, and the command
  it belongs to.
- An out-of-range value in a configuration that is only read for editing (the
  `add` and `remove` path) is rejected in the same way, so an unusable file
  cannot be edited into a worse state; the operator repairs it by correcting
  the offending value.
- A positive value smaller than one nanosecond (0.000000001 seconds) is
  rejected with the same explicit error as an oversized value, rather than
  being rounded down to no delay or no timeout.
- A value inside the accepted range that rounds down to a whole nanosecond,
  such as 1.5 nanoseconds, is accepted and applied as the rounded value; only
  a value that collapses to no delay at all is refused.
- A configuration that holds an out-of-range value does not trap the operator:
  the `stop` command still stops the tracked processes without dependency
  order and reports the rejected values as a warning.
- A program that reads the same configuration file through the public library
  receives the same explicit rejection as the command-line tool.
- A configuration that contains no out-of-range value is not affected by the
  change in any way: it loads, starts, stops, and is written back exactly as
  before.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The tool MUST reject a `delay`, `timeout`, `health_check.interval`,
  or `health_check.timeout` value that cannot be honored as a length of time —
  whether it is too large, or so small that it disappears entirely — instead of
  accepting it and silently ignoring it.
- **FR-002**: The rejection MUST be an explicit error, not a warning, and the
  tool MUST NOT start any command while the configuration contains such a value.
- **FR-003**: The error MUST identify every setting that was rejected, the
  value that was rejected as the operator wrote it (the text of the YAML
  scalar without the surrounding quotes and without an explicit tag, or the
  option text on the command line), and the command the setting belongs to
  when the value came from a configuration file (a value supplied on the
  command line has no command yet), and it MUST state the accepted range, so
  that the operator can find and correct each one without guessing.
- **FR-004**: The bounds MUST be the same for every duration setting and for
  both ways of supplying a value, so that the same number is always accepted
  or always rejected.
- **FR-005**: The upper bound MUST be the largest length of time the tool is
  able to represent — 9223372036.854775 seconds (about 9.22 billion seconds,
  about 292 years); a value at that bound MUST be accepted and a value above
  it, starting at 9223372036.854776 seconds, MUST be rejected. No smaller,
  arbitrary limit may be introduced, and the bound MUST NOT be made
  configurable.
- **FR-006**: The same rejection MUST apply when a value is supplied through
  the command line (`--delay`, `--timeout`) as when it is read from a
  configuration file.
- **FR-007**: When the operator adds a command with an out-of-range `--delay` or
  `--timeout`, the tool MUST NOT add the command and MUST leave the
  configuration file on disk unchanged.
- **FR-008**: Values that are not numbers, are infinite, or are negative MUST
  keep being rejected with the same explicit errors as before this change.
- **FR-009**: Ordinary values — whole seconds, fractional seconds that can be
  represented (for example 0.5), zero, and values at the representable bound —
  MUST keep being accepted and honored exactly as before this change.
- **FR-010**: The rejection MUST apply to every configuration the tool reads,
  including the read-only editing path, so that a configuration containing an
  out-of-range value cannot be edited or extended while it remains unusable.
  The operator repairs such a file by correcting the offending value; the
  editing commands MUST NOT silently drop or alter it.
- **FR-011**: The fix MUST be covered by automated regression tests that
  reproduce an out-of-range `delay`, an out-of-range `timeout`, an out-of-range
  health-check value, and an out-of-range command-line value, and that verify
  the rejection and that no command is started.
- **FR-012**: The fix MUST NOT introduce a new runtime dependency.
- **FR-013**: The fix MUST NOT change the YAML configuration schema, the set of
  command-line flags, or the exported API of the public library package.
- **FR-014**: The tool MUST NOT write an out-of-range value, or a value derived
  from one, into a configuration file.
- **FR-015**: The tool MUST NOT substitute a default value for a rejected
  duration (FR-001).
- **FR-016**: A positive duration value that is smaller than one nanosecond
  (0.000000001 seconds) MUST be rejected with the same explicit error as an
  oversized value, rather than rounded down to no delay or no timeout. A
  value of one nanosecond or more that falls inside the accepted range MUST be
  accepted even when it rounds down to a whole nanosecond.
- **FR-017**: When a configuration contains more than one out-of-range value,
  the tool MUST report all of them in a single report rather than stopping at
  the first, so that the operator can repair the file in one pass.
- **FR-018**: The rejection MUST NOT prevent the operator from stopping the
  processes that are already tracked: the stop command MUST stop them without
  dependency order and MUST report the rejected values as a warning.
- **FR-019**: The rejection MUST also apply when the configuration file is
  read through the public library rather than the command line, so that a
  program loading the same file receives the same explicit error. The
  exported API surface and the contract for durations supplied in memory MUST
  remain unchanged.

### Key Entities *(include if feature involves data)*

- **Duration setting**: one of the configuration entries that expresses a
  length of time in seconds — `delay`, `timeout`, `health_check.interval`, and
  `health_check.timeout` — together with the command-line `--delay` and
  `--timeout` options that set the first two.
- **Representable duration range**: the range of lengths of time the tool can
  express. Its upper bound is 9223372036.854775 seconds (about 292 years),
  and its lower bound is one nanosecond (0.000000001 seconds); a number
  outside that range cannot be honored. A number inside the range that cannot
  be expressed exactly is honored at the whole nanosecond it rounds down to.
- **Out-of-range duration**: a duration value outside the representable range —
  above its upper bound, or a positive value below one nanosecond
  (0.000000001 seconds). Before the fix such a value was accepted and then
  behaved as if it had never been set.
- **Rejection report**: the operator-visible error that names every offending
  setting, the value that was rejected as the operator wrote it, the command
  the setting belongs to when the value came from a configuration file, and
  the accepted range.
- **Duration default**: the fallback the tool uses when a duration is not set
  at all — for example the one-second probe interval and the ten-second probe
  timeout. It applies only to an unset value, never to a rejected one.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: 100% of out-of-range duration values supplied in a configuration
  file are rejected with an explicit error; none is accepted.
- **SC-002**: 100% of out-of-range duration values supplied on the command line
  are rejected with an explicit error; none is accepted.
- **SC-003**: In 100% of rejections, no command is started.
- **SC-004**: In 100% of rejections, the reported message names every offending
  setting and the value that was rejected for it.
- **SC-005**: A configuration that contains no out-of-range value loads, runs,
  stops, and is written back exactly as before — zero of the existing automated
  verification checks regress.
- **SC-006**: Every duration value inside the representable range that is
  accepted today is still accepted: zero valid values are newly rejected.
- **SC-007**: The new automated checks for out-of-range values fail before the
  fix and pass after it, and a check exists for each of `delay`, `timeout`, the
  health-check values, and the command-line values.
- **SC-008**: In 100% of refused command-line additions, the configuration file
  on disk is byte-for-byte identical to its state before the attempt.
- **SC-009**: An operator who receives a rejection can identify each setting to
  correct from the message alone in 100% of cases — no further inspection of
  the configuration file is needed.
- **SC-010**: 100% of out-of-range values are rejected at the same bounds,
  regardless of which setting carries them or which way they are supplied.
- **SC-011**: 100% of positive duration values that are too small to be
  represented are rejected with an explicit error rather than rounded down to
  no delay or no timeout.
- **SC-012**: In 100% of configurations that contain more than one out-of-range
  value, every offending setting, the rejected value, and the command it
  belongs to are named in a single report.
- **SC-013**: In 100% of rejections, the message shows the rejected value as
  the operator wrote it — the text of the YAML scalar without the surrounding
  quotes and without an explicit tag, or the option text on the command line —
  and states the accepted range.
- **SC-014**: In 100% of cases where a configuration file with an out-of-range
  value is read through the public library, the library returns the same
  explicit error as the command-line tool.
- **SC-015**: In 100% of cases where the stop command reads a configuration
  file with an out-of-range value, the tracked processes are still stopped
  without dependency order and the rejected values are reported as a warning.
- **SC-016**: The smallest accepted duration is one nanosecond (0.000000001
  seconds); every positive value at or above it and at most 9223372036.854775
  seconds is accepted, and every positive value below it — or above it,
  starting at 9223372036.854776 seconds — is rejected.

## Assumptions

- The upper bound is the largest length of time the tool can represent,
  9223372036.854775 seconds (about 292 years). This was confirmed as
  a clarification: a practical, much smaller cap is not introduced and the
  bound is not made configurable, because the reported defect concerns a value
  the tool cannot honor at all, and rejecting a value the tool could represent
  would block configurations that work today.
- Out-of-range values are rejected rather than clamped, truncated, or replaced
  by a default. Rejection keeps the tool's behavior aligned with the operator's
  intent — a rejected setting is visibly wrong, whereas a clamped or defaulted
  one would silently mean something else.
- The rejection is a configuration error, so it is reported as an error and the
  run does not start. A warning would leave the operator with a silently
  disabled setting, which is the defect being fixed.
- The same bounds apply to every duration setting and to both input paths,
  because they express the same kind of value and currently fail in the same
  way.
- Health-check timings are in scope even though the bug tracker names only
  `delay` and `timeout`: they are expressed in the same unit and go through
  the same conversion, so an out-of-range value there fails in exactly the same
  way — a probe interval that silently becomes one second and a probe timeout
  that silently becomes unbounded.
- The tool's existing rejection of non-numeric, infinite, and negative values
  is the intended contract and is preserved.
- A configuration that already contains an out-of-range value is rejected by
  every command, including the editing ones. This was confirmed as a
  clarification: the editing commands MUST NOT silently drop or alter a value
  the operator wrote, so the operator repairs the file by correcting the
  offending value. The stop command is the one exception in what follows from
  the rejection: it still stops the tracked processes without dependency order
  (FR-018).
- When several settings are out of range, all of them are reported at once
  rather than one per attempt. This was confirmed as a clarification: the
  operator repairs the file in a single pass instead of discovering one bad
  value at a time.
- Values below one nanosecond (0.000000001 seconds) are rejected with the
  same explicit error as oversized values, while a value inside the accepted
  range that rounds down to a whole nanosecond is honored at that rounded
  value. This was confirmed as a clarification: every configured duration is
  either honored or explicitly refused, so no setting is silently discarded
  at either end of the range.
- A configuration that holds an out-of-range value does not block the operator
  from stopping the processes that are already tracked: the stop command stops
  them without dependency order and reports the rejected values as a warning.
  This was confirmed as a clarification: refusing to stop would leave orphaned
  processes behind.
- The rejection applies to a configuration file read through the public library
  exactly as it applies to the command line, while the contract for durations
  supplied in memory by a library caller stays unchanged. This was confirmed
  as a clarification: the defect lives in the file, and both entry points read
  the same file.
- The rejection message shows the rejected value as the operator wrote it and
  states the accepted range. This was confirmed as a clarification: the
  written text is what makes the offending line findable, and the range is
  what makes it correctable.

## Out of Scope

- The other reported defects in the bug tracker (BUG-1, BUG-3 through BUG-10)
  and the hardening recommendations listed alongside them.
- Values that are negative, non-numeric, or infinite — those are already
  rejected and their handling is not changed.
- Making the upper bound configurable, or rejecting values that the tool could
  represent.
- Changes to the YAML configuration schema, to the set of command-line flags,
  or to the exported API of the public library package.
- Durations supplied directly through the public library API by a program that
  builds a configuration in memory instead of reading one from a file, in
  particular negative durations. That is a separate path with its own contract
  and is not addressed by this change. This was confirmed as a clarification:
  refusing such a value would change what the public library accepts, which
  the project's rules treat as a major-version decision and therefore belongs
  in its own change. Only the file-based path is affected (FR-019).
