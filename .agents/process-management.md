# Process Management

## PIDStore
Tracks detached processes in `config.yaml.pids.json` for later stopping.

## Commands
- `stop -name X` — gracefully stop a detached command (SIGTERM → 10s → SIGKILL)
- `stop-all` — stop all tracked commands in topological order

## Files
- `internal/launcher/pidstore.go` — atomic JSON store
- `internal/launcher/sysproc_linux.go` — Setsid, process group signals
