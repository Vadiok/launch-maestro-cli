# Data Model: Agent-Facing Documentation Refresh & Repository Hygiene (REF-14)

*Phase 1 output. This feature changes no runtime data; the "model" is the documentation inventory, its entities, relationships, and invariants enforced by the requirements.*

## Entities

### Documentation Artifact

| Field | Type | Rules |
|---|---|---|
| `path` | string (repo-relative) | Must exist; root contains only live artifacts (FR-001) |
| `kind` | enum: `agent-guide`, `topic-guide`, `orientation`, `matrix`, `policy`, `todo`, `spec`, `generated-mirror`, `historical` | Historical kind is forbidden at root (deletion, not archive) |
| `claims` | list of technical assertions | Each claim must be verifiable against current source (FR-004); audit result recorded per claim |
| `links_out` | list of repo-relative paths | All targets must exist after edits (edge case: broken refs from deleted files must be repaired) |
| `linked_from` | list of repo-relative paths | module-map.md ← AGENTS.md; platform-matrix.md ← README.md (FR-005, FR-006) |

### Module Map (`.agents/module-map.md`) — FR-005

| Field | Type | Validation |
|---|---|---|
| `package` | Go package path (e.g. `internal/launcher`) | One row per package in the repository tree; coverage MUST be 100% (SC-003): `api/`, `cmd/launch-maestro-cli`, `internal/cli`, `internal/config`, `internal/launcher`, `internal/logger`, `internal/testutil` |
| `responsibility` | one-line description | Must match constitution's package responsibility split |
| `key_files` | list of filenames | Must exist in the package directory at audit time |

State transition: draft → audited (every `package` verified present; every `key_file` verified on disk) → published (linked from AGENTS.md).

### Platform Capability Matrix (`.agents/platform-matrix.md`) — FR-006

| Field | Type | Validation |
|---|---|---|
| `capability` | behavior name (identity, zombie detection, process group, shell, file locking, termination grace) | One row per capability listed in research.md R5 |
| `linux` / `darwin` / `windows` / `other-unix` | cell: implementation + support level (supported / degraded / unsupported) | Must match build-tagged files: `procid_*`, `sysproc_*`, `filelock_*`, `shell*` |
| `source_of_truth` | file reference | Points to the build-tagged file(s) encoding the behavior |

Invariant: exactly one such matrix repo-wide (SC-004); README and other docs reference it by link, not by restating tables.

### Generated Command Mirror (`.opencode/commands/`, `.qwen/commands/`) — FR-003

| Field | Type | Rules |
|---|---|---|
| `directory` | fixed: `.opencode/commands` or `.qwen/commands` | Never hand-edited; regenerated from source |
| `manifest` | `.specify/integrations/{opencode,qwen}.manifest.json` | Authoritative: records SHA-256 per file |
| `source` | spec-kit CLI + `.specify/extensions/{assess,bug,worktrees}/commands/` | Single source of truth; documented in agent docs |
| `drift` | known asymmetry: 11 extension commands exist only in the opencode mirror | Reported in docs as manifest-consistent; not hand-patched |

### Audit Record (`specs/015-agent-docs-hygiene/audit.md`) — SC-001

| Field | Type | Rules |
|---|---|---|
| `claim` | doc location (file:line) + assertion text | One entry per audited technical claim |
| `verdict` | enum: `accurate`, `corrected`, `not-applicable` | Corrected entries cite the code evidence (file:line) |
| `evidence` | source file:line | Required for every `corrected` verdict |

## Relationships

```text
AGENTS.md ──links──▶ .agents/module-map.md        (FR-005)
AGENTS.md ──links──▶ .agents/dependency-policy.md  (FR-007, already present)
README.md ──links──▶ .agents/platform-matrix.md   (FR-006)
AGENTS.md, .agents/* ──documents──▶ .opencode/commands, .qwen/commands  (FR-003, generated-mirror note)
specs/015-agent-docs-hygiene/audit.md ──verifies──▶ every claim in AGENTS.md/.agents/*  (FR-004)
.agents/to-do/REFACTORING.md ──references──▶ analysis-report.md  (reworded to past tense on deletion)
```

## Validation Rules (from requirements)

- FR-001: `analysis-report.md` MUST NOT exist at root after the change.
- FR-002: `.agents/to-do/` contains exactly BUGS.md, FEATURES.md, REFACTORING.md (`.gitkeep` is infrastructure, not a document).
- FR-004: zero `accurate`-contradicting claims; every correction cites code evidence.
- FR-008: `git diff` touches only `*.md` files (plus the deletion); no `*.go`, `Makefile`, or config changes.
- FR-009: `make lint` and `make fmt-check` exit 0.

## State Transitions

- `analysis-report.md`: present → deleted (no archived state; git history is the only retrieval path).
- Documentation claims: `stale` → `corrected` (doc updated, code untouched) — never `code-changed` (FR-008).
- Platform notes in README: `scattered-table` → `consolidated-matrix` (README keeps links, drops duplicate tables).
