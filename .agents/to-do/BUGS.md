# Bug Report — launch-maestro-cli

CI is currently green and the
Windows build is fixed; the issues below are latent correctness, safety and
robustness defects that the current test suite does not catch.

Severity: **Critical** (safety / data loss / races) · **High** (broken behavior)
· **Medium** (degraded UX / robustness) · **Low** (polish / docs).

---

## Critical

### B1. Health check: double `exec.Cmd.Wait()` and unenforced timeout
**File:** `internal/launcher/launcher.go` (`runHealthCheck`, `waitForHealthCheck`)
- On `ctx.Done()` the code calls `execCmd.Process.Kill()` **and** `execCmd.Wait()`,
  while a goroutine is already blocked in `execCmd.Wait()`. `exec.Cmd.Wait` must be
  called exactly once; this is a data race / invalid usage (`Wait was already called`).
- There is no per-probe timeout. `waitForHealthCheck` checks the overall deadline
  only *between* probes, so a probe that hangs (e.g. `pg_isready` waiting on a dead
  network) blocks forever and `health_check.timeout` is never enforced.
**Fix:** give each probe its own `context.WithTimeout`; remove the manual
`Kill()+Wait()` and rely on `CommandContext` + a single `Wait()`; use
`exec.Cmd.Cancel`/`WaitDelay` for cleanup.

### B2. PID reuse can terminate an unrelated process
**File:** `internal/launcher/pidstore.go` (`Stop`, `StopAll`)
PIDs are persisted across CLI invocations with no identity check. If a tracked
process dies and the OS reuses its PID, `stop`/`stop-all` will SIGTERM/SIGKILL an
innocent process.
**Fix:** store process start time (Linux `/proc/<pid>/stat` field 22) or a pidfd /
cmdline fingerprint at `Put` time and verify it before signaling.

### B3. `stop` / `stop-all` kill only the leader, not the process group
**File:** `internal/launcher/pidstore.go` (`Stop` → `terminateProcess`)
Detached processes are session/group leaders (`Setsid`). Signaling a single PID
leaves children alive (e.g. `shell: true` pipelines, `sh -c 'a & b'`). This is
inconsistent with `killProcessGroup` used on timeout.
**Fix:** signal the group (`kill(-pid, …)`) with a fallback to the single PID;
on Windows use Job Objects (see F15).

### B4. Timeout / cancellation never escalates to SIGKILL
**File:** `internal/launcher/launcher.go` (`waitForCommand`)
On timeout or ctx-cancel the code sends SIGTERM to the group and returns
immediately. A process that ignores SIGTERM survives even with `detach: false`.
On ctx-cancel the `CommandContext` watchdog also SIGKILLs the leader, undermining
the "graceful" SIGTERM. The `Wait()` goroutine leaks for long-lived `api.Runner`.
**Fix:** set `execCmd.Cancel = group SIGTERM` and `execCmd.WaitDelay = grace`, or
wait with a grace period and escalate to SIGKILL (mirroring `PIDStore.Stop`).

### B5. No guard against launching an already-running config
**Files:** `cmd/launch-maestro-cli/main.go` (`run`), `internal/launcher/launcher.go`
`run()` loads the PID store but never checks whether tracked processes are still
alive. A second `launch-maestro-cli -config x.yaml` overwrites PIDs and orphans the
first set of processes.
**Fix:** before launching, check `IsProcessRunning` for each tracked name; refuse
with a hint to `stop`/`stop-all`, or add `--restart`.

---

## High

### B6. Shell mode is broken on Windows and mishandles quoted args
**File:** `internal/config/config.go` (`FullCommand`)
- Uses `$SHELL` / `/bin/sh`, which do not exist on Windows → `shell: true` fails.
- Args are joined with spaces **without quoting**, so an arg containing spaces is
  split into multiple words on every platform.
**Fix:** select `cmd /C` / `powershell -Command` on Windows; shell-quote each arg
(or document that shell-mode args are a raw command string).

### B7. Public API cannot express health checks
**File:** `api/api.go`
`Command.HealthCheck` is `*config.HealthCheck` (an `internal/` type). The `api`
package aliases `Config`, `Command`, `StringOrList`, `DelaySeconds`,
`TimeoutSeconds` but **not** `HealthCheck`, so external consumers (e.g. a Wails
GUI) cannot construct one.
**Fix:** add `type HealthCheck = config.HealthCheck`.

### B8. API editing bakes expanded env vars into the saved file
**File:** `api/api.go`
Only `LoadConfig` (which expands `$VAR` and applies defaults) is exposed. A
consumer doing `LoadConfig → AddCommand → SaveConfig` writes resolved values back,
destroying the original `${VAR}` placeholders. The CLI avoided this via `LoadRaw`,
but the API has no equivalent.
**Fix:** expose `LoadConfigRaw` (edit mode) and document the load/edit/save flow.

### B9. CLI `--delay` / `--timeout` skip validation and lose precision
**File:** `cmd/launch-maestro-cli/main.go` (`buildCommand`)
Uses raw `strconv.ParseFloat` with no NaN/Inf/negative checks (unlike
`config.parseSeconds`), and truncates to milliseconds while the YAML path keeps
nanoseconds. `--delay NaN` or `--delay -5` is silently accepted.
**Fix:** reuse an exported `config.ParseSeconds`/constructor in both paths.

### B10. PID store write race and unlocked `Load`
**File:** `internal/launcher/pidstore.go`
`save()` marshals under `mu` but writes/renames the file **outside** the lock, so
concurrent saves can commit stale data (last rename wins). `Load()` mutates
`s.data` without holding `mu`. Mostly hidden by the launcher's lock today, but
real for concurrent `api` use.
**Fix:** hold a dedicated file mutex across the whole write; lock `Load`.

### B11. Corrupt PID store is silently discarded
**File:** `internal/launcher/launcher.go` (`WithPIDStore`)
A JSON parse error only logs a warning; the next `Put` overwrites the file, losing
track of still-running detached processes (they become unstoppable orphans).
**Fix:** fail hard or back up the corrupt file before overwriting.

### B12. `StopAll` is alphabetical and sequential
**File:** `internal/launcher/pidstore.go` (`StopAll`)
Stops in `sort.Strings` order, one at a time (up to ~20 s each). Dependents may be
stopped after their dependencies, and large configs take N×grace.
**Fix:** stop in reverse topological order and parallelize with a bounded wait.

### B13. `make release` is broken for the documented `VERSION=` form and non-bash shells
**File:** `Makefile`
- `TAG ?= $(if $(VERSION),$(VERSION),)` combined with `ifeq ($(origin TAG),file)
  $(error …)` means `make release VERSION=1.3.0` always errors (TAG origin is
  `file`). The `ifndef TAG` guard in `release-check` can never fire.
- The confirmation uses `read -r -p`, which is bash-only; under `/bin/sh` = dash
  (Ubuntu default) it fails. `SHELL` is not set to bash.
**Fix:** resolve TAG/VERSION explicitly, drop the `origin` guard, set
`SHELL := /bin/bash` or use a POSIX `printf`+`read` prompt.

---

## Medium

### B14. Validation errors omit the offending name
**File:** `internal/config/config.go`
Sentinels such as `errDuplicateCommandName`, `errCommandMissingDependency`,
`errCommandCannotBeRemoved` are returned bare — the user cannot tell *which*
command/dependency/dependent is at fault. (`RemoveCommand` even collects
`dependents` but never includes them.)
**Fix:** wrap with context, e.g. `fmt.Errorf("%w: %q", errDuplicateCommandName, name)`.

### B15. Release target does not verify the commit or push the branch
**File:** `Makefile` (`release`)
No `test`/`lint` run before tagging (CI does not run tests on tags), and only the
tag is pushed — local unpushed commits leave `origin/main` behind the released tag.
**Fix:** run checks before tagging; `git push origin HEAD <tag>`.

### B16. `make cross-build` matrix and ldflags diverge from the release workflow
**File:** `Makefile`
`PLATFORMS` lacks `darwin/arm64` and `windows/arm64` (release.yml builds all six)
and omits the version `-ldflags`, so locally cross-built binaries report `dev`.
**Fix:** align the platform list and inject version/commit/date.

### B17. Docker image reports version `dev`
**File:** `Dockerfile`
No `-ldflags "-X main.version=…"`; the container binary always prints `dev`.
**Fix:** pass build args / ldflags. Also document that detached children die when
the ENTRYPOINT exits (see F22).

### B18. Multi-document YAML is silently truncated
**File:** `internal/config/config.go` (`unmarshalConfig`)
`decoder.Decode` reads only the first document; anything after a `---` separator
is ignored without error.
**Fix:** reject trailing documents or decode them explicitly.

### B19. Env expansion is process-only and silent on missing vars
**File:** `internal/config/config.go` (`resolveEnvVars`)
`os.ExpandEnv` resolves against the CLI environment only: cross-references inside
the command's own `env` map (`B: "$A"`) do not resolve, and unset variables become
empty strings with no warning.
**Fix:** layered expansion + optional `${VAR:?}` / warnings (see F10).

### B20. `govulncheck` is unpinned and only runs on push
**File:** `.github/workflows/ci.yml`
`@latest` makes the scan non-reproducible, and new advisories are only discovered
on the next commit rather than proactively.
**Fix:** pin a version (Dependabot-managed) and add a `schedule:` trigger.

### B21. Dependabot does not cover GitHub Actions
**File:** `.github/dependabot.yml`
Only `gomod` is configured; the recently bumped action majors will drift.
**Fix:** add a `github-actions` ecosystem entry.

### B22. Release workflow hardening gaps
**File:** `.github/workflows/release.yml`
No top-level `permissions: contents: read` (build job inherits the default token);
`prerelease: false` is hardcoded so `-rc` tags publish as stable; no smoke test of
the built binary before publishing.
**Fix:** least-privilege permissions, `prerelease: ${{ contains(github.ref_name, '-') }}`,
and a native-arch smoke step.

---

## Low / polish

### B23. Documentation inaccuracies
- `config.example.yaml`: `detach: false # … (default false if timeout is set)` —
  the default is always `true`; `timeout` does not change it.
- `.agents/quick-reference.md`: shows `Detach bool` and `HealthCheck HealthCheck`
  (both are pointers in code), references a non-existent `./bin/launch-maestro`
  binary, and a manual `git tag` release flow now superseded by `make release`.
- `.agents/testing-standards.md`: examples use `testify` (project uses stdlib),
  a non-existent `Duration` type, `timeout: "50ms"` (rejected by `parseSeconds`,
  which expects numeric seconds), and `assert.Equal(context.Canceled, err)` on a
  wrapped error.

### B24. Non-English comments / grammar in an English codebase
`internal/launcher/sysproc_otherunix.go` has a Russian comment;
`sysproc_windows.go` says "Windows doesn't has POSIX signals". AGENTS.md mandates
English.

### B25. Minor redundancies
- `launcher.go` `collectLaunchErrors`: `fmt.Errorf("%w", errors.Join(...))` is a
  no-op wrapper.
- `config.go`: `hasCycle` (DFS) duplicates cycle detection already done by
  `TopologicalOrder` (Kahn); `DelaySeconds`/`TimeoutSeconds` are identical types.
- `pidstore.go`: `Delete` (swallows save error) vs `remove` (returns it) duplicate.

### B26. Zombie handling on non-Linux Unix
`sysproc_otherunix.go` `isZombie` always returns `false`, so a zombie is treated as
running until reaped; `waitUntilExit` may burn the full grace period before
SIGKILLing an already-dead process.

---

## Suggested fix order
1. B1, B2, B3, B4, B5 (safety / correctness).
2. B6–B13 (broken or fragile behavior).
3. B14–B22 (robustness / CI / release).
4. B23–B26 (docs / polish).