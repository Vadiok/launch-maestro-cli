# Feature Specification: Agent-Facing Documentation Refresh & Repository Hygiene (REF-14)

**Feature Branch**: `chore/agent-docs`

**Created**: 2027-01-02

**Status**: Draft

**Input**: User description: "Refresh agent-facing documentation and repository hygiene: current to-do files, no historical review artifacts at the root, documented generated command mirrors, a module map, a single platform capability matrix, and the dependency policy linked from the agent guide. Scope: REF-14 in .agents/to-do/REFACTORING.md."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - AI agent reads only current, accurate guidance (Priority: P1)

An AI agent (or human contributor) opens the agent-facing documentation (AGENTS.md, `.agents/*`) and finds guidance that matches the current post-fix codebase: the lock model, unified termination protocol, per-run state, duration parsing, environment expansion, shell behavior, defaults, and the dependency policy. No statement contradicts the code.

**Why this priority**: Stale documentation is the root failure mode this task exists to fix — agents reproduce fixed bugs or removed patterns when guided by outdated claims.

**Independent Test**: Every technical claim in AGENTS.md / `.agents/*` is checked against the current source; mismatches are corrected. Deliverable is verified by a claim-by-claim audit against the code.

**Acceptance Scenarios**:

1. **Given** AGENTS.md describes package responsibilities, **When** a reader compares it to the actual `api/`, `cmd/`, `internal/*` tree, **Then** every package, responsibility and key file named matches reality.
2. **Given** REF-18 produced `.agents/dependency-policy.md`, **When** a reader follows AGENTS.md's dependency section, **Then** it links directly to that policy file.
3. **Given** documentation mentions termination, locking, or per-run state, **When** checked against the merged REF-01/03/05 implementations, **Then** the descriptions match the unified protocol and lock model.

### User Story 2 - Repository root contains only live artifacts (Priority: P1)

A contributor cloning or browsing the repository sees only current documents at the root. Historical review artifacts (`analysis-report.md`, `remediation-suggestions.md`) are deleted entirely; git history retains them if retrieval is ever needed.

**Why this priority**: Historical artifacts next to live code mislead both agents and humans into treating resolved findings as open work.

**Independent Test**: `ls` of the repository root shows no review artifacts; the to-do directory holds exactly the three current merged files (BUGS.md, FEATURES.md, REFACTORING.md).

**Acceptance Scenarios**:

1. **Given** the repo root, **When** reviewed, **Then** `analysis-report.md` and `remediation-suggestions.md` are not present (deleted entirely, recoverable from git history).
2. **Given** `.agents/to-do/`, **When** listed, **Then** it contains exactly BUGS.md, FEATURES.md and REFACTORING.md, with no superseded drafts.

### User Story 3 - Generated command mirrors are documented as generated (Priority: P2)

A contributor notices `.opencode/commands/` and `.qwen/commands/` contain byte-identical speckit command files and wonders whether to edit both. Documentation states clearly that these directories are generated mirrors of a single source and must not be hand-edited separately.

**Why this priority**: Without the note, well-meaning edits diverge the mirrors or duplicate effort.

**Independent Test**: A documented statement (in AGENTS.md or `.agents/*`) identifies both directories as generated mirrors and points to the source of truth.

**Acceptance Scenarios**:

1. **Given** `.opencode/commands/` and `.qwen/commands/`, **When** a reader consults the agent documentation, **Then** it explains they are generated mirrors and where the source lives.

### User Story 4 - Navigable module map and single platform capability matrix (Priority: P2)

A new contributor (human or AI) needs an orientation artifact: a module map (package → responsibility → key files) and one single-source platform capability matrix (which behaviors/limits differ per OS), linked from the README.

**Why this priority**: Orientation cost is the largest time sink for agents entering the codebase; a map and matrix remove repeated rediscovery.

**Independent Test**: The module map covers every package and its key files; the platform matrix is the only such matrix and is linked from README.

**Acceptance Scenarios**:

1. **Given** the module map, **When** compared to the package tree, **Then** every package and its responsibility and key files are represented.
2. **Given** multiple platform-specific notes scattered in docs, **When** the matrix lands, **Then** a single platform capability matrix exists and README links to it; other docs reference it rather than restating it.

### Edge Cases

- What happens when a review artifact is referenced from elsewhere (links, specs)? Broken references are updated or removed as part of the deletion.
- What if `.agents/to-do/` drafts are referenced by in-flight specs? References are repointed to the three merged files.
- What if the two command mirrors have already drifted? Drift is reported; the mirror is regenerated or reconciled from the source rather than hand-patched.

## Clarifications

### Session 2027-01-02

- Q: Where should the historical review artifacts end up? → A: Deleted entirely; rely on git history for retrieval.
- Q: Where should the module map (FR-005) live? → A: New file `.agents/module-map.md`, linked from AGENTS.md.
- Q: Where should the single platform capability matrix (FR-006) live? → A: New file `.agents/platform-matrix.md`, linked from README.
- Q: How should the claim-by-claim documentation audit (SC-001) be recorded? → A: Audit artifact committed under `specs/015-agent-docs-hygiene/` (e.g., `audit.md`).

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The repository root MUST NOT contain historical review artifacts; they MUST be deleted (git history retains them).
- **FR-002**: `.agents/to-do/` MUST contain exactly the three current merged to-do files (BUGS.md, FEATURES.md, REFACTORING.md) and no superseded drafts.
- **FR-003**: Documentation MUST state that `.opencode/commands/` and `.qwen/commands/` are generated mirrors of a single source and must not be independently hand-edited.
- **FR-004**: AGENTS.md and `.agents/*` MUST contain no technical claims that contradict the current code (lock model, termination protocol, per-run state, durations, env expansion, shell, defaults), verified by a claim-by-claim audit.
- **FR-005**: A module map (package → responsibility → key files) MUST exist as `.agents/module-map.md`, linked from AGENTS.md.
- **FR-006**: A single platform capability matrix MUST exist as `.agents/platform-matrix.md` and MUST be linked from the README.
- **FR-007**: AGENTS.md MUST link to `.agents/dependency-policy.md` (REF-18) in its dependencies section.
- **FR-008**: The documentation refresh MUST NOT change CLI behavior or production code; only docs, archival moves and hygiene edits are in scope.
- **FR-009**: `make lint` MUST remain green after the changes.

### Key Entities

- **Module map** (`.agents/module-map.md`): orientation artifact mapping each package to its responsibility and key files.
- **Platform capability matrix** (`.agents/platform-matrix.md`): single-source table of per-OS behavioral differences and support levels.
- **Dependency policy** (`.agents/dependency-policy.md`): acceptance criteria, accepted and rejected dependency sets, size budget; produced by REF-18.
- **Generated command mirrors**: `.opencode/commands/` and `.qwen/commands/`, byte-identical copies of speckit command definitions from one source.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: 0 stale technical claims in AGENTS.md / `.agents/*` relative to the current code (claim-by-claim audit recorded in `specs/015-agent-docs-hygiene/audit.md`).
- **SC-002**: 0 historical review artifacts in the repository root; the to-do directory contains exactly 3 files.
- **SC-003**: The module map covers 100% of packages in the repository tree.
- **SC-004**: Exactly one platform capability matrix exists, reachable via a link from README.
- **SC-005**: `make lint` (and `make fmt-check`) pass with no new findings.

## Assumptions

- REF-14 runs last in the REFACTORING sequence, so the codebase is in its post-fix, post-refactor state; docs are audited against that final state.
- The three merged to-do files are already current; this task verifies and enforces that state rather than rewriting them.
- Review artifacts are deleted outright (not archived); git history is the accepted retrieval path.
- No production code changes are expected; if the audit reveals a code/doc conflict where the code is correct, the doc is fixed, not the code.
