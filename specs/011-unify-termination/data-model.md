# Data Model: Unify Process-Tree Termination (REF-01)

This feature adds no persistent data. The PID store schema
(`trackedProcess` JSON: `pid`, `start_time`, plus identity fields) is
unchanged. The model below describes the runtime entities of the unified
termination component.

## Entities

### TerminationRequest (runtime struct, unexported)

| Field | Type | Source | Validation / Rules |
|---|---|---|---|
| Name | `string` | command name from config or stop argument | used in log attributes only |
| Entry | `trackedProcess` | PID store or launch-time registration | carries `PID` + identity (`StartTime`) |
| Grace | `time.Duration` | `terminationGrace`, `healthCheckProbeGrace` (2 s), or `StopOptions.GracePeriod` | zero/unset ⇒ escalate immediately after SIGTERM (documented behavior) |
| Caller | launch-timeout / health-check-failure / explicit stop | call site | selects log message; does not alter protocol |
| Done | `<-chan error`, optional | launch path only (`exec.Cmd` wait goroutine) | present ⇒ reap leader via channel; absent ⇒ poll-only (stop path) |

### PlatformPrimitives (unexported function set provided by build-tagged files)

| Primitive | Signature | Semantics |
|---|---|---|
| signalGroup | `func(pid int, sig syscall.Signal) error` | send signal to the whole group; `os.ErrProcessDone` when the group is gone; never falls back to signaling the single PID |
| forceKillGroup | `func(pid int) error` | SIGKILL (Unix) / forced tree kill (Windows); caller owns the wait |
| groupAlive | `func(pid int) bool` | true while any non-zombie member remains in the group |
| processGone | `func(pid int) bool` | true when the specific leader PID is no longer running |

Identity primitives (`openProcessHandle`, `processHandle.confirmed`,
`processStartTime`, `confirmIdentity`) are consumed by the shared layer and
keep their current shape (out of scope per spec assumptions).

### TerminationProtocol (state machine owned by `terminate.go`)

```text
VERIFY ──(identity confirmed or fallback+warn)──▶ SIGTERM(group)
   │                                              │
   │ (mismatch/reused)                            grace period
   ▼                                              ▼
NO-OP (reap leader only, if launch path)      leader exited? ──▶ AWAIT_CHILDREN
                                                 │ no
                                                 ▼
                                            VERIFIED_SIGKILL(group)
                                                 │
                                                 ▼
                                            AWAIT_TEARDOWN (≤2 s, 10 ms poll)
                                                 │
                                                 ▼
                                              DONE
```

**State transitions and rules** (all in the platform-independent layer):

1. **VERIFY**: re-check identity of `Entry`. On mismatch/reused-PID: no signal
   is sent; launch path reaps an already-exited leader, stop path returns the
   existing "not running / identity mismatch" result. On platforms without
   identity verification: proceed with a one-time structured warning (BUG-10).
2. **SIGTERM**: `signalGroup(pid, SIGTERM)` after verification. Withheld
   signal exits as NO-OP.
3. **GRACE**: wait up to `Grace` for leader exit (channel mode) and for the
   group to empty (poll). Grace 0 ⇒ escalate immediately.
4. **VERIFIED_SIGKILL**: re-verify identity, then exactly one
   `forceKillGroup`. If the group is already gone: no-op, no error surfaced.
5. **AWAIT_TEARDOWN**: poll `groupAlive` until false or 2 s deadline;
   policy-free backends never decide timing.

## Validation Rules (from spec requirements)

- FR-002: the ordered procedure above is implemented once and only once.
- FR-006: no fixed delivery-vs-exit conflation wait; exactly one verified
  SIGKILL; pinned-handle fast path preserved.
- FR-008: log messages ("command terminated", "health check terminated",
  stop-path messages), exit codes and residual-window timings are byte-stable.

## Relationships

```text
Launcher ──┐
runHealthCheck ──┤──▶ terminateTree() ──▶ PlatformPrimitives (sysproc_*.go)
PIDStore.Stop ──┘            │
                             └──▶ Identity primitives (procid_*.go)
PIDStore ──owns──▶ trackedProcess (persisted JSON, schema unchanged)
```
