# Contract: CLI Command Schema

Date: 2027-01-02 | Status: Phase 1 design | **Frozen for this phase** (behavior-preserving, FR-011)

This contract documents the user-visible CLI surface. It must NOT change in this refactor; it changes only in FEA-20. The README remains the user-facing documentation; this contract is the implementation-facing mirror used to verify byte-identical behavior.

## Global flags (before subcommand)

| Flag | Type | Default | Notes |
|---|---|---|---|
| `-config <path>` | string | `""` → `defaultConfigPath` | config file path, inherited by subcommands |
| `-version` | bool | false | print version, exit 0 (`main.go:135`) |
| `-restart` | bool | false | stop already-running processes before `run` (`main.go:136`) |

## Subcommands (dispatch map, `main.go:177–186`)

| Subcommand | Flags | Exit codes |
|---|---|---|
| `init` | `-config`, `-force` (overwrite existing config) | 0/1/2 |
| `add` | `-config`, `-name`, `-cmd`, `-args`, `-delay`, `-timeout`, `-detach` (default true), `-shell` (default false), `-shell_path`, `-env` (`KEY=VAL,...`), `-cwd`, `-depends_on` (comma-separated) | 0/1/2 |
| `remove` | `-config`, `-name`, `-cascade` (also remove dependents) | 0/1/2 |
| `stop` | `-config`, `-name` | 0/1/2 |
| `stop-all` | `-config` | 0/1/2 |
| `list` | `-config` | 0/1/2 |
| `status` | `-config` (command name positional) | 0/1/2 |
| `validate` | `-config` | 0/1/2 |
| `version` | none | 0 |
| `run` | global flags only | 0/1/2 |

Exact help strings, output text, and streams are defined by the current implementation and its tests (`cmd/launch-maestro-cli/main_test.go`), which are the authoritative oracle. Any drift is a defect. Unknown subcommand → usage error (exit 2, `errUnknownCommand`).

## Invariants (this refactor)

1. Dispatch map entries and their wiring are byte-identical (spec edge case 3).
2. Flag registration moves next to each subcommand in `internal/cli/<sub>.go` (FR-008) but registers the identical flag set, names, defaults, and help strings.
3. Output streams (stdout for data, stderr for errors: `Error: <err>` via `reportError`) are unchanged.
4. Exit codes follow [error-taxonomy.md](./error-taxonomy.md) unchanged; flag parse errors wrap into the typed usage error exactly as today.

## Verification

`go test -race ./...` with the unmodified existing test suite is the primary contract check; see [quickstart.md](../quickstart.md) for the manual pass.
