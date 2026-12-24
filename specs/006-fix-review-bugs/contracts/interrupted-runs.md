# Contract: interrupted runs

**Feature**: `006-fix-review-bugs` | **Spec**: `specs/006-fix-review-bugs/spec.md`
**Date**: 2026-12-18

This contract covers what a run reports when it is interrupted, and the exit
status it ends with.

## The situations

A run is interrupted when its context is canceled — the user pressed `Ctrl+C`,
or the process received `SIGTERM`. The interruption can arrive while the run
waits for a dependency, while it waits for a launch delay, while a readiness
probe is running, or after the last command has been started.

## What the run does

| Situation | What happens |
|---|---|
| The run waits for a dependency and the context is canceled | The command is not started. It is recorded as skipped because the run was interrupted, and a log entry is written for it |
| The run waits for a launch delay and the context is canceled | The command is not started. The interruption is reported |
| The context was canceled and a command would be started | No further process is started |
| A command runs without detaching and the context is canceled | The process group is terminated, as it is today, and the run reports the interruption |
| The last command has already been started when the interruption arrives | The started commands keep running; the run reports the interruption |
| A readiness probe runs and the context is canceled | The command was already started, so it is not reported as skipped: its health check fails with the cancellation, and the run reports the interruption |
| The run ends normally | The status of the run is unchanged: the success message and the status 0 |

The commands that were skipped because of the interruption are collected while
the run goes on, so that the report names all of them and not only the one
that was being waited for.

## The report

Every skipped command is written to the structured log as it is skipped:

```json
{"time":"…","level":"WARN","msg":"command skipped: the run was interrupted","name":"api"}
```

When the run ends, it returns an error that names every command that was not
started:

```text
run interrupted: 2 commands were not started: api, worker: context canceled
```

An interruption that leaves no command to report — it arrived after the last
command was started, or while a readiness probe was running — is reported all
the same, so that the run never ends as a successful one:

```text
run interrupted: no command was started after the interruption: context canceled
```

The error wraps `context.Canceled`, so that a caller of the library can
recognize the condition with `errors.Is(err, context.Canceled)`.

The CLI prints the error on standard error and ends with a non-zero status:

```text
Error: error running commands: run interrupted: 2 commands were not started: api, worker: context canceled
```

## The exit status

| Situation | Status |
|---|---|
| The run was interrupted | 1 — the same status as every other failure of the tool, and different from the status of a successful run |
| The run ended normally | 0 |
| The run failed for another reason | 1, as today |

The status of an interrupted run is not the status of a successful run, and it
carries the report that says which commands were not started. The tool does not
print "all commands started, shutting down" after an interruption.

## What the change does not do

- It does not change the way a command that runs without detaching is
  terminated: the process group is terminated and killed after the grace
  period.
- It does not stop the commands that were already started: a detached process
  outlives the run, as it does today.
- It does not change the status of a run that ends normally.
- It does not report a command that was skipped because a dependency failed as
  an interruption: that case keeps its own warning and its own state.
