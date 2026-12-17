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
- `stop-all` — stop all tracked commands in topological order. When no process is tracked, it reports that there is nothing to stop

## Files
- `internal/launcher/pidstore.go` — atomic JSON store
- `internal/launcher/sysproc_linux.go` — Setsid, process group signals
- `internal/launcher/sysproc_darwin.go` — zombie detection via the kernel process table
- `internal/launcher/sysproc_otherunix.go` — zombie detection fallback (not supported, a zombie counts as running)
