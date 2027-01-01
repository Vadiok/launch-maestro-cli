# Feature Specification: Dependency Policy and Binary-Size Budget

**Feature Branch**: `chore/dependency-policy`

**Created**: 2026-12-31

**Status**: Draft

**Input**: User description: "Establish a written dependency policy and a binary-size budget: acceptance criteria for new libraries, the accepted and rejected sets with recorded reasons, a reproducible size measurement target and a recorded baseline. Scope: REF-18 in .agents/to-do/REFACTORING.md. Must land before any dependency change."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Maintainer evaluates a candidate library (Priority: P1)

A maintainer (human or AI agent) wants to add a third-party library to the project. They open the written dependency policy document, read the acceptance criteria, and check the candidate against each criterion. The document tells them what evidence a dependency-adopting change must include (a measured binary-size delta against the recorded baseline) before it can be merged.

**Why this priority**: Without explicit acceptance criteria, every new library is a judgment call made from scratch, and dependencies accrete "because it is convenient". This is the core of REF-18 and the gate that must exist before any dependency change lands.

**Independent Test**: Can be fully tested by reading the policy document and verifying it states testable acceptance criteria (maintenance status, license compatibility, no native code requirement, transitive-dependency limits, code-replacement balance, contract stability) that a reviewer can apply mechanically to a candidate library.

**Acceptance Scenarios**:

1. **Given** the policy document exists, **When** a maintainer proposes adding a library, **Then** the document's acceptance criteria can be applied to reach an explicit accept or reject decision with recorded reasons.
2. **Given** a library fails one or more acceptance criteria, **When** the maintainer records the decision, **Then** the library appears in the rejected set with the failing criteria named.
3. **Given** a library previously rejected for a reason that later changes (e.g., a goal that makes it relevant), **When** the decision is revisited, **Then** the record states the condition under which the rejection should be reconsidered.

---

### User Story 2 - Maintainer measures binary size reproducibly (Priority: P1)

A maintainer wants to know the exact size cost of a dependency change. They run a single documented build command that reports the binary size in bytes for the production build configuration, compare it with the recorded baseline, and attach the measured delta to their change.

**Why this priority**: REF-18 requires size to be measured, not guessed, and requires every dependency-touching change to report a measured delta. A reproducible measurement path plus a recorded baseline is what makes the numbers comparable across machines and over time.

**Independent Test**: Can be fully tested by running the documented measurement command twice on an unchanged tree and getting identical numbers, and by confirming the baseline value is recorded in the policy document.

**Acceptance Scenarios**:

1. **Given** an unchanged source tree, **When** the maintainer runs the documented size-measurement command, **Then** it reports the same byte count on repeated runs.
2. **Given** the baseline is recorded, **When** a change that adds a library is proposed, **Then** the proposal can report the measured size delta relative to that baseline in bytes.
3. **Given** the project's main platforms, **When** size is measured, **Then** the measurement covers at least the primary development platform and the documented cross-platform target.

---

### User Story 3 - Reviewer enforces the size budget (Priority: P2)

A reviewer (human or automated gate) checks a dependency-adopting change. The policy document states an explicit size budget for the currently accepted set of library migrations, and the reviewer verifies that the measured total delta stays within the budget — or that a recorded justification exists for exceeding it.

**Why this priority**: The budget turns the size data into a decision rule. Without it, measurements are collected but nothing prevents regressions from merging. It is secondary to the criteria and the measurement path because it depends on both.

**Independent Test**: Can be fully tested by reading the policy document and verifying it states a numeric budget for the accepted set, and by checking that a change exceeding it would be flagged rather than silently merged.

**Acceptance Scenarios**:

1. **Given** the policy states a numeric size budget for the accepted set, **When** the accepted library migrations complete, **Then** their total measured delta is compared against the budget and the outcome is recorded.
2. **Given** a proposed change whose measured delta exceeds the budget, **When** it is reviewed, **Then** the review requires either a rejection or a written justification recorded in the policy document.

---

### User Story 4 - Contributor discovers the policy from project docs (Priority: P3)

A new contributor (or AI agent session) reads the project's main agent-facing instructions and is directed to the dependency policy before touching any dependency. The policy is cross-linked from the top-level documentation and the top-level instructions state that new dependencies are only allowed per the policy.

**Why this priority**: A policy that is not discoverable is not enforced. This is lower priority because it only wires existing content into navigation, but it is required by REF-18's checklist.

**Independent Test**: Can be fully tested by following the links from the top-level instructions to the policy document and finding the criteria, accepted set, rejected set, and baseline all present.

**Acceptance Scenarios**:

1. **Given** a reader opens the project's top-level agent instructions, **When** they look for dependency guidance, **Then** they find a link to the dependency policy.
2. **Given** the linked policy document, **When** it is read end to end, **Then** it contains the acceptance criteria, the accepted set with reasons, the rejected set with reasons, the measurement instructions, the recorded baseline, and the budget.

---

### Edge Cases

- What happens when a candidate library passes all criteria but the measured size delta alone exceeds the budget? The policy must state which concern wins (recorded justification may override the budget, but the size criterion itself must be evaluated, never skipped).
- How is the baseline updated after an accepted dependency lands? The policy must define that the baseline is re-recorded at merge time of each accepted dependency so subsequent deltas are measured against the new reality, not a stale number.
- What if a library in the accepted set later becomes unmaintained or changes license? The policy must state that accepted entries are subject to re-evaluation and removal (with replacement work scheduled) when criteria stop holding.
- What about indirect/transitive dependencies pulled in by an accepted library? They are part of the acceptance evaluation (minimal transitive deps is a criterion) and are covered by the same license/no-native-code checks.
- What if the build configuration used for measurement changes (e.g., different size-stripping flags)? The baseline becomes invalid; the policy must require re-measuring and re-recording the baseline whenever the measurement configuration changes.

## Clarifications

### Session 2027-01-01

- Q: What exact numeric value should the phase-one size budget be set to? → A: 200 KB (0.2 MB) total for the accepted set.
- Q: Where exactly should the dependency policy document live? → A: `.agents/dependency-policy.md` (existing agent-docs directory).
- Q: Should the size-measurement command be a Makefile target or a documented shell command? → A: A `make size` Makefile target producing per-platform byte counts.
- Q: Is budget enforcement manual or automated? → A: Manual: reviewer compares the measured delta to the budget per the policy; no CI gate this phase.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The project MUST include a written dependency policy document that states acceptance criteria a candidate library must satisfy before adoption.
- **FR-002**: The acceptance criteria MUST include, at minimum: the library is actively maintained; its license is compatible with the project's license (GPL-3.0); it requires no native (C/cgo) code; it has minimal transitive dependencies; it replaces more project code than it adds; and it does not change documented user-facing contracts.
- **FR-003**: The policy MUST list the current accepted dependency set, with the reason each library is accepted.
- **FR-004**: The policy MUST list the rejected candidate set, each with a recorded reason and, where applicable, the condition under which the rejection may be revisited (cobra; the shell-parsing library; the process-metrics library; the env-substitution library; the table-formatting library; the atomic-write library).
- **FR-005**: The policy MUST define a single reproducible command that measures the production binary size in bytes for the primary platform and at least one additional supported platform, using the documented production build configuration. The command is a `make size` Makefile target that builds with the production flags (`-trimpath`, `-ldflags "-s -w"`) and reports byte counts per platform.
- **FR-006**: The policy MUST record a measured size baseline produced by that command, with the date and measurement conditions noted.
- **FR-007**: The policy MUST state that every change touching dependencies reports a measured size delta against the recorded baseline.
- **FR-008**: The policy MUST state a numeric size budget of 200 KB (0.2 MB) total for the currently accepted set of planned library migrations, and MUST require a recorded justification whenever the total measured delta exceeds that budget. Budget enforcement is manual: the reviewer compares the measured delta to the budget per the policy; no automated CI gate is added in this phase.
- **FR-009**: The project's top-level agent instructions MUST reference the dependency policy and state that new dependencies are permitted only per that policy.
- **FR-010**: The policy MUST be in place before any dependency-changing change is merged (REF-18 is the first task of the refactoring phase; REF-15, REF-16 and REF-17 depend on it).
- **FR-011**: The policy MUST define how per-package size attribution can be investigated when a delta needs explanation (documented tooling path).
- **FR-012**: The policy document and all recorded reasons MUST be written in English, per the project's constitution.

### Key Entities

- **Dependency policy document**: the single authoritative record of acceptance criteria, accepted set, rejected set, measurement instructions, baseline and budget; lives at `.agents/dependency-policy.md`.
- **Accepted set entry**: a dependency currently in use, with version, role, and acceptance reason.
- **Rejected set entry**: an evaluated-and-declined library, with the failing criteria, the size estimate where measured/estimated, and revisit conditions.
- **Size baseline**: a recorded byte count of the production binary per measured platform, with date and build conditions.
- **Size delta**: the measured difference between the current build and the baseline, required in every dependency-touching change.
- **Size budget**: a numeric upper bound (with tolerance for recorded justification) on the total expected size cost of the accepted set during this phase.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: A reviewer can reach an explicit accept/reject decision for any candidate library using only the policy document's criteria, with the decision recorded, in every dependency-related review during the phase.
- **SC-002**: Running the documented size-measurement command twice on an unchanged tree produces identical byte counts (100% reproducible on the same machine and toolchain).
- **SC-003**: Every dependency-touching change merged after the policy lands (at minimum REF-15, REF-16, REF-17) includes a measured size delta against the baseline — zero exceptions without recorded justification.
- **SC-004**: The total measured size delta of the accepted library migrations stays within the recorded 200 KB budget (or a written justification is recorded in the policy document).
- **SC-005**: A reader can navigate from the project's top-level instructions to the full policy — criteria, both sets with reasons, baseline and budget — in one hop, with no stale or missing sections.

## Assumptions

- The current direct dependency set at baseline time is the three libraries declared in the module file at the time of writing (shell-words parsing, system-call interfaces, YAML parsing); the accepted-set section records the exact versions.
- The production build configuration includes symbol and debug-information stripping; the measurement command uses the same configuration developers ship.
- The primary platform is the Linux development platform and the additional measured target is the Windows cross-build, matching the project's existing cross-build matrix; other platforms are not measured in this phase.
- The numeric budget for this phase is 200 KB (0.2 MB) total for the accepted set, as pre-agreed in the refactoring plan; the exact number is recorded in the policy.
- Vulnerability scanning in CI (govulncheck) is optional in REF-18 and is coordinated with the later release-gate feature; it is not required for this spec to be complete.
- The policy lives at `.agents/dependency-policy.md` in the agent-docs directory alongside other project policy documents, and the top-level agent instructions link to it.
- Budget enforcement is manual review per the policy in this phase; automated CI enforcement is deferred to the later release-gate feature.
- No dependency change is merged before this feature lands; this feature itself adds no dependencies.
