# Feature Specification: Fix Launch Maestro Bugs

## Feature Description

Fix all bugs documented in `.agents/to-do/BUGS.md` to ensure the Launch Maestro CLI correctly manages parallel command execution without orphaned processes, signal leaks, data exposure, or incorrect status reporting.

## Short Name

fix-launch-maestro-bugs

## User Scenarios

### Scenario 1: Stopping tracked processes without affecting unrelated processes

A user launches commands with Launch Maestro. Some time later, an unrelated process starts and reuses a PID that Launch Maestro previously tracked. When the user runs `stop-all`, the tool must stop only the tracked processes and must not send signals to the unrelated process that now owns a recycled PID.

### Scenario 2: Concurrent launches do not orphan processes

Two users (or two automated processes) launch the same configuration at nearly the same time. The second launch must be refused, and the first launch's processes must remain fully tracked and manageable. Neither launch may overwrite the other's PID records or leave processes untracked.

### Scenario 3: Timeout and interrupt kill entire process groups

A command launched by Launch Maestro spawns background child processes. When the command times out or the user interrupts the tool with Ctrl+C, all processes in the command's group (including children that ignore SIGTERM) must be terminated, not just the group leader.

### Scenario 4: Ctrl+C during stop-all stops promptly

A user runs `stop-all` on a configuration with many dependent commands. If the user presses Ctrl+C while stop-all is waiting for processes to exit, the tool must stop promptly and report the interruption clearly, rather than ignoring the signal or exiting silently.

### Scenario 5: Secrets do not appear in default-level logs

A user passes sensitive values (tokens, passwords) as command-line arguments. These values must not appear in Info-level log output. Full command-line details must only be available at Debug level.

### Scenario 6: Stop-all reports accurate status

A user runs `stop-all`. If all tracked processes have already exited, the tool reports that nothing needed stopping (rather than claiming it stopped processes). If some processes were already gone and others were stopped, the tool reports the accurate partial status.

### Scenario 7: Non-ASCII command names display correctly

A user configures commands with non-ASCII names (e.g., Cyrillic, CJK characters). The `list` command's table output must align correctly for these names, just as it does for ASCII names.

### Scenario 8: -restart flag with a subcommand is not silently ignored

A user runs `launch-maestro-cli -restart list` (or any subcommand with `-restart`). The tool must reject this combination with a clear usage error rather than silently accepting and ignoring the `-restart` flag.

### Scenario 9: Failed AddCommand does not mutate configuration state

A user attempts to add a command that fails validation (e.g., duplicate name, invalid dependency). The configuration must remain completely unchanged, including its warnings list, as if the add attempt never happened.

## Functional Requirements

1. **Safe process termination**: When stopping tracked processes, the tool must re-verify process identity before sending any group-level signals, ensuring signals never reach unrelated processes that have recycled a tracked PID.

2. **Atomic launch check**: Checking whether a configuration is already running and launching it must happen under a single inter-process lock, so concurrent launches cannot both pass the check and overwrite each other's PID records.

3. **Complete process group termination**: On timeout or interruption, all processes in a command's group must receive SIGKILL (or equivalent tree termination on Windows) after the grace period, including children that ignore SIGTERM.

4. **Interruptible stop-all**: A canceled context during `stop-all` must abort the wait promptly and return an interruption error, so Ctrl+C is respected during multi-command shutdown.

5. **Secret-free default logs**: Info-level log entries must never contain argument values or full command lines. Full command-line details must only be available at Debug level.

6. **Accurate stop-all reporting**: `stop-all` must report accurately whether processes were actually stopped, already gone, or left untouched, without claiming "all commands stopped" when nothing was stopped.

7. **Aligned table output**: Command table output must compute column widths using character count (not byte count) so non-ASCII names align correctly with ASCII output unchanged.

8. **Reject -restart with subcommands**: Using `-restart` together with an explicit subcommand must produce a clear usage error rather than being silently ignored.

9. **Failed add leaves config unchanged**: A failed `AddCommand` must leave the configuration fully unchanged, including its warnings list, so failed adds have no observable side effects.

10. **Documentation consistency**: User-facing documentation (README, AGENTS.md) must accurately describe the actual behavior, including duration parsing, environment variable expansion, signal handling, exit codes, and restart behavior.

## Success Criteria

1. No tracked process is ever signaled after its PID has been reused by an unrelated process.
2. Concurrent launches of the same configuration never result in orphaned or untracked processes.
3. On command timeout or interruption, every process in the command's group is terminated, including children that ignore SIGTERM.
4. Ctrl+C during `stop-all` aborts the operation promptly with a clear error message and non-zero exit code.
5. Info-level logs never contain command argument values or full command lines under default logging configuration.
6. `stop-all` reports "nothing to stop" when all tracked processes have already exited, and accurately reports partial stops.
7. Command tables with non-ASCII names display with correct column alignment; ASCII output is byte-for-byte unchanged.
8. `launch-maestro-cli -restart <subcommand>` produces a clear usage error.
9. A failed `AddCommand` leaves `Commands` and `Warnings` identical to their pre-call values.
10. `make test`, `make lint`, `go test -race ./...`, and cross-compilation for Windows and macOS all pass.

## Key Entities

- **Command**: A user-defined executable to launch, with name, command, arguments, environment, working directory, delay, timeout, dependencies, and detach setting.
- **Configuration**: A YAML file listing commands to launch together.
- **PID store**: A record of running processes tracked by Launch Maestro, including PID and start time for identity verification.
- **Process group**: The set of processes (including children) belonging to a launched command.
- **Log entry**: A structured log record at Info or Debug level describing tool operation.

## Assumptions

- The tool continues to operate as a CLI invoked from the command line.
- Configuration remains YAML-based.
- Default logging level remains Info; Debug level is opt-in.
- Exit code 0 means success; exit code 1 means an operational error; exit code 2 means a usage error.
- The fix covers all 14 bugs enumerated in BUGS.md.
- For BUG-05 (inter-process launch lock), the existing PID store lock is reused rather than introducing a dedicated launch lock file, since user-facing outcomes are identical either way.
- For BUG-08 (stop-all all-gone wording), the tool prints "nothing to stop, all tracked processes already exited" when all tracked processes have already exited.
- For BUG-14 (table alignment), rune-count-based width computation is sufficient; full-width character handling (e.g., go-runewidth) is optional and not required for correct behavior.

## NEEDS CLARIFICATION

None remaining — all clarification questions resolved.