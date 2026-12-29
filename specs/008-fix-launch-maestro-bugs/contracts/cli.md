# CLI Contract — launch-maestro-cli

User-facing contract of the `launch-maestro-cli` binary. The Go public surface is `api/` (see `api/api.go`); this file is the command-schema contract for the CLI.

## Invocation

```text
launch-maestro-cli [-config PATH] [-restart] <subcommand> [flags]
```

Global flags before the subcommand only: `-config`, `-restart`, `-version`-style tool flags as defined in `--help`. `-restart` combined with any subcommand MUST be rejected with a usage error, not silently ignored (BUG-11, spec req 8).

## Subcommands

| Subcommand | Purpose | Contract notes |
|---|---|---|
| (run, default) | launch all commands per config | check-then-launch under one inter-process lock; second concurrent launch refused (BUG-05, spec req 2); interruption starts no further process, exit 1 with named not-started commands |
| `list` | table of commands | column widths computed by rune count; non-ASCII names align; ASCII output byte-for-byte unchanged (BUG-14, spec req 7) |
| `stop NAME` | stop one tracked command | identity re-verification before group signals; unverifiable → warn loudly / StopUnverified opt-in |
| `stop-all` | stop all tracked | accurate status reporting: nothing-to-stop wording when all already exited; accurate partial otherwise (BUG-08, spec req 6); Ctrl+C aborts promptly with interruption error, non-zero exit (BUG-04, spec req 4) |
| `add`/`remove` | config editing | failed add leaves config (Commands+Warnings) fully unchanged (BUG-10, spec req 9); atomic 0600 writes |

Full flag reference: `launch-maestro-cli <subcommand> --help` (ContinueOnError FlagSets; parse errors route through the unified error path, exit 2 preserved).

## Exit status contract

| Code | Meaning |
|---|---|
| 0 | requested operations succeeded (started; stopped or already gone or deliberately untouched; untracked-stop warning; `-version`) |
| 1 | operational error printed on stderr: invalid/refused config, failed start/health check, interrupted run |
| 2 | usage error: bad flags, `-restart` with subcommand, unknown subcommand |

(README "Exit status" section MUST document code 2 — currently missing; BUG-04 checklist.)

## Signals

SIGINT/SIGTERM to the tool: interruption propagates via context to every subcommand handler; no `context.Background()` in handlers; wait loops honor cancellation promptly (BUG-04). Timeout/interrupt escalation kills whole process groups incl. SIGTERM-ignoring children, for commands and probes (BUG-03).

## Logging contract

Default Info JSON on stderr; full command-line details Debug-only; secrets never in logs (BUG-06); `env` values never logged (constitution VII). See `data-model.md` Log entry.
