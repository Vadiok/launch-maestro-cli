# Contracts: Documentation & Repository Hygiene (REF-14)

*Phase 1 output. This feature changes no runtime contracts: the CLI flag set, the YAML configuration schema, and the exported `api/` surface are frozen by FR-008 and Constitution VIII. The contracts below define the **documentation contract** — the file inventory and link structure the repo must satisfy after this feature, and the unchanged runtime contracts that docs must continue to describe accurately.*

## C1. Agent documentation inventory contract

After implementation, the repository MUST satisfy:

| Path | State | Contract |
|---|---|---|
| `AGENTS.md` | edited | No claim contradicting code; links `.agents/module-map.md` and `.agents/dependency-policy.md`; documents generated command mirrors |
| `README.md` | edited | Links `.agents/platform-matrix.md`; duplicate per-OS tables replaced by links |
| `.agents/module-map.md` | NEW | One row per package (`api/`, `cmd/launch-maestro-cli/`, `internal/cli/`, `internal/config/`, `internal/launcher/`, `internal/logger/`, `internal/testutil/`) with responsibility + key files |
| `.agents/platform-matrix.md` | NEW | The only platform capability matrix; consolidates identity, zombie detection, process group, shell, file locking, termination behavior per OS |
| `.agents/*.md` (8 topic guides) | audited | Every technical claim either verified accurate or corrected; see audit.md |
| `.agents/to-do/` | unchanged/verified | Exactly `BUGS.md`, `FEATURES.md`, `REFACTORING.md` (+ `.gitkeep`) |
| `analysis-report.md` | DELETED | Absent from root; only past-tense references remain |
| `.opencode/commands/`, `.qwen/commands/` | unchanged | Untouched byte-for-byte; documented as generated mirrors (manifests in `.specify/integrations/` are the record) |
| `specs/015-agent-docs-hygiene/audit.md` | NEW | Claim-by-claim audit: doc location, verdict, code evidence |

## C2. Link contract

```text
AGENTS.md        ─▶ .agents/module-map.md, .agents/dependency-policy.md, .agents/*.md
README.md        ─▶ .agents/platform-matrix.md, .agents/dependency-policy.md
.agents/*.md     ─▶ .agents/platform-matrix.md (reference, no restated tables)
```

All links repo-relative; every link target MUST exist (broken-reference repair is in scope per the spec's edge cases).

## C3. Unchanged runtime contracts (documentation must keep describing these accurately)

- **CLI**: subcommands `run`, `status`, `stop`, `stop-all`, `list`, `validate`, `add`, `remove`, `init`, `env`, `version` (one file each in `internal/cli/`); global flags per `internal/cli/flags.go`. No flag may be added, removed, or renamed by this feature.
- **YAML schema**: unknown fields rejected; duration fields via `config.ParseDurationSeconds` (numbers or strings in seconds; NaN/Inf/negative rejected); env expansion `${VAR:-default}`, `${VAR:?msg}`, `$$` via the custom expander; defaults `detach: true`, `shell: false`.
- **Go API** (`api/`): `LoadConfigRaw`, `SaveConfig`, `WithLogger`, `NewRunner`, `Run`, `GetPIDs`, `Stop`, `StopUnverified`, `StopAll`, `ErrCommandsAlreadyRunning`, `RunningCommandsError`; per-run state; atomic `0600` config writes.
- **Runtime behavior**: unified termination protocol (SIGTERM → 10s default grace → verified SIGKILL, no raw-PID fallback); store lock `<store>.lock` + launch lock `<store>.launch.lock`, non-blocking poll, degraded warn-and-proceed on platforms without file locks.

Any correction that would require changing one of these is a spec violation (FR-008): the code is authoritative; the doc is what gets fixed.
