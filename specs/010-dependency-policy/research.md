# Research: Dependency Policy and Binary-Size Budget

Phase 0 output. All Technical Context unknowns resolved; no NEEDS CLARIFICATION remained after `/speckit.clarify` (4 questions answered: budget value, policy location, measurement command form, enforcement mode).

## R1. Measurement command design

- **Decision**: Add a `make size` target that builds the production binary for linux/amd64 and windows/amd64 with the exact production flags already used by `build`/`cross-build` (`-trimpath -ldflags "-s -w"` and the `-X main.version/commit/date` stamping where reproducibility allows), with `CGO_ENABLED=0`, and prints the uncompressed byte count per platform (`wc -c`). Record the numbers in `.agents/dependency-policy.md`.
- **Rationale**: Reuses the flag set the project ships (constitution principle IV and the spec's Assumptions), guarantees a single reproducible command for SC-002, and matches the `make`-driven workflow. Deterministic inputs (`-trimpath`, stripped debug info) make repeated runs byte-identical on an unchanged tree and toolchain; the `-X main.date` stamp is the only nondeterminism and must be pinned (e.g., fixed date or omitted) inside `size` so SC-002 holds — this is the one detail the implementation must verify.
- **Alternatives considered**: a standalone script in `.specify/scripts/` (rejected: measurement is a project-wide build concern, not a speckit concern); a free-form shell command documented in the policy only (rejected in clarification: no single enforced entry point, drifts from Makefile flags).

## R2. Policy document filename and location

- **Decision**: `.agents/dependency-policy.md`, per the clarified spec (Key Entities, Clarifications session 2027-01-01).
- **Rationale**: User-selected in clarification (Option A); lives next to `contributing.md`/`testing-standards.md` where AGENTS.md already points agents.
- **Alternatives considered**: `.agents/dependencies.md` as named in `.agents/to-do/REFACTORING.md` REF-18 (superseded by the clarification; REF-18's checklist text must be read as referring to this file — update the REFACTORING.md reference in this change set to avoid a stale pointer); `docs/dependency-policy.md` and root `DEPENDENCIES.md` (rejected in clarification).

## R3. Rejected-set content and reasons

- **Decision**: Record the six rejected candidates from FR-004 with the reasons already researched in the dependency review (REF-18): `spf13/cobra` (≈ +1.3–2 MB, replaces working dispatch; revisit only if shell completions become a goal — `pflag` alone evaluated in FEA-20), `mvdan.cc/sh/v3` (full shell parser for ~40 lines of quoting; Windows `cmd.exe` escaping still ours), `shirou/gopsutil/v4` (≈ +2–3 MB, extra deps, provides neither pidfd pinning nor verify-before-signal), `drone/envsubst` (unmaintained since 2021; changes the documented `${VAR:=}`/`${VAR:+}`/`$$` contract), `olekukonko/tablewriter` (std `text/tabwriter` suffices), `google/renameio/v2` (no Windows exports — see REF-12).
- **Rationale**: These are the outcomes of the prior dependency review; the policy must preserve them with failing criteria and revisit conditions named (spec scenario 1.3 and FR-004).
- **Alternatives considered**: re-evaluating each candidate now (rejected: out of scope; the review is the evidence, and revisit conditions cover future changes).

## R4. Per-package size attribution path (FR-011)

- **Decision**: Document `go tool nm -size` as the primary attribution tool; mention `go-size-analyzer` as an optional external tool that is NOT a project dependency (run via `go run` if desired).
- **Rationale**: `go tool nm` ships with the toolchain (zero-dependency, satisfies the constitution); the external analyzer is documented as optional so no new dependency is implied.
- **Alternatives considered**: adopting a size-analyzer dependency (rejected: this feature itself adds no dependencies, per the constitution and the spec).

## R5. Baseline and budget mechanics

- **Decision**: Record the baseline (date, toolchain/Go version, flags, per-platform byte counts) produced by `make size`; state that the baseline is re-recorded at merge time of each accepted dependency; budget = 200 KB total for the accepted set (REF-15/16/17), manual review enforcement, written justification required on overrun (per clarification answers 1 and 4).
- **Rationale**: Spec FR-006/FR-007/FR-008 and Edge Cases define re-recording and invalidation-on-configuration-change rules; clarification fixed the number and the manual enforcement mode.
- **Alternatives considered**: CI-enforced budget (rejected this phase — deferred to the later release-gate feature per spec Assumptions).

## R6. Discoverability wiring (FR-009)

- **Decision**: Add a section/link in `AGENTS.md` (and optionally README's contribution pointers) stating new dependencies are permitted only per `.agents/dependency-policy.md`.
- **Rationale**: SC-005 requires one-hop navigation from top-level agent instructions; AGENTS.md already has a "Detailed Instructions" table that gains one row.
- **Alternatives considered**: link only from README (rejected: agents are the primary audience per User Story 4).
