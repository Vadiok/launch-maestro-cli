# Launch Maestro

Console utility for parallel command execution from YAML configuration. It launches processes in detached mode and exits after starting all commands, taking delays and dependencies into account.

## Features

- **Parallel execution** — commands run simultaneously taking dependencies into account
- **Dependencies** — set order via `depends_on` (topological sort), optionally waiting for readiness via `health_check`
- **Health checks** — `depends_on` waits until a `health_check` probe succeeds, not just until the process starts
- **Delays** — `delay` before launching each command
- **Timeouts** — `timeout` for commands not running detached
- **Environment variables** — support for `${VAR}` and `$VAR` in config
- **Working directory** — `cwd` for each command
- **Shell mode** — `shell: true` for pipelines and complex commands (the documented shell of the platform: `/bin/sh` on Unix-like systems, `cmd.exe` on Windows; a command may name its own shell with `shell_path`)
- **Detached mode** — `detach: true` (default) launches processes detached from terminal
- **Strict config parsing** — unknown YAML fields are rejected; non-fatal problems are reported as warnings

## Installation

```bash
go install github.com/vadiok/launch-maestro-cli/cmd/launch-maestro-cli@latest
```

Or build locally:

```bash
make build
./bin/launch-maestro-cli -config config.yaml
```

Contributions that add dependencies follow [`.agents/dependency-policy.md`](.agents/dependency-policy.md).

## Usage

```bash
# Run commands from a YAML configuration file
launch-maestro-cli -config config.yaml
launch-maestro-cli -config /path/to/config.yaml

# When -config is omitted, ./launch-maestro.yaml is used
launch-maestro-cli

# Stop the processes that are already running for the config and launch it again
launch-maestro-cli -config config.yaml -restart

# Show version (flag or subcommand)
launch-maestro-cli -version
launch-maestro-cli version

# Configuration management (all subcommands honor the global -config flag
# or their own -config flag; both default to ./launch-maestro.yaml)

# Create a new empty config file (defaults to launch-maestro.yaml)
launch-maestro-cli init
launch-maestro-cli init -config my-config.yaml
# Overwrite an existing config file
launch-maestro-cli init -config config.yaml --force

# Add a command to an existing config
launch-maestro-cli add -config config.yaml -name "my-app" -cmd "./my-app" --args "--port 8080" --delay 1 --detach=false
launch-maestro-cli add -config config.yaml -name "migrations" -cmd "goose" --args "up" --depends_on "database" --timeout 30

# List configured commands
launch-maestro-cli list -config config.yaml

# Validate a config file without launching anything
launch-maestro-cli validate -config config.yaml

# Remove a command from a config by name
launch-maestro-cli remove -config config.yaml -name "my-app"
# Also remove commands that depend on "my-app"
launch-maestro-cli remove -config config.yaml -name "my-app" --cascade

# Show which detached processes tracked by the PID file are still running
launch-maestro-cli status -config config.yaml

# Stop a detached command by name
launch-maestro-cli stop -config config.yaml -name "my-app"

# Stop all detached commands recorded in the PID file
launch-maestro-cli stop-all -config config.yaml
```

### Global `-config` flag

The global `-config` flag can be placed before the subcommand. Subcommands
inherit it unless they define their own `-config`:

```bash
# Equivalent:
launch-maestro-cli -config config.yaml list
launch-maestro-cli list -config config.yaml
```

If neither is provided, `./launch-maestro.yaml` is used.

### Global `-restart` flag

A configuration whose processes are still running is not launched a second
time, because that would overwrite the PID file and orphan the running
processes. The launch is refused with a hint to stop the processes first.
A command that is tracked (its identity was confirmed) or that is
unverifiable but still alive blocks the launch; the refusal names the
commands and gives hints: `stop-all`, followed by one hint per command
(`stop <name>` for a tracked command, `stop <name>
--force-unverified` for an unverifiable one). Commands that are verified
gone or whose PID was reused do not block.

```bash
launch-maestro-cli -config config.yaml stop-all
```

For example, with a tracked command `api` still running, the refusal message is:

```text
Error: error running commands: commands are already running: api; stop-all; stop api
```

The global `-restart` flag stops the running processes of the configuration
and launches it again:

```bash
launch-maestro-cli -config config.yaml -restart
```

`-restart` stops the tracked commands first. A command whose identity cannot
be verified is left untouched by a restart: it is not stopped without
`--force-unverified`. When any command is left untouched and may still be
alive, the restart refuses the launch: the affected commands are named,
their entries are preserved, and the invocation exits non-zero:

```text
Error: error running commands: commands are already running: legacy; stop legacy --force-unverified
```

`-restart` is only valid for the main command (no subcommand). Using it with
a subcommand such as `list` or `stop-all` is rejected with a clear usage
error and exit code 2:

```bash
launch-maestro-cli -restart list   # rejected: usage error, exit code 2
```

### Logging

The tool writes structured logs to standard error as JSON. The default level is
`Info`: entries record the command name and PID, never the command's argument
values or full command line.

The working directory (`cwd`), detach mode (`detach`), and full command-line
details (the `full_cmd` field) are logged only at `Debug` level. Values supplied
through a command's `env` field are never written to logs at any level.

Debug logging is opt-in. The CLI does not expose a log-level flag yet; the
global `-log-level` and `-log-format` flags are tracked as FEA-04. Go API
consumers can enable Debug logging by passing a `*slog.Logger` configured at
Debug level to `api.WithLogger`:

```go
log := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug}))
runner, err := api.NewRunner(cfg, api.WithLogger(log))
if err != nil {
	// a nil configuration is rejected at creation
	return err
}
```

### `add` command flags

| Flag | Type | Default | Description |
|------|------|---------|-------------|
| `-config` | string | global `-config` or `./launch-maestro.yaml` | Path to YAML configuration file |
| `-name` | string | required | Unique command name |
| `-cmd` | string | required | Executable file or command |
| `-args` | string | | Command arguments, parsed shell-like (quotes and backslashes supported, e.g. `--args '--msg "hello world"'`) |
| `--delay` | number (seconds) | | Launch delay in seconds (fractions allowed, e.g. `0.5`) — must be within the representable range (see below) |
| `--timeout` | number (seconds) | | Execution timeout in seconds (for `detach: false`) — must be within the representable range (see below) |
| `--detach` | bool | `true` | Run in background |
| `--shell` | bool | `false` | Run via shell |
| `--shell_path` | string | | Shell to run the command through, e.g. `/bin/bash` (only with `--shell`; without it the setting has no effect and `add` reports it) |
| `--env` | string | | Environment variables as `KEY=VAL`, comma-separated; items are trimmed, values are trimmed, duplicate keys use the last value, and malformed items (missing `=`, empty key, or a key containing whitespace) are rejected |
| `-cwd` | string | | Working directory |
| `--depends_on` | string | | Dependency names, comma-separated; items are trimmed and empty items are dropped |

Note: unlike `depends_on`, `--args` is not comma-separated. A comma is a literal
character; use shell-style quoting for arguments containing spaces, e.g.
`--args '--tags "a, b" --verbose'`.

The `list` command loads the configuration with `LoadRaw` and prints it as
written: `${VAR}` placeholders are shown as written and resolved values are
never printed.

### `remove` command flags

| Flag | Type | Default | Description |
|------|------|---------|-------------|
| `-config` | string | global `-config` or `./launch-maestro.yaml` | Path to YAML configuration file |
| `-name` | string | required | Unique command name to remove |
| `--cascade` | bool | `false` | Also remove commands that depend on the removed command (directly or transitively) |

### `status` command

Reads the PID file (`<config>.pids.json`, written when commands are launched) and
reports each tracked process: a command whose identity was confirmed is shown
as `running`; a command whose identity cannot be verified but whose process is
alive is shown as `unverifiable`. The table has the columns `NAME`, `PID`,
`STATUS`. Entries for processes that are gone or whose PID was reused are
removed from the PID file; entries that cannot be verified are kept, because
their process may still be alive.

### `stop` / `stop-all` commands

Stop detached processes recorded in the PID file. `stop` targets one command
by name; `stop-all` stops everything recorded for the config. The whole
process group of a command is signaled, so its children are stopped as well.

A stop waits for the whole process group to disappear:

1. The identity of the tracked entry is confirmed using the launch-time
   start time. A reused or already-gone identity reports the command as
   already stopped and removes the entry; an unverifiable identity is
   left untouched unless `--force-unverified` is given.
2. One verified graceful group signal is delivered (on Unix: `SIGTERM`
   to the process group; on Windows: a console control event where a
   console is attached, then `taskkill /T` without `/F`).
3. The tool waits for the whole process group to disappear within the
   stop grace period (10 s by default; on Windows the process tree — the
   leader and all of its descendants — is the unit of the wait).
   Escalation to a verified forced
   group signal (`SIGKILL` to the process group on Unix;
   `taskkill /T /F` on Windows) happens only after that grace period.
4. The command is reported as stopped only after the whole process group
   is gone. A command that still has live processes after the forced
   window is left untouched: an error is returned and its tracking
   entry is kept.

`stop-all` stops the commands in reverse dependency order, so a command is
stopped before the commands it depends on. The commands of one dependency
level are stopped in parallel, so the total wait does not grow with the
number of commands.

The PID file records the start time of every process, so a PID that was
reused by an unrelated process after the tracked one exited is never
signaled.

Which identity check the tool uses, and which signals are available, depends
on the platform:

| Platform | Identity check | Group liveness | Graceful signal | Forced escalation | Notes |
|----------|----------------|----------------|-----------------|-------------------|-------|
| Linux | start time of the process instance (via `/proc`), pinned with a pidfd handle; the start time must match | the whole process group (`kill(-pgid, 0)`) | verified group `SIGTERM` | verified group `SIGKILL` after the grace period | exact identity and group liveness; no raw-PID fallback |
| macOS | start time via `sysctl`; no pidfd | the whole process group | verified group `SIGTERM` | verified group `SIGKILL` after the grace period | same as Linux |
| Other Unix | start time unavailable | the whole process group | verified only for tracked entries; launch-time termination of the tool's own commands uses the unverified fallback with a one-time warning | verified group `SIGKILL` after the grace period | reduced identity guarantee; stop of an unverifiable entry requires `--force-unverified` |
| Windows | creation time via `GetProcessTimes`; liveness via the process handle (exit code 259 is disambiguated with `WaitForSingleObject` / `GetProcessTimes`) | the whole process tree: the leader or any descendant, via a toolhelp process snapshot | console control event (`CTRL_BREAK_EVENT`) where a console is attached, then `taskkill /T` without `/F`; no leader-only forced kill during the grace period | `taskkill /T /F` after the grace period | a detached process (`DETACHED_PROCESS`) has no console, so the graceful phase is best effort and the forced whole-tree termination after the grace period is the guarantee |

There is no raw-PID fallback: when the process group no longer exists, the
command is reported as already stopped, and a PID that was reused by an
unrelated process is never signaled. Where a pinned handle cannot be opened
— for example when the process does not belong to the user — the
start-time comparison is the only protection, the same as on the platforms
that have no handle.

A process whose identity cannot be verified — for example an entry written by
an older version of the tool, which carries no start time — is not signaled
either: the warning is printed on standard error, the entry stays in the PID
file, and the command is reported as *not* stopped. Such an entry is shown
as `unverifiable` by `status`, is kept by `status`, and blocks a new launch.
Pass `--force-unverified`
to signal it anyway:

```bash
launch-maestro-cli stop -config config.yaml -name "my-app" --force-unverified
```

The override prints a loud warning before the signal, so it is never silent.

Stopping a command that is not tracked is not an error: the warning is
printed on standard error and the command exits with status 0. When
`stop-all` finds no tracked process, it reports that there is nothing to
stop and also exits with status 0. The success line on standard output is
printed only when a process was stopped; when some of the tracked processes
were left untouched, `stop-all` reports how many of them were not stopped
instead of claiming that all commands stopped.

If the PID file cannot be parsed, the launch is refused and the file is left
untouched, so that the processes it tracks are not orphaned. Fix or remove
the file to launch again.

A PID file that holds the JSON value `null`, or an entry whose value is
`null`, is not broken: it is treated as an empty set of tracked processes,
a warning naming the file is printed on standard error, and the launch
proceeds. The entries without a process identity are dropped, and the file
is repaired when the tool writes it next, so reading it alone leaves it
unchanged.

### Locking

The tool serializes store updates with a short advisory lock on the pid
store update lock file, and serializes a launch (the store reload, the
running-command check and the launch itself) with a separate launch lock
file. The store update lock is `<store>.lock`, that is
`<config>.pids.json.lock`; the launch lock is `<store>.launch.lock`,
that is `<config>.pids.json.launch.lock`. The launch lock is acquired
with a context-aware, non-blocking poll, so a canceled wait aborts
promptly; `status`, `stop` and `stop-all` do not wait for a launch that
spans a delay or a long attached command. When advisory locking is
unavailable on the platform or filesystem, a warning is logged naming
the affected path (the store update lock file for store updates, the
launch lock file for launches), and the store update or launch
proceeds with the caveat that concurrent invocations may race.

### `validate` command

Parses the config, reports unknown fields and validation errors, and prints
warnings for settings that have no effect. Exits non-zero on invalid configs.

## Configuration

Create a YAML file with a list of commands:

```yaml
commands:
  - name: "my-app"
    cmd: "./my-app"
    args: ["--port", "8080"]
    delay: 1
    env:
      ENV: "production"
    cwd: "/opt/my-app"
    detach: true
```

Unknown fields (e.g. `depend_on` instead of `depends_on`) are rejected with an
error. Settings that have no effect produce warnings, for example a `timeout`
on a detached command (detached is the default, so it counts as a warning
unless `detach: false` is set explicitly).

### Duration range

`delay`, `timeout`, `health_check.interval` and `health_check.timeout` are
numbers of seconds, and the same range applies to the `--delay` and
`--timeout` options of `add`:

| Bound | Value |
|-------|-------|
| Smallest | `0.000000001` (one nanosecond) |
| Largest | `9223372036.854775` (about 292 years) |

A value outside that range cannot be honored as a length of time, so it is
rejected with an error instead of being accepted and then ignored. The error
names every offending setting, the value as written, the command it belongs
to and the accepted range:

```text
invalid duration values: command "api": delay: 1e10 is larger than the largest representable duration (accepted range: 0.000000001s to 9223372036.854775s)
```

No command is started while such a value is present. A `stop` or `stop-all`
invocation still stops the tracked processes, and reports the refused values
as a warning.

Behavior change in the next release: a duration outside the range above used
to be accepted and then ignored, which silently turned a `delay` into no delay
and a `timeout` into no timeout at all. Such a value is now rejected with the
error shown above, and a configuration file that holds one is refused by every
command, `add` and `remove` included, so the offending number has to be
corrected by hand.

Config files are written atomically (temporary file + rename) with `0600`
permissions, since they may contain secrets in `env`.

### Command fields

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `name` | string | ✓ | Unique command name |
| `cmd` | string | ✓ | Executable file or command |
| `args` | []string | | Command arguments (a single string or a list) |
| `delay` | number (seconds) | | Delay before launch in seconds (fractions allowed, e.g. `0.5`, `1.25`) — must be within the representable range (see above) |
| `timeout` | number (seconds) | | Execution timeout in seconds (fractions allowed, e.g. `0.5`, `1.25`) (for `detach: false`) — must be within the representable range (see above) |
| `depends_on` | []string | | Command names that must launch first |
| `health_check` | object | | Probe used to decide when the command is *ready* (see below) |
| `env` | map[string]string | | Environment variables |
| `cwd` | string | | Working directory |
| `detach` | bool | | Run in background (default `true`) |
| `shell` | bool | | Run via shell (default `false`). The `cmd` field is passed to the shell as a raw command string, so shell operators keep working; the `args` are encoded for the shell of the platform, so each of them reaches the command byte for byte (see [Shell mode](#shell-mode)) |
| `shell_path` | string | | Shell used when `shell` is `true` (default: `/bin/sh` on Unix-like systems, `cmd.exe` on Windows). The choice is made per command. Has no effect when `shell` is `false` |

### Shell mode

With `shell: true` the `cmd` field is passed to the shell as a raw command
string and is never quoted, so pipelines and the other operators keep working.
The `args` are appended to that string, and each of them is encoded so that it
reaches the command byte for byte.

The shell is chosen per command:

| Platform | Default shell | Flags |
|----------|---------------|-------|
| Linux, macOS, the other Unix-like systems | `/bin/sh` | `-c` |
| Windows | `cmd.exe` | `/S /C` |

The environment variable `SHELL` is never consulted: the shell of the login
environment may be `fish`, `nushell` or `csh`, whose `-c` and quoting rules
differ from POSIX, so one configuration would behave differently on two
machines. A command that needs another shell names it with `shell_path`:

```yaml
commands:
  - name: "with-bash"
    cmd: "./my-app --flag"
    shell: true
    shell_path: "/bin/bash"

  - name: "with-the-default"
    cmd: "./my-app --flag"
    shell: true
```

On Unix-like systems every argument is wrapped in single quotes, and a single
quote inside it is written as `'\''`, so the shell neither expands nor
interprets the argument.

On Windows the argument is read by two parsers: the program reads the command
line with the rules of `CommandLineToArgvW`, and `cmd.exe` reads it first. The
encoding serves both: an argument that carries a space, a tab or a double quote
is wrapped in one pair of double quotes, `"` becomes `\"`, and the backslashes
in front of a `"` are doubled; every metacharacter that `cmd.exe` would act on
outside a quoted region (`&`, `|`, `<`, `>`, `^` and the newline) is escaped
with `^`; and the whole payload is wrapped in one pair of double quotes and
handed to `cmd.exe /S /C`.

Two limitations remain on Windows:

- `cmd.exe` expands a percent reference to a variable that is set — including a
  variable that is set to an empty value — and no quoting prevents it. When an
  argument contains such a reference and the variable is set in the environment
  of the command, a warning that names the command, the position of the
  argument and the reference itself (never the text of the argument) is printed
  on standard error before the command starts, and the run continues. A
  reference to a variable that is not set reaches the command unchanged, and so
  does `!VAR!`, because the delayed expansion of `cmd.exe` is off by default.
- A `shell_path` that names another shell on Windows replaces `cmd.exe`, and
  the arguments then follow the quoting rules of that shell.

### Environment variables

`$VAR` and `${VAR}` are expanded in `cmd`, `args`, `cwd` and in the values of
the `env` map. A reference is resolved against the environment of the process
and against the `env` map of the command, where the map takes precedence:

```yaml
commands:
  - name: "app"
    cmd: "$HOME/.local/bin/my-app"
    env:
      HOST: "localhost"                 # a plain value
      PORT: "8080"
      URL: "http://$HOST:$PORT"         # refers to the other keys of the map
      PATH: "$HOME/.local/bin:$PATH"    # refers to the inherited value
```

A reference to a variable that is not set expands to an empty string and is
reported as a warning. Use `${VAR:?message}` to make the configuration fail
instead:

```yaml
    args: ["--port", "${APP_PORT:?the port is required}"]
```

The forms resolve as follows:

1. `$VAR` and `${VAR}` expand to the value of the variable. A variable that is
   set to an empty value expands to an empty string without a warning; only a
   variable that is not set is reported.
2. `${VAR:-default}` expands to the value of the variable when it is set to a
   non-empty value, and to the default otherwise — so the default is used both
   for a variable that is not set and for one that is set to an empty value.
3. The default of `${VAR:-default}` is resolved only when it is used, so
   `${A:-${B}}` resolves `B` only when `A` is unset or empty.
4. `${VAR:?message}` fails the configuration when the variable is not set or is
   set to an empty value.
5. `$$` is a literal dollar sign and is not expanded.

Environment placeholders are expanded exactly once when the configuration
is loaded or when the runner accepts a programmatically constructed
configuration: `api.LoadConfig` expands and `api.LoadConfigRaw` keeps the
placeholders; `api.NewRunner` applies the same defaults (detach: true,
health-check interval 1 s / timeout 10 s) and expands raw placeholders
exactly once, so an already expanded configuration is not expanded a
second time.

A file with several YAML documents is rejected: the configuration must be a
single document. Every second document is rejected, also when it is empty or
holds no commands at all. A `---` separator as the final line of the file is
tolerated and does not count as a second document.

The forms `${VAR:-default}` and `${VAR:?message}` are supported. Every other
form, such as `${VAR:=default}` or `${VAR:+alternative}`, is not: it expands to
an empty string and is reported as a warning that names the command and the
form, so a configuration that relies on it does not fail silently.

### Health checks

`depends_on` waits until the dependency has *started*. Add a `health_check` to
wait until it is actually *ready* (accepting connections, migrations applied, …)
before launching dependent commands:

```yaml
commands:
  - name: "database"
    cmd: "postgres"
    health_check:
      command: ["pg_isready", "-h", "localhost"]   # or a single string: "pg_isready"
      interval: 1    # seconds between probes (default 1)
      timeout: 10    # seconds to wait for readiness (default 10)

  - name: "migrations"
    cmd: "goose"
    args: ["up"]
    depends_on: ["database"]
```

The probe command is executed directly (not via a shell) and is considered
successful when it exits with code 0. If the probe does not succeed within
`timeout`, the command is marked as failed and dependent commands are not
launched. A timed-out or canceled probe terminates the whole probe process
tree: the probe process and any children it spawned are signaled with
SIGTERM, then escalated to SIGKILL after the grace period, so no probe
process outlives the readiness check.

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `health_check.command` | string or list of strings | ✓ | Probe command (argv). A single string is executed as the binary name |
| `health_check.interval` | number (seconds) | | Seconds between probes (default `1`) — must be within the representable range (see above) |
| `health_check.timeout` | number (seconds) | | Seconds to wait for readiness before failing (default `10`) — must be within the representable range (see above) |

### Example with dependencies

```yaml
commands:
  - name: "database"
    cmd: "docker"
    args: ["run", "-d", "postgres"]
    detach: true

  - name: "migrations"
    cmd: "goose"
    args: ["up"]
    depends_on: ["database"]
    detach: false

  - name: "api-server"
    cmd: "./api-server"
    depends_on: ["migrations"]
    detach: true

  - name: "worker"
    cmd: "./worker"
    depends_on: ["database"]
    detach: true
```

In this example:

1. `database` starts first
2. Then `migrations` (waits for completion, since `detach: false`)
3. `api-server` and `worker` start in parallel

## Exit status

| Code | Meaning |
|------|---------|
| `0` | The invocation did what it was asked to do: every command was started, every requested process was stopped (or was already gone, or was deliberately left untouched), a `stop` of an untracked command reported a warning, or `-version` printed the version |
| `1` | An error was printed on standard error: an invalid or refused configuration, a command that failed to start or failed its health check, or the run was interrupted (`SIGINT` or `SIGTERM`) |
| `2` | A usage error: an unknown flag, a missing flag value, an invalid boolean, an unknown subcommand, `-restart` used with a subcommand, a missing required flag, or a malformed environment key. Usage errors are classified by type, not by message text, so an operational error whose message resembles a usage error exits with status 1 |

An interrupted run (`SIGINT` or `SIGTERM`) starts no further process: every
command that was not started is named in the error and in a structured log
entry, and the tool exits with status 1:

```text
Error: error running commands: run interrupted: 2 commands were not started: api, web: context canceled
```

The commands that were already started are not stopped by the interruption:

- a command with `detach: true` is released, so it outlives the run;
- a command with `detach: false` is a child of the tool, so it is terminated
  together with the run, after a grace period.

An interruption that arrives after the last command was started leaves no
command to report; the run still fails, and the report says
`run interrupted: no command was started after the interruption`. An
interruption that arrives while a readiness probe runs reports the command as a
failed health check, for example
`command "db" health check failed: context canceled`, together with the
interruption.

## Docker

```bash
make docker-build                                    # Build the image
docker run --rm -v "$PWD:/work" launch-maestro-cli -config /work/config.yaml
```

The version of the binary is passed to the image as a build argument, so
`launch-maestro-cli -version` reports the version the image was built from
instead of `dev`.

The CLI is the entry point of the container: when it exits, the container
stops and the detached commands it started die with it. Use commands with
`detach: false` for the ones that must keep running in the container.

## Development

```bash
make test          # Run tests
make lint          # Run all configured linters
make fmt           # Apply the project formatting standard
make fmt-check     # Verify formatting, fail on any diff (no writes)
make build         # Build
make coverage      # Run tests with coverage report
make cross-build   # Cross-build for multiple platforms
make docker-build  # Build Docker image
```

Formatting is part of the required quality gates. `make fmt` applies the standard and
`make fmt-check` verifies it without modifying files; the `lint` job in CI runs
`make fmt-check` before the linter, so unformatted code cannot be merged. `.golangci.yml`
is the authoritative configuration for both formatting and linting: it enables `gofumpt`,
`goimports` with `github.com/vadiok/launch-maestro-cli` as the local import prefix, and
`gci` import grouping, and `golangci-lint run` reports formatter findings as issues.

## License

GNU General Public License v3
