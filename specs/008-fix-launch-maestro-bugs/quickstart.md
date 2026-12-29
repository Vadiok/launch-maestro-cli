# Quickstart — Fix Launch Maestro Bugs: validation guide

Runnable validation scenarios proving the bug fixes work end-to-end. Contracts: [contracts/cli.md](./contracts/cli.md); data model: [data-model.md](./data-model.md). Implementation and unit-test details belong to `tasks.md`; this file is the validation/run guide only.

## Prerequisites

- Go toolchain matching `go.mod` (1.27.5); `golangci-lint` v2.15.0 on PATH for `make lint`/`make fmt-check`.
- Repo root with `make` targets; config YAML fixtures created under `/tmp/opencode` (not in repo).
- Baseline gates before anything: `make fmt-check && make vet && go build ./... && GOOS=windows go build ./... && GOOS=darwin go build ./...`.

## Setup

```bash
make build   # ./bin/launch-maestro-cli
```

Scenarios use `./bin/launch-maestro-cli -config <fixture>.yaml ...`. Detached children that must outlive the CLI are started with `detach: true`.

## Scenario 1 — PID-reuse safety in stop path (BUG-01, success crit. 1)

Setup: start a tracked command; let it exit; start an unrelated process that reuses the PID (e.g. spawn a sleeper pinned via a loop until `ps` shows the recycled PID, or use the regression test seam). Run `stop-all`.
Expected: unrelated process still alive afterwards; tracked-only signals. Unit-level: `go test -race ./internal/launcher/...` PID-reuse-during-grace regression test.

## Scenario 2 — Concurrent launches refused (BUG-05, success crit. 2)

Setup: config with one long-running detached command. Launch it; while running, launch the same config again from a second shell nearly simultaneously.
Expected: second launch refused with the stop hint; first launch's processes fully tracked and manageable (`list` shows them; `stop-all` stops them). No PID records overwritten. `-restart` still works under the same lock; lock released on error/interruption (follow-up launch succeeds in test).

## Scenario 3 — Timeout/interrupt kills whole group (BUG-03, success crit. 3)

Setup: command `sh -c 'trap "" TERM; sleep 300 & wait'`-style child that ignores SIGTERM, with `timeout: 2`.
Expected: after timeout, background child gone (Unix regression test asserts child gone; Windows tree kill via `taskkill /T /F`). Same escalation on Ctrl+C interruption of the tool, and for a hanging health-check probe (`health_check.timeout` short) — probe tree terminated, README sentence holds.

## Scenario 4 — Ctrl+C during stop-all aborts promptly (BUG-04, success crit. 4)

Setup: config with many dependent commands whose processes ignore SIGTERM; run `stop-all` and press Ctrl+C during the wait.
Expected: prompt abort, clear interruption message on stderr, non-zero exit, error names the interruption (`context canceled` wrapped via ctx.Err() — BUG-07: deadline contexts report DeadlineExceeded, unit test `errors.Is(err, context.DeadlineExceeded)`).

## Scenario 5 — Secrets absent from default logs (BUG-06, success crit. 5)

Setup: command with `args: ["--token", "s3cr3t-token"]`, default logging (Info). Run; capture stderr.
Expected: no `s3cr3t-token` and no full command line at Info; with debug logging enabled (`-debug`-equivalent per README cross-ref), full argv visible at Debug only. Test captures log output and asserts absence at default level.

## Scenario 6 — stop-all accurate status (BUG-08, success crit. 6)

Setup A: tracked entries all already dead → run `stop-all` → expect "nothing to stop, all tracked processes already exited", exit 0.
Setup B: some gone, some stopped → accurate partial status (counts line), never "all commands stopped" when nothing stopped.
Setup C: all actually stopped → success line only when a process was actually stopped. Exit codes unchanged. Tests cover all-gone/partial/all-stopped.

## Scenario 7 — non-ASCII table alignment (BUG-14, success crit. 7)

Setup: config with Cyrillic/CJK command names; run `list`.
Expected: columns align; ASCII config output byte-for-byte identical to pre-fix binary output (golden capture).

## Scenario 8 — -restart with subcommand rejected (BUG-11, success crit. 8)

```bash
./bin/launch-maestro-cli -restart list
```
Expected: clear usage error, exit 2, flag not silently ignored. Covered by unit test; README documents rejection.

## Scenario 9 — failed AddCommand no side effects (BUG-10, success crit. 9)

Setup: load config, snapshot `Commands`+`Warnings`, attempt `add` with duplicate name / invalid dependency.
Expected: failed add errors; config fully unchanged incl. warnings (unit test asserts equality pre/post). Successful add still refreshes warnings.

## Scenario 10 — full gates (success crit. 10)

```bash
make test && make lint && go test -race ./... && GOOS=windows go build ./... && GOOS=darwin go build ./... && make cross-build
```
Expected: all green; coverage floors config ≥90% / launcher ≥80% / logger ≥70% / overall ≥80% (`make coverage`); cross-compilation linux/darwin/windows amd64+arm64 CGO_ENABLED=0 succeeds.

## Docs verification

README exit-status table documents code 2; stop-all wording matches behavior; `-restart` rejection documented; debug-logging how-to cross-referenced; AGENTS.md technical claims audited (BUG-13) and cross-checked with README.
