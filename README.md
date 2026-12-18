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
- **Shell mode** — `shell: true` for pipelines and complex commands (the shell of the platform: `sh`/`bash` on Unix, `cmd.exe` on Windows)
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
processes. The launch is refused with a hint to stop the processes first:

```bash
launch-maestro-cli -config config.yaml stop-all
```

The global `-restart` flag stops the running processes of the configuration
and launches it again:

```bash
launch-maestro-cli -config config.yaml -restart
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
| `--env` | string | | Environment variables as `KEY=VAL`, comma-separated |
| `-cwd` | string | | Working directory |
| `--depends_on` | string | | Dependency names, comma-separated |

Note: unlike `depends_on`, `--args` is not comma-separated. A comma is a literal
character; use shell-style quoting for arguments containing spaces, e.g.
`--args '--tags "a, b" --verbose'`.

### `remove` command flags

| Flag | Type | Default | Description |
|------|------|---------|-------------|
| `-config` | string | global `-config` or `./launch-maestro.yaml` | Path to YAML configuration file |
| `-name` | string | required | Unique command name to remove |
| `--cascade` | bool | `false` | Also remove commands that depend on the removed command (directly or transitively) |

### `status` command

Reads the PID file (`<config>.pids.json`, written when commands are launched) and
reports each tracked process as `running` or `stopped`. Entries for processes
that are no longer running are removed from the PID file.

### `stop` / `stop-all` commands

Stop detached processes recorded in the PID file. `stop` targets one command
by name; `stop-all` stops everything recorded for the config. The whole
process group of a command is signaled, so its children are stopped as well.
Processes are sent `SIGTERM` first and escalated to `SIGKILL` after a grace
period.

`stop-all` stops the commands in reverse dependency order, so a command is
stopped before the commands it depends on. The commands of one dependency
level are stopped in parallel, so the total wait does not grow with the
number of commands.

The PID file records the start time of every process, so a PID that was
reused by an unrelated process after the tracked one exited is never
signaled.

Stopping a command that is not tracked is not an error: the warning is
printed on standard error and the command exits with status 0. When
`stop-all` finds no tracked process, it reports that there is nothing to
stop and also exits with status 0. The success line on standard output is
printed only when a process was stopped.

If the PID file cannot be parsed, the launch is refused and the file is left
untouched, so that the processes it tracks are not orphaned. Fix or remove
the file to launch again.

A PID file that holds the JSON value `null`, or an entry whose value is
`null`, is not broken: it is treated as an empty set of tracked processes,
a warning naming the file is printed on standard error, and the launch
proceeds. The entries without a process identity are dropped, and the file
is repaired when the tool writes it next, so reading it alone leaves it
unchanged.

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
| `shell` | bool | | Run via shell (default `false`). The `cmd` field is passed to the shell as a raw command string, the `args` are quoted for the shell of the platform, so an argument with spaces stays a single word |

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

A file with several YAML documents is rejected: the configuration must be a
single document. Every second document is rejected, also when it is empty or
holds no commands at all. A `---` separator as the final line of the file is
tolerated and does not count as a second document.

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
launched.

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
make lint          # Run linters
make fmt           # Format code
make build         # Build
make coverage      # Run tests with coverage report
make cross-build   # Cross-build for multiple platforms
make docker-build  # Build Docker image
```

## License

GNU General Public License v3
