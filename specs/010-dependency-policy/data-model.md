# Data Model: Dependency Policy and Binary-Size Budget

Phase 1 output. This feature introduces no runtime data structures; the "entities" are the record types inside the policy document `.agents/dependency-policy.md` and the Makefile measurement target. Definitions map one-to-one to the spec's Key Entities.

## Entities (policy document record types)

### Dependency policy document

- **Identity**: single file at `.agents/dependency-policy.md`; the authoritative record.
- **Fields** (sections): acceptance criteria; accepted set; rejected set; measurement instructions; size baseline; size budget; attribution tooling path.
- **Validation**: every section present and non-empty (SC-005); cross-linked from `AGENTS.md`; written in English (FR-012).

### Accepted set entry

- **Fields**: module path, pinned version, role in the project, acceptance reason (which criteria it satisfies).
- **Validation rule**: must be one of the three constitution-approved modules (`gopkg.in/yaml.v3`, `github.com/mattn/go-shellwords`, `golang.org/x/sys`) plus exact `go.mod` versions at baseline time; entries are subject to re-evaluation and removal when criteria stop holding (spec Edge Case 3) — removal schedules replacement work.

### Rejected set entry

- **Fields**: module path, failing criteria (named, from the FR-002 criteria list), size estimate where measured/estimated, revisit condition (may be "none").
- **Validation rule**: all six evaluated candidates from FR-004 present: `spf13/cobra`, `mvdan.cc/sh/v3`, `shirou/gopsutil/v4`, `drone/envsubst`, `olekukonko/tablewriter`, `google/renameio/v2`.

### Size baseline

- **Fields**: per-platform byte count (linux/amd64, windows/amd64), date recorded, Go version, build flags (`-trimpath -ldflags "-s -w"`, `CGO_ENABLED=0`), uncompressed.
- **State transitions**: `recorded → superseded` at merge time of each accepted dependency (re-recorded), or when the measurement configuration changes (invalidated; must be re-measured — spec Edge Case 5).

### Size delta

- **Fields**: current measured bytes minus baseline bytes per platform; required in every dependency-touching change.
- **Validation rule**: SC-003 — zero exceptions without recorded justification; measured, not estimated.

### Size budget

- **Fields**: numeric value (200 KB for this phase), scope (accepted set: REF-15/16/17 migrations), enforcement mode (manual review), justification requirement on overrun.
- **Validation rule**: SC-004 — total delta within budget or written justification recorded.

## Relationships

```text
Dependency policy document 1..* ── Accepted set entry
Dependency policy document 1..* ── Rejected set entry
Dependency policy document 1..1 ── Size baseline (latest)
Dependency policy document 1..1 ── Size budget
Size delta *..1 ── Size baseline (measured against)
```

## Makefile target (`size`)

- **Input**: none (uses `MAIN_PATH`, `BUILD_DIR`, `VERSION`, `COMMIT` from existing variables).
- **Output**: two binaries under `BUILD_DIR` (linux/amd64 `.linux-amd64`, windows/amd64 `.windows-amd64.exe` if names follow `cross-build` conventions) plus a per-platform `name<TAB>bytes` report on stdout.
- **Reproducibility constraint**: the `-X main.date` stamp must be fixed (or omitted) within this target so repeated runs on an unchanged tree produce identical bytes (SC-002).
