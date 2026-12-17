# Contract: CLI commands affected by the feature

**Feature**: `001-fix-pid-null-panic` | **Spec**: `specs/001-fix-pid-null-panic/spec.md`
**Date**: 2026-12-15

This contract covers the commands whose observable behavior changes. The
commands, the flags, the configuration schema and the public `api` package are
unchanged; only the reporting and the exit status of the listed situations
change.

## Streams

| Stream | Content |
|---|---|
| Standard output | The result lines of a successful action |
| Standard error | The structured log records, including the warnings of this feature |

The log format is JSON by default. The records of this feature are warnings:
they use the `WARN` level and carry the path of the affected file.

## `stop -name <command>`

| Situation | Standard output | Standard error | Exit status |
|---|---|---|---|
| The command is tracked and the process was stopped | `command "<name>" stopped` | — | 0 |
| The command is not tracked | — | A warning that the command is not tracked | 0 |
| The tracked process is already gone | `command "<name>" stopped` | The existing "process already stopped" record | 0 |
| The tracking file is broken | — | The error that names the file and the reason | 1 |

Rules:

- An untracked command is a routine situation, not an operator error. The
  invocation ends successfully (FR-014).
- The tracking file is not modified by an untracked stop (FR-013).
- The result line is printed only when a process was actually stopped, so that
  standard output never claims a success that did not happen.

## `stop-all`

| Situation | Standard output | Standard error | Exit status |
|---|---|---|---|
| At least one process is tracked | `all commands stopped` | — | 0 |
| No process is tracked | — | A report that there is nothing to stop | 0 |
| The tracking file is broken | — | The error that names the file and the reason | 1 |

Rules:

- The condition is "no process is tracked", not "no process is running": an
  entry whose process has already died is still an entry in the file, and the
  operator asked to stop everything that is recorded (FR-015).
- The result line is printed only when at least one process was stopped.
- The stopping order is unchanged: the commands are stopped in reverse
  dependency order, and the commands of one dependency level are stopped in
  parallel.

## `status`

| Situation | Standard output | Standard error | Exit status |
|---|---|---|---|
| The tracking file is usable | The status table, or `no running processes` | — | 0 |
| The tracking file is unusable | `no running processes` | A warning that names the file | 0 |
| The tracking file is broken | — | The error that names the file and the reason | 1 |

Rules:

- Reading the tracking file never modifies it (FR-013). An unusable file
  stays unusable until the tool next writes the store.

## `run` (the default command)

| Situation | Standard output | Standard error | Exit status |
|---|---|---|---|
| The tracking file is usable | — | The existing log records | 0 |
| The tracking file is unusable | — | A warning that names the file; the launch proceeds | 0 |
| The tracking file is broken | — | The error that names the file and the reason; the launch is refused | 1 |

Rules:

- An unusable tracking file never blocks the launch (FR-001, FR-002).
- The file is repaired when the first detached process is recorded, not when
  the file is read (FR-004, FR-013).

## The `api` package

Unchanged. `api.Runner.Stop` and `api.Runner.StopAll` keep returning an error
when a command is not tracked, so that a programmatic consumer can distinguish
"stopped" from "was never tracked" (FR-012). The translation into a warning
and a successful exit happens in the CLI only.

The warning about an unusable tracking file is emitted through the logger of
the runner. A consumer that passes no logger discards the log output, as the
`api` package documents; a consumer that wants to see the warning passes a
logger with `api.WithLogger` or a writer with `api.WithWriter`.
