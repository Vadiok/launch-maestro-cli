# Public API Contract — `api/`

Public Go surface of `github.com/vadiok/launch-maestro-cli/api`. The CLI contract is in `contracts/cli.md`. Changes are additive only: no existing exported signature changes (constitution VIII; no MAJOR bump required).

## Configuration types and editing

| Export | Contract |
|---|---|
| `Config`, `Command`, `StringOrList`, `DelaySeconds`, `TimeoutSeconds`, `HealthCheck` | Type aliases to `internal/config` (unchanged). |
| `LoadConfig(path)` | Reads YAML, validates, expands env placeholders once, applies defaults (`detach: true`, health-check interval 1s / timeout 10s). Returned config is marked env-resolved so passing it to `NewRunner` does not expand a second time. |
| `LoadConfigRaw(path)` | Reads/validates YAML without env expansion or defaults; preserves placeholders for editing. Passing the result to `NewRunner` expands placeholders once and applies defaults there. |
| `NewConfig()` | Empty config (raw, unresolved). |
| `SaveConfig(cfg, path)` | Atomic temp-file + rename write, `0600`; unchanged. |
| `Validate(cfg)` | Validates commands/dependencies; unchanged. |
| `Order(cfg)` | Topological command order; unchanged. |
| `AddCommand(cfg, cmd)` | Appends + validates; on failure Commands and Warnings unchanged; on success warnings refreshed; unchanged. |
| `RemoveCommand(cfg, name, cascade)` | Non-cascade with dependents → existing error, no mutation. Cascade on cyclic config terminates safely with a defined error (no infinite recursion/panic) and leaves Commands+Warnings unchanged. Successful removal refreshes warnings (removed command's warnings disappear, unrelated warnings remain). |

## Runner construction

```go
func NewRunner(cfg *Config, opts ...RunnerOption) *Runner
```

- Copies `cfg` (deep copy of Commands, Args, Env, DependsOn, Detach, HealthCheck, Warnings; preserves the env-resolved marker). The caller's config is not mutated.
- Applies defaults equivalent to file loading (`Detach == nil` → true; health-check interval 1s / timeout 10s; empty Env map) and expands environment placeholders exactly once at acceptance using the same expander/contract as `Load` (`$VAR`, `${VAR}`, `${VAR:-default}`, `${VAR:?message}`, `$$`).
- Callers pass raw values and must not pre-expand. A config from `LoadConfig` is already expanded and marked resolved; it is not expanded again. A config from `LoadConfigRaw`, `NewConfig`, or hand-built literals is expanded once here.
- Signature is unchanged. If expansion fails (e.g. env cycle or `${VAR:?message}` failure), the error is retained and returned by `Run` before any launch; defaults are still applied to the private copy.
- `RunnerOption`s unchanged: `WithLogger`, `WithWriter`, `WithPIDStore`, `WithStartCallback`, `WithStopCallback`.

## Runner execution and typed refusal

```go
func (r *Runner) Run(ctx context.Context) error
```

- Returns the preparation error (if any) first.
- When a PID store is configured (`WithPIDStore`), `Run` uses the shared launcher guard: acquires the dedicated launch lock context-aware, reloads the store (a transient load failure that succeeds on reload is cleared; a corrupt store still refuses), and inspects liveness states.
- If any tracked or unverifiable-live command exists, `Run` returns a typed refusal: `*RunningCommandsError` (with `Names []string`) wrapping the sentinel `ErrCommandsAlreadyRunning`. Callers detect via `errors.Is(err, api.ErrCommandsAlreadyRunning)` or `errors.As(err, &target)` where `target` is `*api.RunningCommandsError`. The message names commands and includes a stop hint.
- Concurrent `Run` calls (same or different `Runner` instances, same store path) serialize via the launch lock: at most one launch succeeds; the other gets the refusal; no PID entries overwritten; the guard is released on error or interruption.
- Reusable runner: each run resets per-run state (`skipped`, `failed`, tracked PIDs); a canceled run followed by a successful run leaves no stale skips/failures; interruption errors wrap `ctx.Err()` only when non-nil (never `%!w(<nil>)`); deadline during a command delay is reported as not started/skipped with `context.DeadlineExceeded` inspectable via `errors.Is`.
- Transient store load failure: if the initial load in `WithPIDStore` failed but a later reload under the launch lock succeeds, `Run` proceeds and clears the stored failure. Corrupt stores remain refused with an error wrapping `launcher.ErrPIDStoreLoad` (re-exported/documented error identity).
- No PID store configured: `Run` launches without the cross-process guard (CLI always configures one); per-run state reset still applies.

## Additive error exports

```go
var ErrCommandsAlreadyRunning = launcher.ErrCommandsAlreadyRunning
type RunningCommandsError = launcher.RunningCommandsError
```

Additive only; existing exports unchanged.

## Stopping processes

```go
func (r *Runner) Stop(ctx context.Context, name string) error
func (r *Runner) StopUnverified(ctx context.Context, name string) error
func (r *Runner) StopAll(ctx context.Context) error
func (r *Runner) GetPIDs() map[string]int
```

- `Stop`: identity-aware group stop with full grace wait and escalation only after grace; success only when the group is gone; PID reuse treated as gone without signaling; entry kept on left-untouched/failure/cancel; legacy unverifiable entries left untouched (no error beyond reported outcome) unless `StopUnverified`.
- `StopUnverified`: same but permits signaling unverifiable entries.
- `StopAll`: same per-command semantics; in-memory tracking removes only stopped/gone commands and keeps left-untouched; returns joined errors; full success empties tracking.
- `GetPIDs`: PIDs started/tracked by the runner; partial stop-all no longer clears left-untouched names.
- Signatures and return types unchanged.

## Compatibility

- No breaking changes to exported `api/` identifiers or signatures; behavior changes implement spec 009 defect fixes and are documented in README and `.agents/api-package.md`.
- The new error exports are additive; release may be a minor version per constitution VIII.
- Defaults (`detach: true`, `shell: false`), exit-code contract, and YAML strictness (unknown fields rejected, no-effect settings warn) preserved.
