# Contract: the command line and the public package

**Feature**: `006-fix-review-bugs` | **Spec**: `specs/006-fix-review-bugs/spec.md`
**Date**: 2026-12-18

This contract covers the two additions to the user-facing surfaces of the
tool: the flags of the command line and the exported surface of the public
`api` package. Everything else stays as it is.

## The flags of the command line

### `add --shell_path`

| Flag | Type | Default | Description |
|---|---|---|---|
| `--shell_path` | string | the documented default of the platform | The shell that runs the command in shell mode |

The flag carries the same value as the `shell_path` field of the configuration:

```bash
launch-maestro-cli add -config config.yaml -name "my-app" -cmd "./my-app" \
    --shell --shell_path "/bin/bash"
```

The flag has an effect only together with `--shell`; without it the command
produces the warning that a setting without an effect produces.

### `stop --force-unverified`

| Flag | Type | Default | Description |
|---|---|---|---|
| `--force-unverified` | bool | `false` | Stop the process even though its identity cannot be verified |

```bash
launch-maestro-cli stop -config config.yaml -name "my-app" --force-unverified
```

The flag applies to the one named command. Before the process is signaled, the
tool writes a loud warning that names the command and states that the identity
could not be verified — see `contracts/process-stopping.md`.

`stop-all` does not get the flag.

### What does not change

- The global flags `-config`, `-version` and `-restart` stay as they are.
- The flags of the other subcommands stay as they are.
- The exit statuses stay as they are: 0 for a successful invocation, 1 for a
  failure, 2 for a flag that cannot be parsed.

## The public `api` package

### The new method

```go
// StopUnverified stops the tracked process even when its identity cannot be
// verified, for example an entry that was written by an older version of the
// tool. It warns loudly before it signals the process.
func (r *Runner) StopUnverified(ctx context.Context, name string) error
```

The method is the equivalent of `stop --force-unverified` on the command line.

### What does not change

- `Runner.Stop(ctx, name)` keeps its signature and its behavior: it refuses to
  signal a process whose identity cannot be verified.
- `Runner.StopAll(ctx)` keeps its signature and its behavior: it has no
  override.
- The type aliases (`Config`, `Command`, `StringOrList`, `DelaySeconds`,
  `TimeoutSeconds`, `HealthCheck`) keep their meaning. `Command` gains the
  `ShellPath` field, which is additive: a program that builds a `Command` with
  the field names still compiles, and the field is empty unless it is set.
- The constructor, the options (`WithLogger`, `WithWriter`, `WithPIDStore`,
  `WithStartCallback`, `WithStopCallback`) and the rest of the exported surface
  stay as they are.

Because the exported surface of a released library is not changed in place, the
override is a new method and not a new parameter of `Stop`.

## The configuration schema

| Field | Type | Required | Description |
|---|---|---|---|
| `shell_path` | string | | The shell that runs the command in shell mode |

The field is optional and additive. A configuration that does not use it stays
valid; a configuration that uses it is rejected by the versions of the tool
that predate it, because they reject the fields they do not know.

The defaults of the other fields do not change: `detach` stays `true` and
`shell` stays `false`.

## What the change does not do

- It does not change the output of the `list` subcommand: `shell_path` does not
  get a column.
- It does not add a setting for the shell of a whole run: the shell is chosen
  per command.
- It does not change the signature of an exported method of the `api` package.
- It does not change the way a command that is created with `add` is written to
  the configuration file: the new field is written only when it is set.
