# Data Model: Deterministic Process-Test Infrastructure

This feature adds no persisted production data. The model below covers the test-only
entities introduced or clarified by the spec (`internal/testutil`) and the launcher
seam structures they exercise.

## Entities

### TrappedProcess (testutil)

Handle to a test-owned child process whose signal trap is installed before the test
may interact with it.

| Field | Type | Rules |
|-------|------|-------|
| PID | `int` | Assigned by the OS at spawn; the ONLY key used for any signal or liveness probe (FR-002). |
| PGID | `int` (unix) | Process-group id used by group-liveness checks and group teardown; equals PID for group leaders. |
| ReadyFile | `string` | Absolute path under `t.TempDir()`; created by the child strictly AFTER `trap` installation; unique per test. |
| Cleanup | `func()` | Registered via `t.Cleanup`; kills exactly `PID` (and its group) even on assertion failure (FR-010). |

Lifecycle: `spawn → trap installed → ReadyFile created → (test signals/asserts) → killed by PID → reaped`.
Validation: the helper MUST fail the test if `ReadyFile` does not appear within the
timeout (default 10s, option-overridable, context-cancellable) with PID, command, and
path in the message (FR-001).

### ReadyFile / readiness marker

Observable file proving trap installation. State machine (implicit):
`absent → created`. A test may pass the "signal the process" stage only in state
`created`. Absence at timeout is a hard test failure, never a hang or skip.

### PID-scoped assertion

A check bound to one PID: `Alive(pid)`, `Gone(pid)` (poll to observable exit),
`ExitedWith(pid, code)`. Invariants: never constructed from a name/command-line
pattern; never targets a PID the test did not create.

### Group-liveness seam (existing, `internal/launcher`)

`groupAlive func(pid int) bool` — option-injectable on `PIDStore` (`WithGroupAlive`)
and part of `TerminateOptions`. Default: platform `processGroupAlive`.
Injected value `"always alive after SIGTERM"` drives the escalation-to-force-kill
branch deterministically.

### Lock-acquisition seam (new option, existing field)

`lockFile func(ctx context.Context, path string) (*os.File, error)` on `PIDStore`,
now settable via an exported option (default `acquireFileLock`). Injection points:
`acquire error` → degraded warn-and-continue path; `ctx cancellation` →
interrupted/prompt-abort path.

### Termination matrix (test data)

Table rows, each: `{trap: yes/no, exitWithinGrace: yes/no, groupTearsDown: yes/no,
expectEscalation: yes/no, expectStoreRemoved: yes/no}` plus lock-failure rows.
Expected outcome per row is an observable condition (exit code, PID gone, store
entry absent), never a timing assumption.

## Relationships

- `TrappedProcess` 1—0..1 `ReadyFile` (created once, after trap).
- `Termination matrix` rows consume `TrappedProcess` instances and both seams.
- `PIDStore` *options* wire both seams; tests never mutate production state directly.

## State transitions worth pinning in tests

- Escalation: SIGTERM → grace poll (`groupAlive`) → still alive → SIGKILL →
  `Gone(pid)` (terminate.go escalation branch).
- Lock failure: `lockFile` error → warn-and-continue (launch) / prompt abort (stop);
  cancelled ctx → ctx.Err() surfaced.
