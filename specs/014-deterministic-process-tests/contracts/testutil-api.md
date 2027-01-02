# Contract: `internal/testutil` helper API

Audience: contributors/AI agents writing launcher, CLI, or cmd process tests.
Everything here is internal to the module; nothing is exported via `api/`.

## Package surface (Go, indicative signatures)

```go
// StartTrappedProcess starts cmd as a child process whose script installs a signal
// trap and then creates ReadyFile. It returns only after the marker exists.
// Fails the test after opts.Timeout (default 10s, context-cancellable).
func StartTrappedProcess(t *testing.T, script string, opts ...Option) *TrappedProcess

type Option func(*config)

// WithTimeout sets the readiness-marker wait bound (default 10s).
func WithTimeout(d time.Duration) Option
// WithContext binds readiness wait and child lifetime to ctx.
func WithContext(ctx context.Context) Option

type TrappedProcess struct { /* PID, PGID, ReadyFile; see data-model.md */ }

// PID-scoped assertions — never name/pattern based (FR-002).
func (p *TrappedProcess) Alive() bool
func (p *TrappedProcess) WaitForGone(t *testing.T)      // poll to observable exit
func (p *TrappedProcess) Kill()                         // SIGKILL to exactly this PID/group
// Wait for an arbitrary ready-file (e.g., trap-less helpers).
func WaitForReadyFile(t *testing.T, path string, timeout time.Duration)
// Wait for a PID-scoped store entry to appear/absent (observable store state).
func WaitForStoreEntry(t *testing.T, pidStorePath, name string) int
func AssertStoreEntryAbsent(t *testing.T, pidStorePath, name string)
```

## Usage contract

1. Build the child script; the helper wraps it so the trap is installed BEFORE the
   ready-file is created.
2. Start; do not signal, probe, or assert until `StartTrappedProcess` returns.
3. Assert/signal only through the returned PID/PGID.
4. Do not call `Kill` manually except in escalation scenarios; `t.Cleanup` owns it.
5. Never use `pkill -f`, `pgrep`, or fixed sleeps — `make lint`-adjacent review and
   SC-002's repo-wide search treat them as defects.

## Prohibitions (enforced by review + repo search)

- No global name/pattern process matching in any test (FR-002).
- No fixed sleeps for readiness/signal/teardown synchronization (FR-003).
- No duplicated helper bodies; extend `internal/testutil` instead (FR-004).
