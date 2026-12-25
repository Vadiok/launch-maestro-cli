# Quickstart: Process-signal and launcher-runtime safety validation

**Feature**: `007-process-signal-safety`
**Branch**: `007-process-signal-safety`
**Date**: 2026-12-25

This guide documents runnable validation scenarios that prove each functional requirement (FR-001–FR-015) works end-to-end. It references `data-model.md` and `research.md` for entity and decision details; it does not contain implementation code.

## Prerequisites

- Go 1.27.5 toolchain
- Repository built: `go build ./...`
- Linux, macOS, or Windows (amd64/arm64, `CGO_ENABLED=0`)
- A temporary working directory (`mktemp -d`)

## Scenario 1: Identifier reuse — stop does not signal unrelated process

**Validates**: FR-001, FR-003, SC-001

1. Start a detached command and record its PID in the tracking file.
2. Wait for the process to exit.
3. Start an unrelated process that reuses the same PID.
4. Run `stop` for the original command name.
5. Assert: no signal reaches the unrelated process or its process group; the command is reported as "gone" or "reused", not "stopped".

**Expected outcome**: Exit code 0; log shows "pid reused by another process, leaving it untouched".

## Scenario 2: Concurrent stop/restart — replacement entry survives

**Validates**: FR-004, FR-005, FR-006, SC-002

1. Start command "app" (PID 1000) and record it.
2. Begin a stop of "app" (identity check in progress).
3. While the stop is in progress, restart "app" (PID 2000), writing a new tracking entry.
4. Wait for the first stop to finish.
5. Assert: the entry for PID 2000 remains in the tracking file and is reported as running; PID 1000's entry was removed.

**Expected outcome**: Exit code 0; `tracked` lists "app" with PID 2000.

## Scenario 3: Timeout kills process group, not just leader

**Validates**: FR-008, FR-009, SC-003 (Unix)

1. Create a wrapper script that spawns a child ignoring SIGTERM, then sleeps.
2. Launch it non-detached with a timeout of 2s.
3. Wait for timeout expiry.
4. Assert: no process of the command (leader or child) is alive afterwards.

**Repeat**: Same scenario with an interrupt of the tool (SIGINT to the launcher).

**Expected outcome**: Exit code non-zero (timeout); zero surviving processes.

## Scenario 4: Prompt stop on polite signal — no force kill

**Validates**: FR-011

1. Launch a command that exits immediately on SIGTERM.
2. Cancel it.
3. Assert: no force kill (SIGKILL) is sent; existing messages and outcomes unchanged.

**Expected outcome**: Exit code 0; log shows graceful termination only.

## Scenario 5: Default log level — no secrets in output

**Validates**: FR-012, SC-004

1. Launch a command whose argument is a recognizable non-secret value (e.g., `--token=visible-test-value`).
2. Capture default-level log output.
3. Assert: the value and the full command line do not appear in the output; command name, working directory, and detachment flag do appear.

**Repeat**: Same command with verbose logging enabled; assert the full command line is available.

**Expected outcome**: Exit code 0; default log contains no argument values.

## Scenario 6: Deadline-expired run reports deadline cause

**Validates**: FR-014, SC-005

1. Launch a command that ignores termination signals with a timeout.
2. Let the deadline expire.
3. Assert: the returned error reports a deadline cause, not cancellation.

**Repeat**: Same command interrupted by a signal; assert the error still reports cancellation.

**Expected outcome**: Exit code non-zero; error message distinguishes deadline from cancellation.

## Scenario 7: Windows case-insensitive environment override

**Validates**: FR-015, SC-006 (Windows only)

1. On Windows, set an inherited `Path` and a custom `PATH` differing only in case.
2. Launch a command that prints its `PATH`.
3. Assert: the child sees only the configured custom value, exactly once.

**Expected outcome**: Child output shows the custom `PATH` value only.

## Running the full validation

```
go test -race ./internal/launcher/... ./internal/config/...
go vet ./...
make lint
```

Cross-build check (CI):

```
make cross-build
```

## References

- [data-model.md](./data-model.md) — entities, validation rules, state transitions
- [research.md](./research.md) — technical decisions and alternatives
- [spec.md](./spec.md) — full feature specification with acceptance scenarios
