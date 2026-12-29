# Feature Specification: Fix Process Safety and State Defects

**Feature Branch**: `009-fix-process-safety-defects`

**Created**: 2026-12-29

**Status**: Draft

**Input**: User description: "Create a specification to fix all the bugs listed in `.agents/to-do/BUGS.md` based on the requirements described there. Do NOT implement any fixes, modify source code, or execute the requirements yet. Only generate the specification document according to the speckit.specify workflow."

## Clarifications

### Session 2026-12-29

- Q: When a programmatically constructed configuration is passed to the public runner, should environment placeholders in its commands and environment values be expanded by the runner, or must callers pass already-expanded values? → A: The runner expands placeholders once when the configuration is accepted (same expander and contract as file-loaded configs); callers pass raw values and must not pre-expand.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Stop exactly the tracked process group, and only report success when it is gone (Priority: P1)

An operator uses `stop`, `stop-all`, or `-restart` to shut down services that manage their own shutdown, spawn children, or ignore graceful termination signals. The tool must give the whole process group the full configured grace period, escalate to forced termination when needed, and ensure every descendant is gone before reporting success. It must never signal an unrelated process whose PID was reused.

**Why this priority**: Stop safety is the tool's core contract. Failing to wait, failing to escalate, leaving descendants behind, or targeting a reused PID can orphan services or kill unrelated work.

**Independent Test**: Launch processes with a leader and child that trap or ignore the graceful signal, plus processes that exit cleanly after a short delay. Run stop operations with a short grace period and verify timing, escalation, complete group teardown, entry removal, and the absence of signals to a reused PID.

**Acceptance Scenarios**:

1. **Given** a tracked leader and child that ignore the graceful signal, **When** the operator stops the command with a short grace period, **Then** the tool waits for the full grace period, forcibly terminates the whole group, reports the command as stopped, and removes its entry.
2. **Given** a tracked process that exits cleanly several hundred milliseconds after receiving the graceful signal, **When** the operator stops it, **Then** the tool waits for it to finish, reports it as stopped without forced termination, and returns no error.
3. **Given** a leader that exits promptly while a grandchild ignores the graceful signal, **When** the operator stops the command, **Then** the tool waits for the group, escalates to forced group termination, reports success only after the grandchild is gone, and removes the entry.
4. **Given** a process group that survives even the forced-termination window, **When** the operator stops the command, **Then** the tool reports that the command was left untouched, returns an error, and keeps the entry.
5. **Given** a tracked PID is reused by an unrelated process during the grace period or after the original group disappears, **When** the operator stops the command, **Then** no signal reaches the unrelated process, the tool promptly reports the tracked instance as stopped or gone, and the stale entry is removed without overwriting a replacement entry.
6. **Given** a command was launched with a short and consistent launch-time identity snapshot, **When** a later record or cleanup operation runs, **Then** it uses that snapshot rather than reading identity again, and an entry that has been replaced is not deleted.

---

### User Story 2 - Status, launch refusal, and restart never confuse "not verified" with "not running" (Priority: P1)

An operator inspects `status`, launches the configuration again, or uses `-restart`. A live tracked process whose identity cannot be verified must be visible and protected, not silently pruned or overwritten. A restart must not launch over any process that was left untouched and might still be alive.

**Why this priority**: Misreporting a live process as stopped can silently orphan it, and relaunching over a surviving process overwrites its tracking record and makes it unmanageable.

**Independent Test**: Create entries for live, dead, reused, and unverifiable processes; exercise `status`, a second launch, `-restart`, and `stop-all`, checking display classification, pruning, refusal behavior, preserved entries, and in-memory tracking.

**Acceptance Scenarios**:

1. **Given** a live tracked process with no verifiable start-time identity, **When** the operator runs `status`, **Then** it is displayed distinctly as unverifiable/running and its entry is not deleted.
2. **Given** genuinely stopped or reused-PID entries, **When** the operator runs `status`, **Then** those entries are pruned while live unverifiable entries remain.
3. **Given** an unverifiable but live tracked process, **When** the operator attempts a second launch, **Then** the launch is refused with a hint to resolve the entry, and no tracking record is overwritten.
4. **Given** `-restart` is used while one or more tracked processes were left untouched and may still be alive, **When** the restart attempts to stop and relaunch, **Then** it refuses the launch with an actionable error naming the affected commands, preserves their entries, and exits non-zero.
5. **Given** the stopped processes are verified gone and no tracked process survives, **When** `-restart` runs, **Then** it stops and relaunches normally.
6. **Given** `stop-all` stops some commands and leaves others untouched, **When** the caller reads the in-memory tracked PIDs afterward, **Then** untouched commands remain tracked and only stopped or gone commands are removed.

---

### User Story 3 - Concurrent launches are serialized without blocking inspection or stop operations (Priority: P1)

Multiple processes or API consumers operate on the same configuration. A long launch, delay, or attached command must not prevent another invocation from inspecting or stopping tracked processes. Concurrent launches must still be refused safely, lock waits must honor cancellation, and environments without advisory locks must not lose all launch capability.

**Why this priority**: A launch lock held for an entire launch can make `stop-all` and `status` unresponsive for minutes, while missing locking or refusal lets concurrent launches overwrite records and orphan processes.

**Independent Test**: Start a launch with a long delay, then run `status`/`stop-all` from another process; attempt concurrent launches from the CLI and programmatic runner; cancel a pending lock acquisition; and simulate unavailable advisory locking.

**Acceptance Scenarios**:

1. **Given** a launch is waiting on a long delay or a long-running attached command, **When** another invocation runs `status` or `stop-all`, **Then** it completes promptly, signals as requested, and updates the store without waiting for the launch to finish.
2. **Given** a launch lock is held, **When** the waiting invocation is canceled, **Then** lock acquisition aborts promptly, reports the interruption, and does not perform an unsafe unlocked write.
3. **Given** two store instances in the same process share a configuration path, **When** they coordinate on the same launch, **Then** they do not self-deadlock and still enforce one launch at a time.
4. **Given** the platform or filesystem cannot provide advisory locking, **When** a launch starts, **Then** it proceeds with a loud warning naming the affected path and explaining that concurrent launches may race, matching the store-update degradation policy.
5. **Given** two CLI invocations or two programmatic runners attempt to launch the same store concurrently, **When** both pass the initial check, **Then** the second launch is refused with a clear typed refusal and no entry is overwritten.
6. **Given** a guarded launch fails or is interrupted, **When** the guard is released, **Then** a subsequent launch can acquire it and proceed.

---

### User Story 4 - Repeated runs and programmatic configuration behave predictably (Priority: P2)

A programmatic consumer or repeated launcher invocation runs the same runner more than once, uses programmatically constructed configuration, encounters transient store errors, cancels or times out during a launch delay, or supplies case-variant environment keys on Windows. Each run must be independent and must match the CLI's documented defaults and semantics.

**Why this priority**: The public API is intended for graphical and automated consumers that reuse runners. Stale state, missing defaults, or inconsistent env handling makes those consumers unreliable.

**Independent Test**: Reuse one launcher across a canceled run and a successful run, inject a transient store load failure followed by success, run with a deadline during a delay, construct configuration without explicit defaults, and exercise case-variant environment keys under Windows policy.

**Acceptance Scenarios**:

1. **Given** a previous run was canceled, **When** the same runner starts a fresh run, **Then** the new run resets per-run state, starts commands normally, and reports no stale skipped or failed entries or malformed wrapped errors.
2. **Given** a command failed its dependency in an earlier run, **When** the same runner executes a fresh successful run, **Then** the dependent command is not skipped because of the earlier run.
3. **Given** a launch is waiting on a delay and the context deadline expires, **When** the delay ends or is interrupted, **Then** the command is reported as not started/interrupted rather than failed, and the deadline cause is preserved.
4. **Given** the PID store failed to load once and a later reload succeeds, **When** a launch is requested, **Then** the transient load error is cleared and the launch proceeds; a genuinely corrupt store is still refused.
5. **Given** a programmatically constructed configuration leaves detach or health-check timing unset, **When** it is run through the public API, **Then** the same documented defaults as file-based configuration apply, environment placeholders are expanded once using the same contract as file-loaded configuration without double expansion, and the process runs detached by default.
6. **Given** Windows environment-key matching is case-insensitive and custom keys differ only by case, **When** the child environment is built, **Then** exactly one entry is produced and the last configured value wins; Unix retains case-sensitive keys.

---

### User Story 5 - CLI and configuration operations do not leak secrets or misclassify errors (Priority: P2)

An operator lists commands, edits configuration through remove operations, invokes CLI flags with ordinary whitespace variations, supplies unusual but valid YAML, or makes a usage mistake. Listing must show the file as written rather than resolved secrets; usage errors must be classified by meaning rather than message text; configuration edits must be cycle-safe and keep warnings accurate.

**Why this priority**: Exposed secrets are a security defect, misclassified exit codes break scripting, and cyclic or stale-warning configuration state can crash or mislead API/CLI consumers.

**Independent Test**: List a config containing a secret environment placeholder; exercise unknown flags, missing values, bad booleans, and operational errors whose text resembles usage errors; edit commands in temporary configs containing cycles, warnings, and quoted multi-document markers.

**Acceptance Scenarios**:

1. **Given** a configuration uses an environment placeholder in a command argument, **When** the operator runs `list`, **Then** the placeholder is shown as written and the resolved secret value never appears in output.
2. **Given** an unknown flag, a missing flag value, or an invalid boolean, **When** the CLI parses arguments, **Then** it exits with usage status 2 through the unified error path; an operational error whose message happens to begin with a usage-like phrase exits with status 1.
3. **Given** a global configuration flag fails to parse, **When** the CLI handles the failure, **Then** it reports the error through the unified path and exits with status 2.
4. **Given** `--depends_on " db"` or `--env "A=1, B=2"`, **When** the values are parsed, **Then** surrounding whitespace is trimmed consistently for single and comma-separated forms, producing dependency `db` and environment keys `A` and `B`; malformed environment keys are rejected clearly.
5. **Given** a hand-built cyclic configuration, **When** a cascade removal is requested, **Then** removal terminates with a clear error without panicking or overflowing the stack.
6. **Given** a configuration has a warning for a command that is removed, **When** the removal succeeds, **Then** that command's warning disappears while unrelated warnings remain.
7. **Given** a multi-line quoted scalar contains `---` at column zero, **When** the configuration is loaded, **Then** it is accepted as one document; genuine multi-document files remain rejected and a trailing separator remains tolerated.

---

### User Story 6 - Cross-platform termination and liveness match documented guarantees (Priority: P2)

Operators run the tool on Unix platforms without process start-time support and on Windows. The tool must still terminate its own attached commands on timeout or interruption, provide a real graceful window before forced tree termination on Windows, and detect process exit correctly even for unusual exit codes.

**Why this priority**: Platform-specific degradation must be safe and accurately documented; otherwise timeouts leave processes running, console services are hard-killed, or exited processes appear alive forever.

**Independent Test**: Inject a platform policy with no readable start time and exercise timeout/interruption launch teardown; exercise Windows graceful termination policy with a console-capable process tree; simulate a Windows process exiting with code 259.

**Acceptance Scenarios**:

1. **Given** a platform cannot read process start times, **When** a non-detached command launched by the tool times out or the run is interrupted, **Then** the command's leader and group are terminated and a one-time warning explains the reduced identity guarantee, while stop-path safety for foreign or unverified entries is unchanged.
2. **Given** a Windows process group was launched with a console, **When** graceful stop begins, **Then** the tool attempts the console control event before any hard kill, uses graceful tree termination as a fallback, and does not perform leader-only forced termination during the grace period.
3. **Given** the Windows grace period expires with processes still alive, **When** escalation occurs, **Then** the whole process tree is forcibly terminated and success is reported only after the tree is gone.
4. **Given** a Windows process exits with code 259, **When** its liveness is checked, **Then** it is reported gone rather than running indefinitely.
5. **Given** a detached Windows process has no console, **When** the operator stops it, **Then** documented best-effort graceful semantics apply and the limitation is stated in user documentation.

### Edge Cases

- A leader exits before a descendant that ignores the graceful signal; the descendant must still be found and stopped within the grace/escalation policy.
- The process group disappears between identity verification and signal delivery; the tool must report it gone and must not retry against a single raw PID.
- A PID is reused during the grace period, after a successful pinned termination, or between stop attempts; no reused process may be signaled and no replacement entry may be deleted.
- A tracked process exits immediately with success or with code 259 on Windows; status, pruning, and stop outcome must agree that it is gone.
- A long launch delay or an attached command is in progress when another operator runs `status` or `stop-all`.
- The launch lock wait is canceled or interrupted; no unlocked write or stale lock consequence may result.
- Advisory locking is unavailable at either store-update or launch time; both paths must use the same degradation policy.
- The store fails to load transiently and later becomes readable, versus remaining corrupt; the former must allow launch and the latter must refuse it.
- A deadline expires during a launch delay; it must be reported as an interruption/not-started condition, not as a command failure.
- A programmatic runner is reused after cancellation, dependency failure, or partial stop; no stale state may leak into the next run.
- An unverifiable live entry exists during status, launch, restart, or partial stop-all; it must remain visible/tracked and block unsafe launches.
- Environment keys differ only by case on Windows and contain spaces around comma-separated values.
- A configuration contains a cycle during API cascade removal, stale warnings for removed commands, a trailing document separator, or `---` inside a multi-line quoted scalar.
- A command argument uses an environment placeholder for a secret; `list` must never resolve or print the secret.
- An operational error message begins with wording that resembles a flag-parse usage error; classification must follow error type, not text.
- A detached Windows process lacks a console; graceful stop is best effort and must be documented without claiming a guaranteed graceful window.

## Requirements *(mandatory)*

### Functional Requirements

#### Process termination and identity

- **FR-001**: Stop operations MUST deliver graceful termination to the entire tracked process group, wait for exit through the full configured grace period, and escalate to forced group termination only after that grace period expires, never before it.
- **FR-002**: A stop MUST be reported as successful only after the entire process group has disappeared; when the leader exits but descendants remain, the tool MUST wait for the group within the remaining grace period and escalate when necessary.
- **FR-003**: If a process group still survives the forced-termination window, the tool MUST report the command as left untouched with an error and MUST keep its tracking entry.
- **FR-004**: After a group signal reports that the group no longer exists, the tool MUST treat it as gone and MUST NOT retry the signal against a single raw PID; no signal may be sent to a potentially reused PID through such a fallback.
- **FR-005**: Exit waiting and escalation MUST be identity-aware. If the tracked PID is reused during the grace period, the tool MUST treat the tracked instance as stopped or gone, MUST NOT signal the unrelated process, and MUST remove the tracked entry conditionally without deleting a replacement entry.
- **FR-006**: The process identity captured at launch MUST be the snapshot used for subsequent record updates and cleanup; these operations MUST NOT re-read identity or snapshot whatever entry happens to occupy the name at deletion time.
- **FR-007**: On platforms without reliable process start-time data, launch-time timeout and interruption of a command launched by the tool MUST still terminate that command's leader and group, with a one-time warning about the reduced identity guarantee. This fallback MUST NOT weaken stop-path safety for tracked foreign or unverified entries.
- **FR-008**: On Windows, graceful stop MUST attempt a console control event for launched process groups where a console is available, fall back to graceful tree termination, MUST NOT fall back to immediate leader-only forced termination during the grace period, and MUST escalate to forced whole-tree termination only after the grace period. The detached-process caveat MUST be documented.
- **FR-009**: Windows liveness checks MUST detect a process that has exited even if its exit code equals 259, rather than treating that code alone as proof that the process is still running.
- **FR-010**: `stop`, `stop-all`, and `-restart` MUST share the corrected termination behavior, while preserving `stop-all`'s reverse dependency ordering and parallel stopping within dependency levels.

#### Liveness, restart, and tracking

- **FR-011**: The tool MUST distinguish tracked-running, unverifiable-live, gone, and reused-PID states. `status` MUST render unverifiable-live distinctly, MUST prune only gone or reused entries, and MUST never delete an unverifiable live entry; a launch attempt MUST treat an unverifiable-live entry as still running and refuse with a resolution hint.
- **FR-012**: `-restart` MUST refuse to launch when any tracked process that was left untouched may still be alive. The refusal MUST name the affected commands, preserve their entries, exit non-zero, and provide an actionable resolution hint. Verified-gone and reused-PID entries MUST NOT block a normal restart.
- **FR-013**: Partial `stop-all` results MUST remove only stopped or gone names from in-memory tracking; names left untouched MUST remain tracked, and a fully successful stop MUST empty tracking as before.

#### Concurrency and locking

- **FR-014**: Launch serialization MUST use a lock distinct from short store-update locking so that a launch spanning delays, health checks, or long attached commands does not block `status`, `stop`, `stop-all`, or store updates.
- **FR-015**: The launch guard MUST still cover the full check-and-launch sequence so concurrent launches cannot both pass the check. Launch-lock acquisition MUST honor cancellation and abort promptly; multiple store instances for the same path within one process MUST not self-deadlock or rely on an instance-local lock-held flag.
- **FR-016**: When advisory locking is unavailable on the current platform or filesystem, launch locking MUST proceed with a loud warning that names the affected path and explains the possible concurrent race, using the same degradation policy as store updates.
- **FR-017**: Every launch entry point, including the CLI and the public programmatic runner, MUST enforce the shared running-check and cross-process launch guard, surface refusal as a clear typed error for programmatic consumers, and release the guard on failure or interruption.

#### Launcher and API state

- **FR-018**: Per-run launcher state, including skipped commands, failed commands, tracked PIDs, and interruption reporting, MUST be reset at the start of every run so one runner can execute multiple runs without leaking state from earlier runs; the documented reusability contract MUST match actual behavior.
- **FR-019**: Interruption errors MUST be well-formed; when no context error exists, no interrupted-run error wrapping a nonexistent cause may be produced.
- **FR-020**: When a context deadline expires during a launch delay, the command MUST be reported as not started or skipped under the interruption path rather than as a command failure, and the deadline cause MUST remain inspectable.
- **FR-021**: A successful reload of the PID store MUST clear a previously recorded transient load failure; a genuinely corrupt store MUST continue to refuse launches.
- **FR-022**: Programmatically constructed configurations passed to the public runner MUST receive the same defaults as file-loaded configurations, including detached execution and health-check timing defaults. Environment placeholders MUST be expanded exactly once when the runner accepts the configuration, using the same expander and contract as file-loaded configurations; callers pass raw values and MUST NOT pre-expand, and already-expanded values MUST NOT be expanded a second time.
- **FR-023**: Environment merging MUST normalize custom keys according to platform policy before merging. On Windows, case-variant custom keys MUST yield exactly one entry with the last configured value winning; Unix MUST preserve case-sensitive keys.
- **FR-024**: Cases that report a command as stopped, gone, left untouched, unverifiable, skipped, failed, or interrupted MUST use consistent terminology and success/failure semantics across CLI output, status display, and programmatic results.

#### CLI and configuration

- **FR-025**: `list` MUST present the configuration as written, preserving environment placeholders rather than resolving and printing their values, while continuing to render all columns and the documented detached default.
- **FR-026**: Usage errors MUST be identified by error type rather than by matching error-message prefixes. Flag-parse errors from all flag sets, including the global configuration flag, MUST route through the unified error path and exit with usage status 2; operational errors whose messages resemble usage wording MUST exit with status 1.
- **FR-027**: `--depends_on` and `--env` MUST handle surrounding whitespace consistently for single-value and comma-separated forms. Dependency names and environment keys/values MUST be trimmed, and malformed environment keys MUST produce a clear usage error.
- **FR-028**: Cascade removal on a cyclic configuration MUST terminate safely with a defined error outcome and MUST NOT recurse indefinitely or crash the host process.
- **FR-029**: Successful command removal MUST refresh configuration warnings so warnings tied to removed commands disappear while unrelated warnings remain; removal failure paths MUST remain unchanged.
- **FR-030**: Multi-document YAML detection MUST NOT treat `---` at column zero inside a multi-line quoted scalar as a document separator; valid single-document configurations MUST load, genuine multi-document files MUST remain rejected, and a trailing separator MUST remain tolerated.

#### Documentation and compatibility

- **FR-031**: User-facing and contributor documentation MUST accurately describe the corrected behavior: full grace-period waiting and escalation, complete group teardown, removed raw-PID fallback and residual window, restart refusal for left-untouched processes, unverifiable status display and pruning rules, degraded locking, `list` showing the file as written, exit-status classification, Windows stop semantics, and real platform identity guarantees.
- **FR-032**: Existing documented defaults and contracts MUST be preserved unless this specification changes them: detached execution defaults to true, shell execution defaults to false, exit status meanings remain 0/1/2, `stop-all` maintains reverse dependency order, legacy unverifiable entries remain protected, and `--force-unverified` continues to provide the explicit operator override.
- **FR-033**: Every defect identified as BUG-01 through BUG-25 in `.agents/to-do/BUGS.md` MUST be covered by this specification's requirements and acceptance scenarios, and must be considered complete only when its behavior, regression verification, and required documentation updates all pass.

### Key Entities *(include if feature involves data)*

- **Tracked process entry**: The record of a launched command, including its name, process identity, launch-time identity snapshot, and current liveness classification (tracked-running, unverifiable-live, gone, or reused).
- **Process group**: The leader process and all descendants created for a command; a stop is complete only when this entire group is gone.
- **Launch guard**: The cross-process serialization that spans the existing-process check and the launch, distinct from the short-lived record update lock.
- **Stop result**: The outcome of stopping a command: stopped, gone, left untouched, or error, with explicit success only for stopped/gone.
- **Liveness/status state**: The user-visible classification of a tracked entry and the pruning/launch-refusal decisions derived from it.
- **Configuration**: The YAML-described commands, their defaults, environment expansion behavior, warnings, and command dependency relationships.
- **Public runner**: The programmatic execution surface that launches, tracks, and stops commands and can be reused across runs.
- **Platform policy**: The documented identity verification, graceful termination, locking, and liveness behavior available on a given platform or filesystem.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: In every stop scenario, the tool reports success only when zero processes of the tracked group remain; no scenario reports a stopped command while a descendant survives.
- **SC-002**: Across reuse-during-grace, group-gone, restart, and escalation scenarios, zero signals reach a process whose PID/group was reused by an unrelated process.
- **SC-003**: Processes that exit within the configured grace period are stopped without forced termination, and forced escalation never occurs before the full grace period has elapsed.
- **SC-004**: One hundred percent of live unverifiable tracked entries are shown distinctly by `status`, retained in the store, and block a second launch; zero genuinely dead or reused entries remain after pruning.
- **SC-005**: `-restart` refuses one hundred percent of cases with any surviving left-untouched tracked process and preserves all affected entries, while verified-gone configurations restart normally.
- **SC-006**: `status` and `stop-all` invoked during a long launch delay or long attached command complete promptly without waiting for that launch to finish, with a target response within two seconds after invocation in the regression scenario.
- **SC-007**: A canceled pending launch-lock acquisition aborts promptly, within one second in the regression scenario, and performs no unsafe unlocked store update.
- **SC-008**: Environments without advisory locking still launch successfully with a warning that names the affected path, and launch locking and store updates follow the same degradation policy.
- **SC-009**: In concurrent CLI and programmatic launch attempts on the same store, at most one launch succeeds and zero tracking entries are overwritten; a failed or interrupted launch releases the guard for the next attempt.
- **SC-010**: Reusing one programmatic runner across a canceled run and a successful run produces a successful second run with the command actually started, no stale skips/failures, and no malformed interruption error.
- **SC-011**: A deadline that expires during a launch delay reports the command as not started/skipped with the deadline cause preserved and never as a command failure.
- **SC-012**: A transient store load failure followed by a successful reload allows launch; a corrupt store still refuses launch.
- **SC-013**: Programmatic configurations without explicit defaults match file-based defaults for detached execution and health-check timing, and case-variant Windows environment keys yield exactly one entry with the last configured value.
- **SC-014**: `list` output contains zero resolved secret values for environment placeholders and preserves the placeholders as written.
- **SC-015**: Usage inputs produce exit status 2 and operational inputs produce exit status 1 in one hundred percent of the specified classification scenarios, with zero reliance on message-prefix matching.
- **SC-016**: Whitespace-varied dependency and environment inputs produce the documented trimmed values, cyclic cascade removals terminate without panic, removed-command warnings disappear while unrelated warnings remain, and valid quoted `---` scalars load while genuine multi-document files remain rejected.
- **SC-017**: On every supported platform, launch, timeout/interrupt teardown, stop, status, and restart behave according to the documented guarantee for that platform; Windows console processes receive a graceful window before forced tree termination, and a process exiting with code 259 is reported gone.
- **SC-018**: All 25 defect scenarios in `.agents/to-do/BUGS.md` have passing acceptance checks, no acceptance checkbox remains unticked, and existing documented behaviors that are not changed by this specification continue to pass.

## Assumptions

- The scope is the 25 defects in the current `.agents/to-do/BUGS.md` only; items in `FEATURES.md` and `REFACTORING.md` are out of scope except where a bug fix requires a small structural adjustment to satisfy its behavior.
- The recommended policies in the defect descriptions are adopted unless noted here: launch locking degrades with a warning when unavailable; whitespace in dependency and environment values is trimmed and malformed environment keys are rejected; the programmatic runner is reusable; Windows graceful stop attempts a console control event with graceful tree fallback; Windows case-variant environment keys use last-write-wins; removal refreshes warnings; YAML document detection tolerates a trailing separator.
- Legacy PID entries without usable start-time identity remain valid inputs: they are classified as unverifiable, are protected from pruning and launches, and can be explicitly stopped only with the documented unverified override.
- The public API and CLI are expected to share the same defaults and safety checks; programmatically constructed configuration is normalized once and never double-expanded. Environment placeholders in programmatic configuration are expanded once by the runner when the configuration is accepted, using the same expander as file-loaded configuration, and callers supply raw (unexpanded) values.
- On Windows, detached processes may not have a console, so graceful stop is best effort and forced tree termination after the grace period remains the guarantee.
- Platforms that can reliably expose process-instance identity should use it; platforms that cannot must retain the documented reduced guarantee while still terminating commands they launched themselves.
- Existing supported platforms, runtime baseline, external dependencies, and documented defaults remain unchanged; no new user-facing feature or new runtime dependency is introduced.
- Delivery quality follows the repository's established definition of done: regression checks for each acceptance item, concurrency-safe behavior, cross-platform compatibility on supported targets, and documentation updates wherever behavior changes.

## Defect Coverage Traceability

The table maps every defect in `.agents/to-do/BUGS.md` to the requirements and user story that validate it.

| Defect | Theme | Requirements | User story |
|--------|-------|--------------|------------|
| BUG-01 | Graceful stop waits and escalates after the grace period | FR-001, FR-002, FR-010, FR-031 | US1 |
| BUG-02 | No raw-PID fallback after group disappearance | FR-004, FR-031 | US1 |
| BUG-03 | Whole-group stop and honest success reporting | FR-002, FR-003, FR-010 | US1 |
| BUG-04 | PID reuse during grace does not cause false failure | FR-005 | US1 |
| BUG-05 | Launch-time identity snapshot used consistently | FR-006 | US1 |
| BUG-06 | Restart refuses to launch over left-untouched processes | FR-012, FR-031 | US2 |
| BUG-07 | Unverifiable liveness distinct from not running | FR-011, FR-031 | US2 |
| BUG-08 | Launch lock does not block stop/status and is cancellable | FR-014, FR-015 | US3 |
| BUG-09 | Consistent degraded mode when advisory locking is unavailable | FR-016, FR-031 | US3 |
| BUG-10 | Safe fallback when start-time identity is unavailable | FR-007, FR-031 | US6 |
| BUG-11 | Per-run state reset and well-formed interruption errors | FR-018, FR-019 | US4 |
| BUG-12 | Successful reload clears transient store failure | FR-021 | US4 |
| BUG-13 | Partial stop-all retains untouched in-memory tracking | FR-013 | US2 |
| BUG-14 | Deadline during delay classified as interruption | FR-020 | US4 |
| BUG-15 | Case-insensitive Windows environment normalization | FR-023 | US4 |
| BUG-16 | Programmatic runner applies documented defaults | FR-022 | US4 |
| BUG-17 | Shared double-launch guard for CLI and programmatic runner | FR-017 | US3 |
| BUG-18 | List shows placeholders and never resolves secrets | FR-025, FR-031 | US5 |
| BUG-19 | Type-based usage-error classification and unified exit path | FR-026, FR-031 | US5 |
| BUG-20 | Consistent whitespace handling for dependencies and environment flags | FR-027, FR-031 | US5 |
| BUG-21 | Cycle-safe cascade removal | FR-028 | US5 |
| BUG-22 | Warnings refresh after command removal | FR-029 | US5 |
| BUG-23 | YAML separators inside quoted scalars are not document splits | FR-030 | US5 |
| BUG-24 | Windows graceful stop and whole-tree escalation | FR-008, FR-031 | US6 |
| BUG-25 | Windows process exit code 259 detected as gone | FR-009 | US6 |
