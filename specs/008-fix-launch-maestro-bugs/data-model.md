# Data Model — Fix Launch Maestro Bugs (Phase 1)

Entities extracted from `spec.md` Key Entities and the bug areas in `.agents/to-do/BUGS.md`.

## Command

A user-defined executable to launch.

| Field | Type | Validation / notes |
|---|---|---|
| `name` | string | unique per configuration; non-empty; may be non-ASCII (BUG-14) |
| `cmd` | string | executable path/name; required |
| `args` | []string | split by `go-shellwords`; may carry secrets → Debug-only logging (BUG-06) |
| `env` | map[string]string | custom env; keys case-sensitive on Unix, case-insensitive on Windows (BUG-09); values may carry secrets → never logged (constitution VII) |
| `cwd` | string | working directory |
| `delay` | seconds (custom `ParseDurationSeconds`) | range-validated, non-negative |
| `timeout` | seconds | range-validated; timeout → group escalation (BUG-03) |
| `depends_on` | []string | dependency names; validated acyclic; topological order for launch |
| `detach` | bool | default `true` |
| `shell` | bool | default `false` |
| `health_check` | HealthCheck | readiness probe: `command`, `interval`, `timeout`; probe runs in its own process group |

## Configuration

A YAML file listing commands to launch together (`gopkg.in/yaml.v3`).

- Unknown YAML fields MUST be rejected; no-effect settings MUST warn (constitution VIII).
- `Warnings []string` populated by `validate()`; `AddCommand` failure MUST leave `Commands` and `Warnings` identical to pre-call (BUG-10, spec req 9).
- Written atomically (temp + rename) with `0600`.
- Duration fields: custom seconds parser with range validation; rejects NaN/Inf/negative (AGENTS.md).

## PID store entry (tracked process record)

Record of a running process, persisted to the PID store file.

- Fields: command `name`, `PID`, `StartTime` (process identity for reuse detection).
- Identity verification before any group-level signal: re-verify PID+StartTime (pidfd on Linux) before group signals (BUG-01, spec req 1).
- Entry removal is compare-and-delete on PID+StartTime snapshot inside file-locked read-modify-write (BUG-02).
- PID file stores only identity/start time — never secrets (constitution Technical Constraints).
- Stop outcomes per entry: `StopResultStopped` / `StopResultGone` / `StopResultLeftUntouched` (pidstore.go:64-78); errored commands count as LeftUntouched (BUG-08 counting fix).

## Process group

The set of processes (including children) belonging to a launched command or probe.

- Launch: child in its own group (`Setpgid: true` Unix / `CREATE_NEW_PROCESS_GROUP` Windows) so group signals cannot reach unrelated processes.
- Timeout/interrupt escalation: Cancel = group SIGTERM → grace → re-verify identity → group SIGKILL Unix / tree kill Windows, for commands **and** health-check probes (BUG-03, research.md Clarification 1).
- Stop path: same re-verify-then-group-signal policy (BUG-01).

## Log entry

Structured slog record at Info or Debug level describing tool operation.

- Info: name/cwd/detach and operational facts only — never argument values or full command lines (BUG-06, spec req 5).
- Full argv (`cmd`+`args`, `full_cmd`) Debug-only.
- `env` field values never logged (constitution VII).
- JSON on stderr by default via `internal/logger`.

## Launch lifecycle state transitions (per command)

```
added (config) ──topo order──▶ launching ──▶ running (detach=true, released)
                                    │              │
                              timeout/interrupt    health check fail → dependent commands not launched
                                    │              │
                                    ▼              ▼
                              escalate grace → group SIGKILL; interruption error wraps ctx.Err()
```

`stop`/`stop-all` operate on tracked entries: stop → verify identity → signal group → report outcome (Stopped/Gone/LeftUntouched); cancel aborts the wait promptly (BUG-04).

CLI-level exit states: 0 success, 1 operational error, 2 usage error (e.g. `-restart` with subcommand, BUG-11; parse errors via unified path, BUG-04).
