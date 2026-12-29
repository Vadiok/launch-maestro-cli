# Quickstart — Fix Process Safety and State Defects: validation guide

Runnable validation scenarios proving the 25 bug fixes work end-to-end. Contracts: [contracts/cli.md](./contracts/cli.md), [contracts/api.md](./contracts/api.md); data model: [data-model.md](./data-model.md). Implementation and unit-test details belong to `tasks.md`; this file is the validation/run guide only.

## Prerequisites

- Go toolchain matching `go.mod` (1.27.5); `golangci-lint` v2.15.0 on PATH for `make lint`/`make fmt-check`.
- Repo root with `make` targets; fixtures under `/tmp/opencode/lm009` (not in repo).
- Baseline gates: `make fmt-check && make vet && go build ./... && GOOS=windows go build ./... && GOOS=darwin go build ./...`.
- Windows runtime tests for BUG-24/25 require the FEA-01 Windows CI matrix; locally the Windows files must compile (`GOOS=windows go build ./...`, `GOOS=windows go test -c ./internal/launcher`).

## Setup

```bash
make build   # ./bin/launch-maestro-cli
mkdir -p /tmp/opencode/lm009
```

Scenarios use `./bin/launch-maestro-cli -config <fixture>.yaml ...`. Detached children outlive the CLI (`detach: true`). For timing-sensitive stop tests, unit tests use `WithStopGracePeriod` with short durations; CLI scenarios use the default 10s grace (expect waits of ~grace before escalation).

## Scenario 1 — Stop honors full grace, escalates whole group, no false success (BUG-01, BUG-03; SC-001, SC-003)

Fixture `grace.yaml`:

```yaml
commands:
  - name: stubborn
    cmd: sh
    args: ["-c", "trap '' TERM; sleep 60 & wait"]
    detach: true
```

```bash
./bin/launch-maestro-cli -config /tmp/opencode/lm009/grace.yaml
./bin/launch-maestro-cli -config /tmp/opencode/lm009/grace.yaml stop stubborn
```

Expected: stop waits the full grace period (default 10s), then escalates to group `SIGKILL`; exit 0 only after the leader and background `sleep` are gone (verify `pgrep -f "sleep 60"` finds nothing); no 50 ms abort/left-untouched. Second fixture with a command exiting cleanly within grace (`sh -c 'sleep 0.2'`) stops promptly without escalation. Unit: `go test -race ./internal/launcher/... -run 'Test.*(Stop|Grace|Escalat)'`.

Leader-exit-with-survivor: `sh -c 'sleep 60 & exit 0'` detached; `stop` must not report stopped until the descendant group is gone; after stop the descendant is dead. Unit tests cover PID reuse during grace and after forced termination (reused PID is never signaled; outcome stopped/gone; conditional delete preserves a replacement entry).

## Scenario 2 — Launch-time snapshot and replacement safety (BUG-05; SC-001, SC-009)

Unit tests in `internal/launcher`: non-detached command exit calls `Delete(name, entry)` with the launch snapshot; a replacement entry with a different `(pid, startTime)` written concurrently is preserved; `Put` persists the launcher-captured snapshot without re-reading `processStartTime`. Run: `go test -race ./internal/launcher/... -run 'Test.*(Snapshot|Put|Delete)'`.

## Scenario 3 — Unverifiable liveness, status, refusal, restart (BUG-06, BUG-07; SC-004, SC-005)

Create a live sleeper and a legacy store entry without `startTime`:

```bash
sleep 60 & PID=$!
printf '{"legacy":{"pid":%d}}\n' "$PID" > /tmp/opencode/lm009/legacy.yaml.pids.json
cat > /tmp/opencode/lm009/legacy.yaml <<'EOF'
commands:
  - name: legacy
    cmd: sleep
    args: ["60"]
    detach: true
EOF
./bin/launch-maestro-cli -config /tmp/opencode/lm009/legacy.yaml status
./bin/launch-maestro-cli -config /tmp/opencode/lm009/legacy.yaml
./bin/launch-maestro-cli -config /tmp/opencode/lm009/legacy.yaml -restart
```

Expected: `status` shows `legacy` as unverifiable (not `stopped`) and keeps the entry; plain run refuses naming `legacy` with a hint (stop-all / `--force-unverified`), exit 1; `-restart` stops nothing verifiable and refuses launch naming `legacy`, preserves the entry, non-zero exit, hint `stop legacy --force-unverified`; `stop legacy` without `--force-unverified` leaves the process alive and entry intact; `stop legacy --force-unverified` stops it; verified gone/reused entries are pruned by `status` and do not block launch/restart. Clean up `kill $PID`.

## Scenario 4 — Separate launch lock, prompt status/stop, cancellation, degraded mode, shared guard (BUG-08, BUG-09, BUG-17; SC-006..SC-009)

Fixture with long delay:

```yaml
commands:
  - name: delayed
    cmd: sleep
    args: ["30"]
    delay: 20
    detach: true
```

Start `./bin/launch-maestro-cli -config /tmp/opencode/lm009/lock.yaml` in the background; while it holds the launch lock:
- `status` and `stop-all` complete promptly (target <= 2s, not blocked until delay ends);
- a second launch is refused with the typed refusal message, no PID entry overwritten;
- `-restart` waits/coordinates under the same guard (not tested concurrently here).

Unit tests: canceled pending lock acquisition aborts <= 1s (`context.WithCancel` while another store holds the lock); two `PIDStore` instances same path in one process serialize without self-deadlock; `update()` works while launch lock is held; injected `lockFile` returning `errFileLockUnavailable` makes launch proceed with a loud warning naming the lock path (same degradation policy as store updates); two concurrent `api.Runner.Run` calls on the same store → at most one succeeds, the other returns `*api.RunningCommandsError`/`ErrCommandsAlreadyRunning`; guard released after error/interruption (follow-up launch succeeds). Run: `go test -race ./internal/launcher/... ./api/... -run 'Test.*(Lock|Guard|Concurrent|Degrad)'`.

## Scenario 5 — Platform without start-time fallback (BUG-10; SC-017)

Unit test with `launcher.WithProcessStartTime(func(int) (uint64, bool) { return 0, false })`: command `sh -c "trap '' TERM; sleep 60 & wait"` with `timeout: 1`; timeout kills the leader and group, emits exactly one warning about reduced identity guarantee; stop of an unverifiable entry without `--force-unverified` still leaves it untouched.

## Scenario 6 — Launcher/API state: reuse, deadline, transient reload, stop-all tracking, env, defaults (BUG-11..BUG-16; SC-010..SC-013)

Unit tests:
- Reusable runner: canceled run then successful run; no stale skips/failures; interruption error is well-formed (no `%!w(<nil>)`).
- Deadline during delay: `context.WithTimeout` shorter than delay → command reported skipped/not-started, `errors.Is(err, context.DeadlineExceeded)` true, never a command failure.
- Transient store load failure (unreadable file, then readable/valid before launch) clears `pidStoreErr` on reload and allows launch; corrupt store still refuses with `ErrPIDStoreLoad`.
- Partial `StopAll` keeps left-untouched names in `Launcher` in-memory tracking; full success empties.
- Env: pure policy test with Windows policy collapses `Path`/`PATH` case variants to one last-wins entry and Unix policy keeps both; `buildEnv` is single-pass.
- API defaults + expansion once: `api.NewRunner(&api.Config{Commands: ... Detach nil ...})` runs detached and applies health-check interval/timeout defaults; raw `${VAR}` expands once; config from `api.LoadConfig` is not double-expanded; `LoadConfigRaw` config is expanded once by the runner.

Run: `go test -race ./internal/launcher/... ./api/... ./internal/config/...`.

## Scenario 7 — `list` does not leak resolved secrets (BUG-18; SC-014)

Fixture:

```yaml
commands:
  - name: api
    cmd: sh
    args: ["-c", "echo $TOKEN"]
    env:
      TOKEN: "${SECRET_TOKEN}"
    detach: true
```

```bash
SECRET_TOKEN=s3cr3t-token ./bin/launch-maestro-cli -config /tmp/opencode/lm009/list.yaml list
```

Expected: output contains `${SECRET_TOKEN}` and never `s3cr3t-token`; all columns present; DETACH shows `true` for unset detach. `validate` still expands/validates as before.

## Scenario 8 — Typed usage errors and unified exit codes (BUG-19; SC-015)

```bash
./bin/launch-maestro-cli -badflag; echo $?          # 2
./bin/launch-maestro-cli -config; echo $?           # 2 (missing value)
./bin/launch-maestro-cli list -badflag; echo $?     # 2
./bin/launch-maestro-cli -restart list; echo $?     # 2
```

Operational error whose message starts with `invalid value ` (e.g. invalid config value) exits 1; unknown flag / missing flag value / bad bool at global and subcommand levels exit 2 through the unified error path. No `isFlagParseError` string-prefix logic remains (grep `strings.HasPrefix(msg` in `main.go`). Unit tests assert `isUsageError` via `errors.As` and exit codes for each class.

## Scenario 9 — Whitespace parsing and malformed env keys (BUG-20; SC-016)

```bash
./bin/launch-maestro-cli -config /tmp/opencode/lm009/edit.yaml add --name db --cmd sleep --args 60 --depends_on " db" --env " A=1, B=2 "
./bin/launch-maestro-cli -config /tmp/opencode/lm009/edit.yaml add --name bad --cmd sleep --args 1 --env "A B=1"; echo $?
```

Expected: first add saves trimmed dependency `db` (after a `db` command exists) and env keys `A`/`B` with trimmed values; second add exits 2 with a clear malformed env-key usage error and leaves the config unchanged.

## Scenario 10 — Cycle-safe removal and warning refresh (BUG-21, BUG-22; SC-016)

Unit/API test: hand-built config with `A` depends on `B` and `B` depends on `A`; `RemoveCommand(cfg, "A", true)` returns a defined error, no panic/stack overflow, config unchanged. CLI: config with a command producing a warning (e.g. `shell_path` set while `shell: false`) plus an unrelated warning; remove the command (with cascade as needed); removed command's warning disappears, unrelated warning remains; failed remove (dependents, no cascade) leaves warnings unchanged.

## Scenario 11 — YAML multi-document detection with quoted `---` (BUG-23; SC-016)

Fixtures under `/tmp/opencode/lm009`:
1. Single doc with multi-line quoted scalar containing a line `---` at column 0 → `validate` loads successfully.
2. Genuine two documents (two mapping docs separated by `---` with content) → rejected with `multiple YAML documents are not supported...` and file path.
3. Single doc followed by trailing `---` and nothing else → tolerated, loads successfully.
4. Leading `---` opening the first document → loads.

Unit tests cover the same fixtures; line-scan helpers (`firstYAMLDocument`, `findYAMLSeparators`, `isYAMLSeparator`, `isYAMLComment`) removed.

## Scenario 12 — Windows stop and liveness (BUG-24, BUG-25; SC-017)

```bash
GOOS=windows go build ./...
GOOS=windows go vet ./...
GOOS=windows go test -c -o /tmp/opencode/lm009/launcher.test.exe ./internal/launcher
```

Windows-only tests (`sysproc_windows_test.go`, executed in FEA-01 Windows CI) assert: graceful sequence = console ctrl event (when console attached) then `taskkill /T` without `/F`, never leader-only `TerminateProcess`; forced escalation = `taskkill /T /F` only after grace; taskkill failure returns error/left untouched; `processGone` treats exit code 259 with non-zero exit time / signaled handle as gone and live process as alive. README documents detached-process console caveat and Windows residual.

## Scenario 13 — Full gates and docs (FR-031..FR-033; SC-018)

```bash
make fmt-check && make vet && make test && make lint && go test -race ./... \
  && GOOS=windows go build ./... && GOOS=darwin go build ./... && make cross-build
```

Expected: all green; coverage floors `config` >= 90%, `launcher` >= 80%, `logger` >= 70%, overall >= 80% (`make coverage`); README and `.agents/process-management.md`, `.agents/api-package.md` describe corrected behavior; every BUG-01..BUG-25 checkbox in `.agents/to-do/BUGS.md` ticked only after its behavior + regression test + docs pass (BUG-24/25 runtime verification recorded against FEA-01 Windows CI).
