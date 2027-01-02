# Data Model: CLI Structure Refactor

Date: 2027-01-02 | Status: Phase 1 design

This refactor is behavior-preserving and introduces no persisted data. The entities below are in-code value objects and contracts only.

## Entities

### commandSpec (value object, `internal/cli/add.go`)

Replaces the 11 positional parameters of `buildCommand` (FR-001).

| Field | Type | Source | Notes |
|---|---|---|---|
| `name` | `string` | `-name` flag | command name; validated as today |
| `cmd` | `string` | `-cmd` flag | command executable |
| `args` | `string` | `-args` flag | shell-like argument string |
| `delay` | `string` | `-delay` flag | parsed via duration helper |
| `timeout` | `string` | `-timeout` flag | parsed via duration helper |
| `detach` | `bool` | `-detach` flag (default true) | unchanged default |
| `shell` | `bool` | `-shell` flag (default false) | unchanged default |
| `shellPath` | `string` | `-shell_path` flag | shell override |
| `env` | `string` | `-env` flag (`KEY=VAL,...`) | parsed via env helper |
| `cwd` | `string` | `-cwd` flag | working directory |
| `dependsOn` | `[]string` | `-depends_on` flag (comma-separated) | dependency names |

**Methods (FR-002)**:
- `spec.durations() (delay, timeout time.Duration, err error)` — wraps `config.ParseDurationSeconds`; parse failure → wrapped `usageError` (exit 2), identical message.
- `spec.environment() (map[string]string, err error)` — wraps existing `parseEnv`; malformed item → `newEnvVarUsageError` as today.

**Validation rules**: unchanged from current `add` behavior; the struct is a grouping, not a new validation layer.

**Construction**: `buildCommand(spec)` — single parameter. Adding a field touches only the struct, its flag registration in `add.go`, and `buildCommand`; no call-site misordering is possible (acceptance 2.2).

### Exit-code classification (`internal/cli/classify.go`)

Pure function `Classify(err error) int`, the single decision point (FR-003):

```
err == nil                          → 0
errors.As(err, *usageError)         → 2   // flag parse errors (wrapped), unknown
                                        // subcommand, invalid values
anything else (operational)         → 1   // config load/validate, launch, stop,
                                        // PID store, signal-initiated failure
```

- Interruption (SIGINT/SIGTERM) resolves through the existing run path into `nil`→0 or an operational error→1, exactly as today; classification never inspects message text (FR-003) and never references the flag package (FR-006).
- Contract documented once in the `classify.go` package doc (FR-004); README exit-code table must match it byte-for-byte (verified by tests exercising each documented code: 0, 1, 2).

### Sentinel catalogue (FR-005)

One doc comment in `classify.go` lists every **exported** sentinel error from `internal/config` and `internal/launcher` with its category (usage vs operational). Internal sentinels (e.g. `usageError`) remain unexported in `internal/cli`.

### PID-store path (`internal/cli/paths.go`)

`pidStorePath(configPath string) string` — the only construction site of `<abs-config-path>.pids.json` (FR-009). Replaces the four current duplicated sites (`main.go:227`, `:548`, `:595`, plus the fourth in the stop path). Pure function.

### Table rendering (`internal/cli/table.go`)

`renderTable(headers []string, rows [][]string) string` (or writer-based equivalent preserving current output byte-for-byte). **Guard**: rows with fewer columns than the header are padded (missing cells render empty); rows with more columns are truncated to header length; never panics (FR-010, edge case 2).

### Subcommand registry (`internal/cli/cli.go`)

Dispatch map `map[string]func(ctx, args, configPath) error` — content byte-identical to today's (edge case 3); one entry per subcommand file.

## Relationships

```
main() ─ thin wiring ─▶ internal/cli.Run
  ├─ cli.go   (registry/dispatch ─ unchanged)
  ├─ <sub>.go (10 files; add.go builds commandSpec ─▶ buildCommand(spec))
  ├─ classify.go (Classify(err) ─▶ exit code; sentinel catalogue; contract doc)
  ├─ flags.go / paths.go / table.go / env.go (shared helpers)
  └─ internal/config, internal/launcher, internal/logger (unchanged APIs)
```

## State transitions

None. No persisted state, no lifecycle changes; the YAML config and PID store schemas are untouched.
