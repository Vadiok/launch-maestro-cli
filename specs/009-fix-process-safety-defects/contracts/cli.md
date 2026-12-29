# CLI Contract — launch-maestro-cli

User-facing contract of the `launch-maestro-cli` binary after the 009 fixes. The Go public surface is `api/` (see `contracts/api.md`).

## Invocation

```text
launch-maestro-cli [-config PATH] [-restart] [-version] <subcommand> [flags]
```

Global flags are parsed with a `ContinueOnError` FlagSet in `main` and routed through the single error path: any global flag parse error (unknown flag, missing value, bad bool, `-config` parse error) is a usage error → exit 2. `-restart` combined with any subcommand is a usage error (exit 2), never silently ignored.

## Subcommands

| Subcommand | Purpose | Contract notes |
|---|---|---|
| (run, default) | launch all commands per config | Shared launcher guard: acquire launch lock, reload store (transient load failure cleared on success; corrupt refused), inspect liveness. Refuses when tracked or unverifiable-live commands exist: names them, hints `stop-all` (and `--force-unverified` for unverifiable), exit 1, entries preserved. `-restart`: stops via `StopAll`, re-checks states; if any left-untouched tracked/unverifiable remain, refuses launch naming them with an actionable hint, preserves entries, exit 1; verified gone/reused entries do not block. Guard released on error/interruption. |
| `list` | table of commands | Loads with `LoadRaw`: shows the file as written, `${VAR}` placeholders preserved (no resolved secrets in cmd/args/cwd/env). All columns: NAME, CMD, ARGS, DELAY, TIMEOUT, DEPENDS_ON, DETACH (default `true` when unset), SHELL, HEALTH_CHECK. |
| `status` | tracked process table | Loads store; renders tracked-running as `running` and unverifiable-live distinctly (`unverifiable`); prunes only gone/reused entries; never deletes unverifiable-live; exit 0. |
| `stop NAME` | stop one tracked command | Identity-aware group stop: full grace wait, escalation only after grace, success only after whole group gone; PID reuse treated as gone without signaling; entry kept on left-untouched/failure/cancel. Legacy unverifiable requires `--force-unverified` (otherwise left untouched). Untracked name warns, exit 0. Operational failure/left-untouched → exit 1. |
| `stop-all` | stop all tracked commands | Same stop semantics; preserves dependency-level ordering and parallel levels; accurate counts/status output (stopped/gone/left untouched); partial stop-all keeps left-untouched names in in-memory tracking; Ctrl+C aborts promptly with context error, non-zero exit. |
| `add` | append command | `--depends_on` and `--env` trim whitespace consistently in single and comma forms; `--env` trims keys and values, rejects missing `=`, empty key, or key containing whitespace with a clear usage error (exit 2); malformed key is `errInvalidEnvVar`-based typed usage error. Failed add leaves config and warnings unchanged; successful add refreshes warnings. |
| `remove` | remove command | Non-cascade with dependents → existing error (no mutation). Cascade on cyclic hand-built config terminates with a defined error (no recursion/panic); failed removal leaves Commands+Warnings unchanged. Successful removal refreshes warnings: removed command warnings disappear, unrelated warnings remain. |
| `validate` | validate config | Uses `Load` (expands env, validates, reports warnings); exit 0 valid, exit 1 invalid. |
| `init` | create config | Existing behavior; flag parse errors are typed usage errors (exit 2). |
| `version` | print version | Existing behavior. |

Full flag reference: `launch-maestro-cli <subcommand> --help` (all subcommand FlagSets `ContinueOnError`; parse errors wrapped in typed `usageError` and classified by type, never by message prefix).

## Exit status contract

| Code | Meaning | Classification |
|---|---|---|
| 0 | requested operations succeeded (started; stopped/gone; untracked-stop warning; list/status/validate; `-version`) | no error |
| 1 | operational error printed on stderr: invalid/refused config, failed start/health check, interrupted run, launch refusal, restart refusal with left-untouched, stop failure/left untouched, corrupt PID store, I/O | any error not a `usageError` |
| 2 | usage error: bad flags (global or subcommand), `-restart` with subcommand, unknown subcommand, missing required flags, malformed env key | error wrapping `usageError` (`errors.As`) |

Operational errors whose message happens to start with `invalid value ` exit 1; message-prefix matching is removed. README "Exit status" section documents this classification.

## Configuration rules

- **Env expansion:** file-loaded runs (`Load`) expand placeholders once (`$VAR`, `${VAR}`, `${VAR:-default}`, `${VAR:?message}`, `$$`). `list`, `add`, `remove` use `LoadRaw` and preserve placeholders in saved/output config.
- **YAML documents:** single document required. A `---` line at column 0 inside a multi-line quoted scalar is content and is accepted. A leading `---` opens the first document. A trailing `---` with no following content is tolerated. A genuine second document is rejected with `multiple YAML documents are not supported, the file must contain a single document` (wrapped with the file path). Duration range violations are reported first as today.
- **Defaults:** `detach: true`, `shell: false`, health-check interval 1s / timeout 10s.

## Signals and termination semantics

- SIGINT/SIGTERM propagate via context to handlers, lock acquisition, waits, and launches; cancellation aborts pending lock acquisition promptly (<= 1s) and wait loops promptly.
- Unix stop: verified graceful group `SIGTERM` → full grace wait → verified forced group `SIGKILL` only after grace; success only after the whole group is gone; no raw-PID fallback after `ESRCH`; PID reuse treated as stopped/gone without signaling unrelated processes; survives forced window → left untouched + error + keep entry.
- Windows stop: graceful phase tries `GenerateConsoleCtrlEvent(CTRL_BREAK_EVENT)` when the child shares a console, then `taskkill /PID <pid> /T` (no `/F`); no leader-only `TerminateProcess` during grace; forced escalation after grace uses `taskkill /PID <pid> /T /F` (failure → error/left untouched, no leader-only fallback). Detached processes (`DETACHED_PROCESS`) have no console: graceful shutdown is best effort and forced tree termination after grace is the guarantee. Windows liveness detects a real exit code 259 via `GetProcessTimes` exit time / `WaitForSingleObject` instead of treating 259 as always alive.
- Platforms without process start-time: launch-time timeout/interrupt still terminates the command's own leader+group with a one-time warning about reduced identity guarantee; stop-path safety for foreign/legacy entries is unchanged (unverifiable requires `--force-unverified`).
- Health-check probes keep whole-group escalation on timeout/interrupt (from feature 008).

## Locking and degraded mode

- Launch guard uses `<store>.launch.lock`; store updates use short `<store>.lock`. A long launch/delay holding the launch lock does not block `status`, `stop`, `stop-all`, or store updates. Same-process multiple store instances for one path serialize through the launch lock file (no instance-local held flag/self-deadlock).
- When advisory locking is unavailable (unsupported filesystem/platform), launch proceeds with a loud warning naming the lock path and explaining concurrent invocations may race; store updates use the same degraded policy. README documents degraded mode.
- Concurrent CLI + programmatic launches for the same store: at most one launch succeeds; the other gets the typed refusal; no PID entries overwritten; guard released on failure/interruption.

## Logging contract

Unchanged from feature 008: default Info JSON on stderr; full command-line details Debug-only; secrets never in logs; env values never logged; degraded-locking and unverified-termination warnings are structured Warn entries (lock path, reason) without env values.
