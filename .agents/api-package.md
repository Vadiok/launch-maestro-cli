# API Package

Public Go API for external libraries (e.g., Wails GUI).

## Key Types
- `api.Config` — the configuration type (command list plus settings)
- `api.Command` — one process to launch (command line, env, dependencies)
- `api.HealthCheck` — readiness probe of a command
- `api.StringOrList`, `api.DelaySeconds`, `api.TimeoutSeconds` — YAML scalar types (string-or-list; delays and timeouts in seconds)
- `api.Runner` — launches commands from config; reusable across runs
- `api.LoadConfig(path)` — load YAML config (expands env vars, applies defaults)
- `api.LoadConfigRaw(path)` — load YAML config for editing (keeps `${VAR}` placeholders)
- `api.SaveConfig(cfg, path)` — save config

## Runner defaults and env expansion
`api.NewRunner` copies the given configuration and prepares it: the same
defaults as file-loaded configurations are applied (`detach: true`,
`health_check.interval` 1 s, `health_check.timeout` 10 s), and raw
environment placeholders are expanded exactly once using the same
expander as `config.Load`. A configuration that was already expanded
(`api.LoadConfig` output, or one whose `envResolved` is set) is not
expanded a second time. An expansion error is returned by `Run` before
anything is launched. `api.NewRunner(cfg, opts...)` returns
`(*Runner, error)`: a nil configuration is rejected at creation with a
clear error and a nil runner; no side effects occur in that case.

## Editing a configuration
Use the raw load, so that the `${VAR}` placeholders of the file are kept and
the values of the current environment are not baked into the saved file:

```go
cfg, _ := api.LoadConfigRaw("config.yaml")
_ = api.AddCommand(cfg, api.Command{Name: "api", Cmd: "my-api"})
_ = api.SaveConfig(cfg, "config.yaml")
```

## Usage
```go
import "github.com/vadiok/launch-maestro-cli/api"

cfg, _ := api.LoadConfig("config.yaml")
runner, err := api.NewRunner(cfg)
if err != nil {
	return err // a nil configuration is rejected at creation
}
err = runner.Run(ctx)
```

The runner enforces the shared launch guard: the store lock is acquired,
the PID store is reloaded, the tracked and unverifiable commands are
checked, and a second launch is refused with a typed error. The refusal
is re-exported: `api.ErrCommandsAlreadyRunning` (sentinel) and
`api.RunningCommandsError` (typed, carries the command names and
hints). The runner is reusable: per-run state (skipped commands, failed
commands, tracked PIDs) is reset at the start of every `Run`.

## Stopping processes

```go
err := runner.Stop(ctx, "api")            // verified identity only
err := runner.StopUnverified(ctx, "api")  // also signal an unverifiable process
err := runner.StopAll(ctx)                // everything tracked, reverse dependency order
```

`Stop` leaves a process untouched, and returns no error, when its identity
cannot be verified (the tracking entry carries no start time) or when its PID
was reused by another process; the entry stays in the store in the first case
and is dropped in the second. `StopUnverified` is the explicit override and
logs a loud warning before the signal. Stopping a command that is not tracked
returns an error wrapping `launcher.ErrCommandNotTracked`, which the CLI
reports as a warning instead.

A stop signals the whole tracked process group, waits for the whole
group to disappear within the stop grace period (10 s by default), and
escalates to a forced group signal only after that grace period. A stop
returns success only after the whole process group is gone. A command
that still has live processes after the forced window is left untouched,
its entry is kept, and the stop returns an error. There is no raw-PID
fallback: a reused PID is never signaled.

## Platform guarantees
Identity verification and stop semantics follow the platform policy:
Linux and macOS compare process start times; other Unix platforms have
no start-time support, so launch-time termination of the tool's own
commands uses the unverified fallback with a one-time warning, and a
stop of an unverifiable entry requires the explicit override. Windows
detached processes have no console, so their graceful phase is best
effort; forced whole-tree termination after the grace period is the
guarantee. See `.agents/process-management.md` and the platform policy
matrix in the feature data model.

## Shell mode

The shell is chosen per command: `Command.Shell` enables shell mode and
`Command.ShellPath` names the shell (empty means `/bin/sh` on Unix-like
systems and `cmd.exe` on Windows). `SHELL` is never consulted. On Windows the
arguments are encoded for `cmd.exe` and `CommandLineToArgvW`, so they arrive
byte for byte, except for percent references to set variables, which
`cmd.exe` expands; the launcher logs a warning naming the argument position
and the reference before such a command starts.

## Interrupted runs

`Runner.Run` returns an error wrapping `context.Canceled` when the context is
canceled or the process receives a signal before every command was started.
The error names every command that was not started, and no process is started
after the interruption. An interruption that leaves no command to report — it
arrives after the last command was started, or while a readiness probe runs —
is reported all the same, so the run never ends as a successful one. The
commands that were already started are not stopped: a detached process is
released and outlives the run, while a process that runs without detaching is
a child of the tool and is terminated with the run.
