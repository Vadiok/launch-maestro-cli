# Process Management

## PIDStore
Tracks detached processes in `config.yaml.pids.json` for later stopping.

The file is read as raw JSON entries, so a file that holds the JSON value
`null`, or an entry whose value is `null`, is recognized as unusable. Such a
file contributes no tracking data of its own: the entries without a process
identity are dropped, the remaining entries of the file are loaded, and a
warning naming the file is logged on standard error. The processes the store
already knows are kept, so that an unusable file never costs it a tracked
process. The file is repaired when the store is written (recording or removing
a process); reading it never modifies it.

A file that is not valid JSON, or not a JSON object, is an explicit error.
The file is left untouched, so that the processes it tracks are not
orphaned.

## Commands
- `stop -name X` — gracefully stop a detached command: the whole tracked
  process group first receives one verified graceful group signal (SIGTERM
  on Unix; a console control event where a console is attached, then
  `taskkill /T` without `/F` on Windows), the tool waits for the whole
  process group (on Windows: the whole process tree, leader and
  descendants) to disappear within the stop grace period (10 s by
  default), and only after that escalates to a verified forced group
  signal (`SIGKILL` on Unix; `taskkill /T /F` on Windows). A command is
  reported as stopped only after the whole process group is gone; a
  command that still has live processes after the forced window is left
  untouched (error returned, entry kept). A command that is not tracked
  is reported as a warning and the invocation ends successfully.
- `stop -name X -force-unverified` — also signal a process whose identity
  cannot be verified, after a loud warning
- `stop-all` — stop all tracked commands in reverse dependency order (a
  command is stopped before the commands it depends on). When no process
  is tracked, it reports that there is nothing to stop

## Process identity
Every entry of the PID file records the start time of its process: the
start time captured once at launch. `Put` stores the entry as given,
so the stored start time is not re-read; `Delete` removes the entry
only when it still identifies the same process as the given
snapshot. Before a group signal, the store re-checks the identity:
it compares the start time of the process that currently owns the
PID with the snapshot, so a PID that was reused by an unrelated
process is never signaled.

| Liveness state | Condition | Stop action | Status display | Pruning |
|---------------|-----------|--------------|----------------|---------|
| tracked | PID alive and start time matches | proceed with the stop sequence (graceful group signal, grace wait, forced escalation after grace) | `running` | no |
| unverifiable | start time unknown (entry written by an older version) or unreadable, process alive | nothing is signaled unless `--force-unverified` is given; the entry stays | `unverifiable` | no |
| gone | the tracked process no longer exists | the entry is removed; the command is reported as already stopped | not shown (pruned) | yes |
| reused | the PID is owned by an unrelated process | the entry is removed; nothing is signaled | not shown (pruned) | yes |

The stop sequence for a tracked entry is:

1. Confirm the identity of the tracked entry. Reused or gone removes
   the entry and reports the command as already stopped; unverifiable
   without the override is left untouched.
2. Send one verified graceful group signal (`SIGTERM` group on Unix;
   console control event plus `taskkill /T` on Windows). A missing
   process group is reported as already stopped; no raw-PID fallback
   exists.
3. Wait for the whole tracked process group to disappear within the
   stop grace period (on Windows: the whole process tree — the leader
   and all of its descendants, checked with a toolhelp process snapshot);
   the tracked instance counts as complete when its
   identity was reused or the whole process group is gone.
4. On grace expiry, re-verify the identity, then send the verified
   forced group signal (`SIGKILL` group on Unix; `taskkill /T /F` on
   Windows) and wait a bounded forced window.
5. Success is reported only after the whole process group is gone. A
   command that survives the forced window is left untouched: an error
   is returned and its entry is kept.

A process that was left untouched is never reported as stopped: `stop`
prints no success line and `stop-all` reports how many of the tracked
commands were not stopped. The `--force-unverified` flag and the
`StopUnverified` method of the API are the only way to signal an
unverifiable process, and they warn before the signal.

A launch (CLI or API runner) refuses while any tracked or unverifiable
command is active; the refusal names the commands and gives hints:
`stop-all`, then one hint per command (`stop <name>` for a tracked
command, `stop <name> --force-unverified` for an unverifiable one).
A `-restart` first stops the tracked commands and refuses when any
left-untouched command may still be alive; the affected entries are
preserved.

## Lock model
Two advisory locks exist, derived from the pid store path (the pid
store file path is `<config>.pids.json`):

- Store update lock: `<store>.lock` (`<config>.pids.json.lock`). It
  serializes the short read-modify-write of the store (update, put,
  delete, prune). When it cannot be taken, a warning naming the store
  path is logged and the write proceeds without the lock.
- Launch lock: `<store>.launch.lock` (`<config>.pids.json.launch.lock`).
  It is acquired with a context-aware, non-blocking poll and held across
  the launch guard (store reload, running-command check, optional
  restart stop and launch). When it cannot be taken, a loud warning
  naming the lock path is logged and the launch proceeds without the
  lock (degraded mode).
- There is no in-process "lock held" flag: two `PIDStore` instances for
  the same path serialize through the launch lock file, so they do not
  self-deadlock. Stop operations use only the store update lock, for
  their conditional store updates.

When advisory locking is unavailable on the current platform or
filesystem, both the store update and the launch use the same degraded
policy: a loud warning naming the affected path, and launch/store
updates proceed with the caveat that concurrent invocations may
race.

## Files
- `internal/launcher/terminate.go` — the single termination protocol shared by the launch, health-check and stop paths: identity verification, group signals, grace wait, verified escalation and teardown wait (all timing and escalation policy lives here)
- `internal/launcher/pidstore.go` — atomic JSON store
- `internal/launcher/sysproc_unix.go` — Unix process-group signal helpers (Setsid, pgid management); zombie detection is handled by platform-specific files
- `internal/launcher/sysproc_linux.go` — Linux-specific: `isZombie` detection via `/proc` only; does NOT contain process-group management or Setsid
- `internal/launcher/sysproc_darwin.go` — Darwin-specific: `isZombie` detection via `unix.SysctlKinfoProc("kern.proc.pid.<pid>")` only; does NOT use kqueue/ or contain process-group management
- `internal/launcher/sysproc_windows.go` — Windows-specific: process-group management via `CREATE_NEW_PROCESS_GROUP`/`DETACHED_PROCESS`, tree kill via `taskkill /T`, whole-tree liveness via a toolhelp process snapshot (leader and descendants); injectable `windowsProcessOps` seams for tests; does NOT use `SetConsoleCtrlHandler`
