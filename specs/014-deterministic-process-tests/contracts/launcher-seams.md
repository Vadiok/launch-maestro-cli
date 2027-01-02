# Contract: `internal/launcher` injection seams

Audience: tests for stop/termination and lock behavior. All seams follow the existing
constructor-option convention (`WithStartTimeRecheck`, `WithGroupAlive`) per
constitution principle V. Defaults are the real platform implementations, so
production behavior is unchanged (FR-009).

## Group liveness (existing seam, formalized)

```go
// PIDStore (internal/launcher/pidstore.go) — existing:
func WithGroupAlive(alive func(pid int) bool) PIDStoreOption
// TerminateOptions (internal/launcher/terminate.go) — existing groupAlive field,
// default processGroupAlive (platform build-tagged).
```

Injected behavior: "group still alive after SIGTERM" ⇒ escalation-to-force-kill branch
runs and is asserted without a stubborn real process (FR-005a, FR-006 rows).

## Lock acquisition (new option over existing field)

```go
// New: exported option wiring PIDStore.lockFile (default acquireFileLock).
func WithLockAcquisition(
    acquire func(ctx context.Context, path string) (*os.File, error),
) PIDStoreOption
```

Injected behavior (FR-005b):
- `acquire` returns an error ⇒ degraded path: warn-and-continue (launch) — asserted
  via captured logger.
- `acquire` honors a cancelled `ctx` ⇒ returns `ctx.Err()` ⇒ interrupted prompt/abort
  path asserted deterministically.

## Scope guarantees

- Seams are internal/test-facing; nothing new is re-exported through `api/`.
- Default behavior identical to pre-change code (regression suites must stay green,
  FR-009).
- Seams are documented for contributors in `.agents/testing-standards.md` (FR-008).
