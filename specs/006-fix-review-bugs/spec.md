# Feature Specification: Fix Remaining Code-Review Bugs

**Feature Branch**: `006-fix-review-bugs`

**Created**: 2026-12-18

**Status**: Draft

**Input**: User description: "study @.agents/to-do/BUGS.md & fix bugs listed in this file. Do not commit changes."

## Clarifications

### Session 2026-12-18

- Q: In Windows shell mode, what should the tool do when an argument contains a `%NAME%` reference to a variable that is set in the environment, which `cmd.exe` expands no matter how the argument is quoted? → A: Warn before the command starts, naming the argument that `cmd.exe` would expand, and let the run continue.
- Q: Where should a user choose the shell that shell mode uses — per command in the configuration, or once for the whole run? → A: A per-command field in the configuration (`shell_path` next to `shell`); when it is absent, the documented default shell is used.
- Q: Should the user be able to stop a tracked process whose identity cannot be verified — an entry written by an older version of the tool — by passing an explicit command-line option? → A: Refuse by default, plus an explicit option that stops such a process on purpose, with a loud warning.
- Q: What should the tool do when the tracking file cannot be locked — for example on a file system that does not support the lock — while a command is being recorded? → A: Warn and continue without the lock; the run proceeds, but concurrent invocations may again lose entries.
- Q: What should an interrupted run show the user about the commands it did not start, and where? → A: An error message on standard error names every command that was not started, and each skipped command is also written to the structured log.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Concurrent runs keep every tracked process (Priority: P1)

As an operator who runs several commands from different terminals, I want the tool to
share one tracking file safely between those invocations, so that a process launched
in one terminal is never lost from the tracking file by a second terminal that
writes at the same time.

**Why this priority**: A lost tracking entry means a running process can no longer
be stopped and is orphaned on the machine; the tracker rates this defect P1.

**Independent Test**: Start several tool invocations that record different commands
into the same tracking file at the same time, then verify that every recorded
command is still listed afterwards.

**Acceptance Scenarios**:

1. **Given** a tracking file that already holds one command, **When** two invocations record two different commands concurrently, **Then** all three commands are listed in the tracking file afterwards.
2. **Given** an invocation that reads the tracking file while another one writes it, **When** the write completes, **Then** the reader never sees a partially written or unreadable file.
3. **Given** a tracking file that cannot be locked because the platform or the file system does not support it, **When** the tool wants to record a command, **Then** the tool warns that the file cannot be locked and that concurrent invocations may lose entries, records the command anyway, and leaves the file readable and undamaged.

---

### User Story 2 - Stopping never touches an unrelated process (Priority: P1)

As an operator, I want the tool to signal only the process it actually launched, so
that a recycled process identifier never causes an unrelated program of mine to be
killed.

**Why this priority**: Killing an unrelated process is data loss for the user and is
the most damaging failure mode of the tool.

**Independent Test**: Prepare tracking entries whose process identifier no longer
belongs to the launched process (reused identifier, and a legacy entry without
verifiable identity), run the stop operation, and verify that no unrelated process
was signaled.

**Acceptance Scenarios**:

1. **Given** a tracked command whose process identifier has been taken over by an unrelated process, **When** the user stops it, **Then** the unrelated process is not signaled and the user is warned that the identifier was reused.
2. **Given** a legacy tracking entry whose identity cannot be verified, **When** the user stops it, **Then** the tool refuses to signal it, warns that the identity could not be verified, and reports that the command was not stopped.
3. **Given** a tracked command whose process is confirmed to be the one that was launched, **When** the user stops it, **Then** the process is terminated as before and removed from the tracking file.
4. **Given** a process that exits in the moment between the identity check and the signal, **When** the user stops it, **Then** the tool does not fall back to signaling whatever now owns the identifier.
5. **Given** a legacy tracking entry whose identity cannot be verified, **When** the user asks to stop it with the explicit override, **Then** the tool warns loudly that the identity could not be verified and stops the process anyway.

---

### User Story 3 - Windows shell mode passes arguments through unchanged (Priority: P1)

As a Windows user who relies on shell mode for pipelines, I want every argument to
reach my command exactly as I wrote it, so that quotes, percent variables and
ampersands in an argument never change the meaning of my command line and never
start a second command.

**Why this priority**: The defect corrupts command lines and opens an injection
path on a supported platform; the tracker rates it P1.

**Independent Test**: Run a command in Windows shell mode with arguments that
contain spaces, embedded quotes, percent and exclamation variable syntax, and shell
metacharacters, and verify that the command receives them byte for byte.

**Acceptance Scenarios**:

1. **Given** an argument containing spaces, embedded quotes and shell metacharacters, **When** the command runs in Windows shell mode, **Then** the command receives the argument exactly as it was configured.
2. **Given** an argument containing a percent reference to a variable that is set in the environment, **When** the command is about to run in Windows shell mode, **Then** the tool warns before the command starts, naming the affected argument, and the run continues.
3. **Given** an argument containing an exclamation reference or a percent reference to a variable that is not set in the environment, **When** the command runs in Windows shell mode, **Then** the argument reaches the command unchanged and no warning is reported.
4. **Given** an argument that would chain a second command on a shell that supports chaining, **When** the command runs in Windows shell mode, **Then** no additional command is executed.
5. **Given** the raw command string of a command in shell mode, **When** it contains shell operators such as pipes or redirection, **Then** they still work as documented.

---

### User Story 4 - Environment defaults resolve as documented (Priority: P2)

As a user who writes configurations for different machines, I want a configuration
value to fall back to a default when an environment variable is missing, so that one
configuration file works on a developer laptop and on a server.

**Why this priority**: Today the default-value form silently expands to an empty
string and the warning names a variable that does not exist, which sends users
hunting for a configuration mistake that is not there.

**Independent Test**: Load configurations that use the default-value form with the
variable unset, set to an empty value and set to a real value, and verify the
expanded result and the reported warnings.

**Acceptance Scenarios**:

1. **Given** a value that references an unset variable with a default, **When** the configuration is loaded, **Then** the default is used and no "variable is not set" warning is reported.
2. **Given** a variable that is set but empty and a default is given, **When** the configuration is loaded, **Then** the default is used.
3. **Given** a variable that is set to a non-empty value and a default is given, **When** the configuration is loaded, **Then** the value of the variable is used.
4. **Given** a default value that itself contains a variable reference, **When** the default is actually used, **Then** the nested reference is resolved as well.
5. **Given** a variable reference in a form that the tool does not support, **When** the configuration is loaded, **Then** a warning names the unsupported form explicitly and the configuration still loads and the run continues.
6. **Given** a required-variable form with a message, **When** the variable is missing or empty, **Then** the configuration fails as it does today.

---

### User Story 5 - Shell mode uses a predictable shell (Priority: P2)

As a user who switches between machines with different login shells, I want shell
mode to behave the same everywhere, so that a configuration that works on my laptop
also works on the server.

**Why this priority**: The tool currently uses whatever login shell the user
happens to have, although the documentation promises a POSIX shell.

**Independent Test**: Run the same shell-mode configuration under a login shell with
different syntax and compare the result with the documented behavior.

**Acceptance Scenarios**:

1. **Given** a user whose login shell is not a POSIX shell, **When** a command runs in shell mode, **Then** the tool uses the documented standard shell instead of the login shell.
2. **Given** a command that names a shell explicitly, **When** it runs in shell mode, **Then** the named shell is used.
3. **Given** two commands in one configuration, **When** one of them names a shell and the other does not, **Then** the first uses the named shell and the second uses the documented default shell.
4. **Given** a configuration without a shell choice, **When** a command runs in shell mode, **Then** the documented default shell is used and no additional setting is required.

---

### User Story 6 - An interrupted run reports what happened (Priority: P2)

As an operator who interrupts a run with Ctrl+C, I want the tool to tell me which
commands were not started and to end with a failure status, so that I can tell the
difference between a finished run and an interrupted one.

**Why this priority**: Today a canceled run can end quietly, leaving the operator
believing that every command started.

**Independent Test**: Interrupt a run while it waits for dependencies and while it
waits for a delay, and verify the exit status and the reported command states.

**Acceptance Scenarios**:

1. **Given** a run that is waiting for a dependency, **When** the user interrupts it, **Then** the run ends with a non-zero status and an error message on standard error that names every command that was not launched, and every skipped command is also written to the structured log.
2. **Given** a run that is waiting for a launch delay, **When** the user interrupts it, **Then** the command is not started and the interruption is reported.
3. **Given** a run that has already been interrupted, **When** a command would be started, **Then** no further process is started.
4. **Given** a run that ends normally, **When** it finishes, **Then** the exit status still reflects success and is unchanged by this feature.

---

### Edge Cases

- A tracking file written by an older version of the tool, in the legacy format that carries no process start time.
- A tracking file that is empty, unreadable, or holds the JSON value `null`.
- Two invocations writing to the same tracking file while a third one stops a process from it.
- A process identifier that is recycled between the moment the identity is checked and the moment the signal is sent.
- A Windows argument that is empty, that contains a newline, or that is a path with spaces and parentheses.
- A Windows argument that contains a percent variable reference to a variable that is not set.
- A Windows argument that contains a percent reference to a variable that is set in the environment: the tool warns before the command starts and the shell expands the reference.
- An environment default that is empty (`${VAR:-}`), or that refers to the variable itself, or that refers to a variable that refers back to it.
- An environment reference in a form that the tool does not support, mixed with supported forms in the same value.
- A cancellation that arrives while a readiness probe is running, and one that arrives after the last command has already been started.
- A stop request for a command that is not part of the current configuration, or that is not tracked at all.
- The explicit override is used on an entry whose process has already exited.
- A tracking file on a file system that does not support the locking used for cross-invocation safety: the tool warns and continues without the lock, so entries can still be lost between concurrent invocations.
- A configuration where one command names a shell and another command does not.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The tool MUST NOT lose tracking entries when several invocations write to the same tracking file at the same time; every command recorded by any of them MUST be listed in the file afterwards.
- **FR-002**: Writes to the tracking file MUST be serialized across invocations whenever the file can be locked, and a reader MUST never observe a partially written or unreadable tracking file.
- **FR-003**: When the tool signals a tracked process, it MUST confirm the identity of that process at the moment of signaling, so that a process that took over the identifier in the meantime is never signaled.
- **FR-004**: Where the platform provides a way to address a process without the risk of the identifier being recycled, the tool MUST use it — a `pidfd` on Linux, a process handle on Windows; where it does not, the tool MUST apply the strongest available identity check — the comparison of the start time of the process immediately before the signal — and MUST document the residual risk of that platform in the user documentation.
- **FR-005**: A tracked entry whose identity cannot be verified MUST NOT be signaled unless the user explicitly asks for it (FR-027); the tool MUST warn about it on standard error and MUST report the command as not stopped, which means that the entry stays in the tracking file and the invocation ends with the status 0.
- **FR-006**: Every tracking entry the tool writes MUST carry enough information to verify the identity of the process later on.
- **FR-007**: In shell mode on Windows with `cmd.exe` as the shell, every argument MUST reach the command exactly as the user configured it — including embedded quotes, spaces and the chaining metacharacters — with the single exception of a percent reference to a variable that is set in the environment, which `cmd.exe` expands. The guarantee is confirmed by the automated check of FR-021; if that check shows that it does not hold, the encoding is wrong and MUST be corrected before the feature is complete.
- **FR-008**: Shell mode on Windows MUST NOT allow an argument to start, chain, or inject an additional command; this is the security consequence of the fidelity that FR-007 requires, and the same encoding meets both requirements.
- **FR-009**: The behavior of shell mode MUST be documented for every supported platform, including any limitation that remains.
- **FR-010**: The tool MUST support the default-value form `${VAR:-default}` everywhere environment references are expanded today (command, arguments, working directory and the values of the environment map).
- **FR-011**: The default MUST be used when the referenced variable is unset or empty, and the value of the variable MUST be used when it is set to a non-empty value.
- **FR-012**: A default value MAY contain further variable references; those references MUST be resolved when the default is actually used.
- **FR-013**: An environment reference form that the tool does not support MUST be reported with a warning that names the unsupported form; the configuration MUST still load and the run MUST continue.
- **FR-014**: The existing behavior of the required-variable form `${VAR:?message}` (the configuration fails when the variable is missing or empty) MUST be preserved.
- **FR-015**: In shell mode on Unix-like systems, the tool MUST use `/bin/sh` as its deterministic, documented default shell and MUST NOT depend on the login shell of the user.
- **FR-016**: The user MUST be able to choose the shell of shell mode per command, with a `shell_path` field next to the existing `shell` field; when the field is absent, the documented default shell MUST be used — `/bin/sh` on the Unix-like systems and `cmd.exe` on Windows. A `shell_path` that names another shell on Windows replaces `cmd.exe`, and the byte-for-byte guarantee of FR-007 then holds only for the arguments that shell passes through unchanged; the limitation is documented (FR-009).
- **FR-017**: Shell mode MUST keep supporting a raw command string with shell operators such as pipes, redirection and chaining.
- **FR-018**: When a run is interrupted, every command that was not launched because of the interruption MUST be reported as skipped because of the interruption: the run MUST end with an error message on standard error that names those commands, each skipped command MUST also be written to the structured log as it is skipped, and the run MUST NOT end successfully. A command that was skipped because a dependency failed keeps its own report and is not part of this report.
- **FR-019**: No command MUST be started after the run has been interrupted.
- **FR-020**: The exit status of an interrupted run MUST be non-zero — the status 1, the same status as every other failure of the tool — and MUST therefore be distinguishable from the status 0 of a successful run.
- **FR-021**: Every defect fixed by this feature MUST be covered by an automated check that fails without the fix and passes with it.
- **FR-022**: The user documentation MUST describe the resulting behavior of environment expansion, shell selection, shell-mode quoting, process stopping and interruption.
- **FR-023**: When the work is completed, the bug tracker MUST show the resolved defects as resolved, while every other defect, recommendation and note in that tracker MUST stay untouched.
- **FR-024**: The changes of this feature MUST remain uncommitted in the working tree so that they can be reviewed before they are committed.
- **FR-025**: When an argument of a Windows shell-mode command contains a percent reference to a variable that is set in the effective environment of the command (the `env` map of the command first, the environment of the process second), the tool MUST warn before the command starts and MUST let the command run. The warning MUST identify the argument by its position and by the reference itself — for example `argument 1 contains the percent reference "%HOME%"` — and MUST NOT contain the text of the argument, because an argument may carry a value of the `env` map.
- **FR-026**: The command that creates a command from the command line MUST offer the same per-command shell choice, so that a command created that way can carry it too.
- **FR-027**: The tool MUST offer an explicit option that stops a tracked process whose identity cannot be verified: the option applies to a single named command, the tool MUST warn loudly that the identity could not be verified before it signals the process, and the option MUST be available both on the command line and through the public API package.
- **FR-028**: When the tracking file cannot be locked, the tool MUST warn that the file cannot be locked and that concurrent invocations may lose entries, MUST record the command anyway, and MUST leave the tracking file readable and undamaged.

### Key Entities

- **Tracked process record**: the information stored for one launched process — the command name it belongs to, the process identifier, and the evidence that identifies that particular process instance.
- **Tracking file**: the shared file in which tracked process records are stored; it is written by several invocations of the tool and read by the commands that report or stop processes.
- **Environment reference**: a variable reference inside a configuration value, consisting of the variable name and, optionally, a default value or a required-variable message.
- **Shell invocation**: the combination of the command to run, its arguments, and the shell that interprets them — the shell is chosen per command or falls back to the documented default.
- **Command state during a run**: the state of one configured command in a run — waiting for dependencies, launched, skipped because a dependency failed, skipped because the run was interrupted, failed, or finished.

### Scope Boundary

- **In scope**: the defects that are still open in the bug tracker after the earlier fixes: the environment default-value form (BUG-4), the Windows shell quoting (BUG-5), the cross-invocation safety of the tracking file (BUG-6), the race between identity check and signaling (BUG-7), the handling of legacy tracking entries (BUG-8), the choice of the shell in shell mode (BUG-9), and the reporting of interrupted runs (BUG-10).
- **Out of scope**: the hardening and improvement recommendations R1–R21 of the same tracker (they are recorded as recommendations and mapped to the feature backlog), the feature backlog items F1–F30, the defects that were already fixed (BUG-1, BUG-2, BUG-3), and any new user-facing capability that is not needed to fix the defects listed above.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: All seven open defects of the tracker (BUG-4 … BUG-10) have a matching automated check that fails on the current behavior and passes after the fix.
- **SC-002**: In a stress run with ten concurrent invocations writing to one shared tracking file on a file system that supports locking, zero tracking entries are lost across 100 consecutive repetitions, and on a file system that does not support locking the tool warns in 100% of the runs while still leaving the tracking file readable and undamaged.
- **SC-003**: In 100 attempts to stop a process whose identifier has been taken over by an unrelated process, the unrelated process is signaled 0 times.
- **SC-004**: In 100 attempts to stop a legacy tracking entry whose identity cannot be verified, the process is signaled 0 times without the explicit override and a warning is reported in 100% of the attempts, and with the explicit override the process is signaled and the loud warning is reported in 100% of the attempts.
- **SC-005**: On Windows, arguments that contain quotes, spaces, exclamation variable syntax and shell metacharacters reach the command byte for byte identical to the configured value in 100% of the runs, and an argument that contains a percent reference to a variable that is set in the environment produces a warning before the command starts in 100% of such runs.
- **SC-006**: The default-value form expands to the default in 100% of the cases where the variable is unset or empty, and to the value of the variable in 100% of the cases where the variable is set and non-empty.
- **SC-007**: An interrupted run ends with a non-zero status in 100% of the interruption scenarios and names every command that was not launched on standard error and in the structured log.
- **SC-008**: The user documentation describes the resulting behavior of environment expansion, shell selection, shell-mode quoting, process stopping and interruption, with 0 undocumented behavior changes introduced by this feature.
- **SC-009**: The bug tracker keeps 100% of its content that does not belong to the seven resolved defects, and marks the seven resolved defects as resolved.

## Assumptions

- "Bugs listed in the file" means the entries BUG-1 … BUG-10 of the bug tracker. BUG-1, BUG-2 and BUG-3 were already fixed and verified in the current code, so this feature covers the remaining BUG-4 … BUG-10.
- The hardening recommendations R1–R21 and the feature backlog items of the same tracker stay out of scope; they remain in their tracker files.
- The decisions that were already confirmed for BUG-4 carry over: the default-value form is implemented, an unsupported expansion form produces a warning without stopping the run, a default value may contain nested references, the environment map of the command takes precedence over the environment of the process, and a default is evaluated only when it is actually used.
- The documented policy of the tool is that a process whose identity cannot be verified is never signaled; BUG-5 and BUG-8 are resolved in favor of that policy, even when this means that an old tracking entry cannot be stopped automatically. The user may override the refusal for one named command on purpose, and the tool warns loudly when they do.
- `cmd.exe` stays the shell of the Windows shell mode. Its own expansion of a percent reference to a variable that is set in the environment is the only documented exception to the guarantee that arguments arrive unchanged, and the tool warns about exactly those arguments before the command starts.
- The tracking file is shared state between invocations of the tool, so the behavior of concurrent invocations is part of the user-facing contract of the tool.
- Where the tracking file cannot be locked, the tool warns and continues without the lock; the guarantee that concurrent invocations never lose entries then holds only on file systems that support locking, and the file stays readable and undamaged in every case.
- The configuration schema and the command-line flags are user-facing contracts: the shell of shell mode is chosen per command with a `shell_path` field next to `shell`, there is no whole-run setting for it, and it must be documented, while the documented defaults stay in place unless this specification states otherwise.
- The existing behavior for detached commands, dependency ordering, readiness probes, the public API package and the semver policy stays unchanged; this feature introduces no breaking change.
- The environment of the project is Linux-based for the development and verification loop; the Windows-specific parts of the feature are verified by tests that run on Windows.
- The work is delivered as uncommitted changes in the working tree; no commit is created as part of this feature.
- The report of an interrupted run goes to standard error as part of the error message, and each skipped command is also written to the structured log; no new output format is introduced.
- The shell of the login environment is no longer used: a configuration that relied on a non-POSIX login shell (fish, nushell, csh) now runs under `/bin/sh`. The change is stated in the release notes.
- The automated check of the Windows behavior (BUG-5) runs on a Windows host, because the CI of the project runs its tests on Ubuntu only; the restoration of a Windows runner is the recommendation R18 and the backlog item F17, which stay out of scope. The check MUST be run before the release, not only in the story.
