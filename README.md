# Launch Maestro

Console utility for parallel command execution from YAML configuration. It launches processes in detached mode and exits after starting all commands, taking delays and dependencies into account.

## Features

- **Parallel execution** — commands run simultaneously taking dependencies into account
- **Dependencies** — set order via `depends_on` (topological sort)
- **Delays** — `delay` before launching each command
- **Timeouts** — `timeout` for commands not running detached
- **Environment variables** — support for `${VAR}` and `$VAR` in config
- **Working directory** — `cwd` for each command
- **Shell mode** — `shell: true` for pipelines and complex commands
- **Detached mode** — `detach: true` (default) launches processes detached from terminal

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
launch-maestro-cli -version

# Configuration management

# Create a new empty config file (defaults to launch-maestro.yaml)
launch-maestro-cli init
launch-maestro-cli init -config my-config.yaml
# Overwrite an existing config file
launch-maestro-cli init -config config.yaml --force

# Add a command to an existing config
launch-maestro-cli add -config config.yaml -name "my-app" -cmd "./my-app" --args "--port,8080" --delay 1 --detach=false
launch-maestro-cli add -config config.yaml -name "migrations" -cmd "goose" -args "up" --depends_on "database" --timeout 30

# Remove a command from a config by name
launch-maestro-cli remove -config config.yaml -name "my-app"

# Stop a detached command by name
launch-maestro-cli stop -config config.yaml -name "my-app"

# Stop all detached commands from the config
launch-maestro-cli stop-all -config config.yaml
```

### `add` command flags

| Flag | Type | Default | Description |
|------|------|---------|-------------|
| `-config` | string | required | Path to YAML configuration file |
| `-name` | string | required | Unique command name |
| `-cmd` | string | required | Executable file or command |
| `-args` | string | | Command arguments (single value or comma-separated list) |
| `--delay` | number (seconds) | | Launch delay in seconds (fractions allowed, e.g. `0.5`) |
| `--timeout` | number (seconds) | | Execution timeout in seconds (for `detach: false`) |
| `--detach` | bool | `true` | Run in background |
| `--shell` | bool | `false` | Run via shell |
| `--env` | string | | Environment variables as `KEY=VAL`, comma-separated |
| `-cwd` | string | | Working directory |
| `--depends_on` | string | | Dependency names, comma-separated |

### `stop` command flags

| Flag | Type | Required | Description |
|------|------|----------|-------------|
| `-config` | string | ✓ | Path to YAML configuration file |
| `-name` | string | ✓ | Command name to stop |

### `stop-all` command flags

| Flag | Type | Required | Description |
|------|------|----------|-------------|
| `-config` | string | ✓ | Path to YAML configuration file |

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

### Command fields

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `name` | string | ✓ | Unique command name |
| `cmd` | string | ✓ | Executable file or command |
| `args` | []string | | Command arguments |
| `delay` | number (seconds) | | Delay before launch in seconds (fractions allowed, e.g. `0.5`, `1.25`) |
| `timeout` | number (seconds) | | Execution timeout in seconds (fractions allowed, e.g. `0.5`, `1.25`) (for `detach: false`) |
| `depends_on` | []string | | Command names that must launch first |
| `env` | map[string]string | | Environment variables |
| `cwd` | string | | Working directory |
| `detach` | bool | | Run in background (default `true`) |
| `shell` | bool | | Run via shell (default `false`) |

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
