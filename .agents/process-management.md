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
- `stop -name X` — gracefully stop a detached command (SIGTERM → 10s → SIGKILL). A command that is not tracked is reported as a warning and the invocation ends successfully
- `stop -name X -force-unverified` — also signal a process whose identity cannot be verified, after a loud warning
- `stop-all` — stop all tracked commands in reverse dependency order (a command is stopped before the commands it depends on). When no process is tracked, it reports that there is nothing to stop

## Process identity
Every entry of the PID file records the start time of its process. Before a
signal, the store compares that start time with the one the process currently
owning the PID reports:

| State | Action | Report |
|-------|--------|--------|
| Identity matches | SIGTERM → SIGKILL, entry removed | `command "x" stopped` on standard output |
| PID reused by another process | The entry is removed, nothing is signaled | warning, command reported as not stopped |
| Start time unknown (entry written by an older version) | Nothing is signaled, the entry stays | warning, command reported as not stopped |
| Process already gone | The entry is removed | informational log, no success line |

A process that was left untouched is never reported as stopped: `stop` prints
no success line and `stop-all` reports how many of the tracked commands were
not stopped. The `--force-unverified` flag and the `StopUnverified` method of
the API are the only way to signal an unverifiable process, and they warn
before the signal.

## Files
- `internal/launcher/pidstore.go` — atomic JSON store
- `internal/launcher/sysproc_unix.go` — Unix process-group signal helpers (Setsid, pgid management); zombie detection is handled by platform-specific files
- `internal/launcher/sysproc_linux.go` — Linux-specific: `isZombie` detection via `/proc` only; does NOT contain process-group management or Setsid
- `internal/launcher/sysproc_darwin.go` — Darwin-specific: `isZombie` detection via `unix.SysctlKinfoProc("kern.proc.pid.<pid>")` only; does NOT use kqueue/ or contain process-group management
- `internal/launcher/sysproc_windows.go` — Windows-specific: process-group management via `CREATE_NEW_PROCESS_GROUP`/`DETACHED_PROCESS`, tree kill via `taskkill /T`; does NOT use `SetConsoleCtrlHandler`
