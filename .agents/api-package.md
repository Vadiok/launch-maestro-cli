# API Package

Public Go API for external libraries (e.g., Wails GUI).

## Key Types
- `api.Config` — alias for `config.Config`
- `api.Command` — alias for `config.Command`
- `api.HealthCheck` — alias for `config.HealthCheck` (readiness probe of a command)
- `api.StringOrList`, `api.DelaySeconds`, `api.TimeoutSeconds` — aliases for the matching config types
- `api.Runner` — launches commands from config
- `api.LoadConfig(path)` — load YAML config (expands env vars, applies defaults)
- `api.LoadConfigRaw(path)` — load YAML config for editing (keeps `${VAR}` placeholders)
- `api.SaveConfig(cfg, path)` — save config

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
runner := api.NewRunner(cfg)
err := runner.Run(ctx)
```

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
