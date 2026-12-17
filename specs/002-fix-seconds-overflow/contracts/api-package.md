# Contract: the public `api` package

**Feature**: `002-fix-seconds-overflow` | **Spec**: `specs/002-fix-seconds-overflow/spec.md`
**Date**: 2026-12-16

The public `api` package is the only surface of the project that other Go
modules may import. This feature does not change it.

## What does not change

| Item | State |
|---|---|
| The exported types (`Config`, `Command`, `StringOrList`, `DelaySeconds`, `TimeoutSeconds`, `HealthCheck`) | Unchanged — they are aliases of the types in `internal/config` |
| The exported functions (`LoadConfig`, `LoadConfigRaw`, `NewConfig`, `SaveConfig`, `Validate`, `Order`, `AddCommand`, `RemoveCommand`) | Unchanged in signature and in behavior, except for the file-reading functions described below |
| The exported `Runner` and its options | Unchanged |
| The YAML configuration schema | Unchanged |
| The command-line flags | Unchanged |
| The runtime dependencies | Unchanged — the feature adds none (FR-012) |

## What changes

`api.LoadConfig` and `api.LoadConfigRaw` read a configuration file through
`config.Load` and `config.LoadRaw`, so a file that holds a duration value
outside the accepted range is refused with the same explicit error as the
command-line tool (FR-019, SC-014).

| Situation | Result |
|---|---|
| The file holds a duration value outside the accepted range | The same error as the command line: the setting, the value as written, the command and the accepted range |
| The file holds several such values | One error that names all of them |
| The file holds no such value | Unchanged — the configuration is returned exactly as before |

The error is an ordinary Go error. A consumer inside the module recognizes the
refusal with `errors.Is` against `config.ErrSecondsOutOfRange`. A consumer
outside the module cannot import `internal/config` at all, so it reads the
message; the sentinel is not re-exported, because the exported surface of
`api` does not change (FR-013).

## What is out of scope

A program that builds a configuration in memory instead of reading one from a
file keeps the contract it has today: the guard is applied where the file is
read, not where a duration is put into a structure. Refusing such a value
would change what the public library accepts, which the project's rules treat
as a major-version decision and therefore belongs in its own change.
