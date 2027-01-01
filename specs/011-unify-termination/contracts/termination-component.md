# Contract: Unified Termination Component (internal, Go)

The project's user-facing contracts (CLI flags, YAML schema, `api/` package)
are unchanged by this behavior-preserving refactor; the contract defined here
is the internal Go surface that all three termination call sites must share.

## Component contract (`internal/launcher/terminate.go`)

```go
// terminateTree tears down the process tree rooted at entry using the single
// termination protocol: verify identity → SIGTERM to the group → grace
// period → verified group SIGKILL → await group teardown. All timing and
// escalation policy lives here; platform backends only signal and answer
// liveness queries. [This doc comment is the single documentation site
// required by FR-007.]
func terminateTree(ctx context.Context, req terminationRequest) terminationOutcome
```

**Guarantees:**

1. No signal is ever sent to a PID whose identity cannot be re-verified
   (except on platforms without identity support, which proceed after a
   one-time warning).
2. At most one SIGTERM and one verified SIGKILL per invocation.
3. Returns only after the group is gone, the teardown deadline (2 s) expired,
   or the identity was withheld — no background goroutines outlive the call.
4. Honors `ctx` cancellation where a wait is in progress; a signal already
   delivered is never "unsent".
5. Observable behavior (messages, exit codes, residual window) identical to
   the pre-refactor implementations, pinned by the BUG-01…BUG-05 / BUG-24
   regression tests.

**Call sites:** `Launcher.waitForCommand`, `Launcher.runHealthCheck`,
`PIDStore.Stop` (and `StopAll` via `Stop`). No other code may call the
platform primitives for termination directly (enforced by review; primitives
stay unexported and package-local).

## Platform backend contract (`sysproc_*.go`, `procid_*.go`)

A platform backend MUST implement exactly these primitives and MUST NOT
embed policy (no sleeps, no retries, no grace decisions, no escalation):

| Primitive | Contract |
|---|---|
| `signalGroup(pid, sig)` | signal the entire group; `os.ErrProcessDone` if the group no longer exists; never signals a bare PID |
| `forceKillGroup(pid)` | unconditional group kill (Windows: forced tree kill via the existing ops abstraction); fire-and-forget, caller owns waiting |
| `processGroupAlive(pid)` | liveness of any non-zombie group member |
| `processGone(pid)` | liveness of the specific leader PID |

A backend implementing these four inherits the full protocol without
protocol-level tests of its own (FR-003, User Story 2).

## CLI behavior contract (unchanged, re-verified)

- `stop` of a PID that is not running or whose identity mismatches: existing
  "not running / identity mismatch" result, byte-identical.
- Grace semantics per README residual-window table remain accurate.
- Exit codes and stderr/stdout messages unchanged (SC-004).
