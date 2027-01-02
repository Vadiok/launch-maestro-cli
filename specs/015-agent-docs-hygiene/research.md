# Research: Agent-Facing Documentation Refresh & Repository Hygiene (REF-14)

*Phase 0 output. Sources: claim-by-claim audit of AGENTS.md and `.agents/*.md` against current source; repository inspection; speckit manifest analysis.*

## R1. Documentation claim audit (FR-004 / SC-001)

**Decision**: Fix the four verified doc-vs-code contradictions below; leave the rest of the audited claims untouched; record the full claim-by-claim audit in `specs/015-agent-docs-hygiene/audit.md` during implementation.

**Verified contradictions (all other claims checked and confirmed accurate):**

1. **"`make test` runs the race detector"** — false. `Makefile:40-41` runs `go test -v -coverprofile=coverage.out ./...` with no `-race`; only `make coverage` (Makefile:72) and CI (`.github/workflows/ci.yml:38`) use `-race`. Stated in `.agents/development-setup.md:33-34` and `.agents/testing-standards.md:32-34`. Fix the docs (the Makefile is correct behavior; FR-008 forbids changing it — actually the doc fix is to describe `make test` accurately and point to `make coverage`/CI for race runs).
2. **Stale project-structure tree** in `.agents/development-setup.md:103-143`: omits `internal/testutil/`, `internal/launcher/terminate.go`/`pidstore.go`, shell/env/durations files, `REFACTORING.md` in `.agents/to-do/`, `specs/`, `.specify/`, and shows `api/` with 2 files (actual 4). Regenerate the tree from reality.
3. **"GoReleaser (if configured)"** at `.agents/development-setup.md:234`: no goreleaser config exists; releases go through `make release TAG=...` + `.github/workflows/release.yml`. Correct the sentence.
4. **Coverage floors presented as enforced gates** — they are aspirational targets: no CI job or Makefile target enforces config≥90/launcher≥80/logger≥70/overall≥80 (ci.yml only uploads `coverage.out`). Reword testing-standards.md to state they are targets monitored by the coverage job, not hard gates.

**Confirmed accurate (no changes needed)**: lock model (flock/LockFileEx/degraded-other, non-blocking 20ms poll), unified termination protocol (SIGTERM → 10s grace → verified SIGKILL, no raw-PID fallback), per-run state reset, duration parsing (`ParseDurationSeconds`, NaN/Inf/negative rejection), env expansion (`${VAR:-default}`, `${VAR:?msg}`, `$$`), shell behavior (`/bin/sh -c` vs `cmd.exe /S /C`, Windows percent warnings), defaults (`detach=true`, `shell=false`), linting-config.md vs `.golangci.yml` (exact match), api-package.md surface, quick-reference.md claims.

**Rationale**: The audit's purpose is zero contradictions; only these four claim groups contradict the code.

**Alternatives considered**: changing `make test` to add `-race` (rejected — FR-008 forbids behavior/Makefile changes and slow default test runs); enforcing coverage floors in CI (out of scope for a docs task).

## R2. Root artifacts and references (FR-001 / FR-002)

**Decision**: Delete `analysis-report.md` from the root. `remediation-suggestions.md` does not exist (already gone). Update the one external reference: `.agents/to-do/REFACTORING.md:385` names both artifacts — reword to past tense ("deleted; see git history") since the to-do file describes the completed REF-14 scope. Mentions inside `specs/015-agent-docs-hygiene/` are intentional documentation of this deletion and stay.

**Findings**: `.agents/to-do/` already contains exactly BUGS.md, FEATURES.md, REFACTORING.md (plus a `.gitkeep`); FR-002 is already satisfied — verify and enforce only. All other repo references to to-do files point to the three current files.

**Alternatives considered**: archiving artifacts under `specs/` (rejected — user clarification: delete entirely, git history is the retrieval path).

## R3. Generated command mirrors (FR-003)

**Decision**: Add a short "Generated command mirrors" note (in AGENTS.md and/or `.agents/development-setup.md`) stating that `.opencode/commands/` and `.qwen/commands/` are generated mirrors of spec-kit command definitions, must not be hand-edited, and that the source of truth is the spec-kit CLI installation recorded by `.specify/integrations/opencode.manifest.json` and `.specify/integrations/qwen.manifest.json` (SHA-256 manifests), with extension commands from `.specify/extensions/{assess,bug,worktrees}/commands/`.

**Findings / drift**: The 9 shared command files are byte-identical across both mirrors (manifest hashes match). `.opencode/commands/` additionally contains 11 extension commands (`speckit.assess.*`, `speckit.bug.*`, `speckit.worktrees.*`) that were never installed for qwen — consistent with the manifests, i.e. not hash drift. Per the spec edge case, this asymmetry is *reported* (documented as intentional manifest state), not "fixed" by copying files.

**Alternatives considered**: reconciling by copying the 11 files into `.qwen/commands/` (rejected — the manifests are authoritative; hand-copying would create real drift).

## R4. Module map (FR-005 / SC-003)

**Decision**: New file `.agents/module-map.md` with one row per package: `api/`, `cmd/launch-maestro-cli/`, `internal/cli/`, `internal/config/`, `internal/launcher/`, `internal/logger/`, `internal/testutil/` — each with responsibility and key files (per the inventory in the audit report), linked from AGENTS.md.

**Key files inventory** (from recon): `api/` → `api.go` + platform tests; `cmd` → `main.go` only wiring; `internal/cli/` → `cli.go`, `add.go`, `remove.go`, `run.go`, `status.go`, `stop.go`, `stop_all.go`, `list.go`, `validate.go`, `version.go`, `init.go`, `env.go`, `classify.go`, `flags.go`, `paths.go`, `table.go`; `internal/config/` → `config.go`, `durations.go`, `env.go`, `shell.go`, `shell_unix.go`, `shell_windows.go`; `internal/launcher/` → `launcher.go`, `pidstore.go`, `terminate.go`, `filelock_{unix,windows,other}.go`, `procid_{linux,darwin,windows,other}.go`, `sysproc_*.go`, `shellcmd_*.go`, `shellwarn*.go`; `internal/logger/` → `logger.go`; `internal/testutil/` → `trapped_process.go`, `wait.go`, `trapped_process_{unix,windows}.go`.

**Alternatives considered**: putting the map inside AGENTS.md (rejected per clarification — separate file, linked).

## R5. Platform capability matrix (FR-006 / SC-004)

**Decision**: New file `.agents/platform-matrix.md` consolidating per-OS behavior, linked from README.md. Sources to consolidate (currently scattered in README):

- Process identity/start time: linux pidfd, darwin sysctl, windows GetProcessTimes, other-unix unsupported (README.md:249-254 identity/signal table)
- Zombie detection: linux `/proc`, darwin kinfo, windows toolhelp
- Process group: unix Setsid/pgid; windows CREATE_NEW_PROCESS_GROUP + taskkill /T
- Shell invocation: `/bin/sh -c` vs `cmd.exe /S /C`; Windows percent-reference warnings (README.md:433-444)
- File locking: unix flock (excl. aix/illumos → no lock), windows LockFileEx, other → degraded warn-and-proceed (README.md:296-310)
- Grace period / termination constants identical across platforms (10s default)

After the matrix lands, README and other docs link to it rather than restating the tables (per acceptance scenario 4.2).

**Alternatives considered**: keeping the matrix in README (rejected — clarification mandates `.agents/platform-matrix.md` linked *from* README).

## R6. Dependency policy link (FR-007)

**Decision**: No change needed — AGENTS.md already links `.agents/dependency-policy.md` (AGENTS.md:68 and :91). Verify during implementation and record in audit.md; do not duplicate.

## R7. Verification approach (FR-008/FR-009)

**Decision**: All edits are Markdown-only. Verification: (a) claim-by-claim audit recorded in `specs/015-agent-docs-hygiene/audit.md`; (b) `make fmt-check` and `make lint` green (they lint Go only, so they prove no code was touched and nothing broke); (c) `go build ./...` sanity check; (d) link check across edited docs (all relative links resolve). No new tests (Constitution III is N/A for behavior-free changes; FR-008).

**Alternatives considered**: adding a docs-lint tool (rejected — new dependency, out of scope).
