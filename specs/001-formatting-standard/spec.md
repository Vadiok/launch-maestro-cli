# Feature Specification: Project Formatting Standard

**Feature Branch**: `001-formatting-standard`

**Created**: 2026-12-24

**Status**: Draft

**Input**: User description: "Introduce the project formatting standard per the amended constitution: enable gofumpt and goimports (local prefix github.com/vadiok/launch-maestro-cli) in the golangci-lint v2 formatters section of .golangci.yml; update the Makefile fmt target to run golangci-lint fmt and add fmt-check; add .editorconfig and .gitattributes (LF endings, tabs for Go, 2 spaces for YAML/JSON/MD); ensure the CI lint job fails on unformatted code. Then format the entire codebase once with the new standard as a separate commit so the tooling change and the bulk reformatting are reviewed independently. Update README, AGENTS.md and .agents/linting-config.md in the same change, per the constitution. Acceptance: golangci-lint run exits non-zero on an intentionally unformatted file; make fmt produces no diff on a clean tree; no behavior change (all tests pass unchanged)."

## Clarifications

### Session 2026-12-24

- Q: Should the new formatting check target verify formatting only, or should it run the full linter set as it does today? → A: Formatting-only check: it must not modify files and must not run other linters; full linting stays a separate target.
- Q: Should the one-time bulk reformat commit cover only Go sources, or also normalize non-Go text files to the new editor rules? → A: Go sources plus only the non-Go files this change already edits, normalized while they are touched.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - One-command formatting with a reliable check (Priority: P1)

A contributor finishes an edit and wants the repository's canonical formatting applied without
thinking about which tool does what. They run the project's format target; afterwards, a check
target confirms that every file already matches the standard and fails loudly if any file does not.

**Why this priority**: Without a single authoritative format entry point, contributors guess between
formatters and reviewers spend review time on whitespace. This is the core of the feature; the rest
only makes the standard enforceable and durable.

**Independent Test**: On a clean checkout, run the format target and confirm no files change; then
introduce a trivial formatting deviation in a source file and confirm the check target fails and
names the file, and the format target restores the canonical form.

**Acceptance Scenarios**:

1. **Given** a clean working tree that already follows the standard, **When** the contributor runs the format target, **Then** no file is modified and the working tree stays clean.
2. **Given** a source file with non-canonical formatting (for example mis-grouped imports or a non-canonical composite literal), **When** the contributor runs the check target, **Then** it exits with a non-zero status and identifies the offending file.
3. **Given** the same unformatted file, **When** the contributor runs the format target, **Then** the file is rewritten to the standard and a second run of the check target succeeds.

---

### User Story 2 - Formatting enforced in continuous integration (Priority: P1)

A maintainer reviews a pull request and needs assurance that formatting drift cannot be merged.
The automated lint job on every push and pull request reports unformatted code as a failure, using
the same configuration the contributor ran locally.

**Why this priority**: A local convention that CI does not enforce decays. Enforcement in CI is what
makes the standard real, and it must use the same rule set to keep local and remote results identical.

**Independent Test**: Open a pull request (or run the lint job locally through its configured entry
point) that contains one deliberately unformatted file and confirm the job fails with a formatting
finding; remove the deviation and confirm it passes.

**Acceptance Scenarios**:

1. **Given** a branch that adds a file violating the standard, **When** the lint job runs, **Then** the job fails and the failure message points at the formatter and the file.
2. **Given** a branch that follows the standard, **When** the lint job runs, **Then** the job succeeds and reports no findings.
3. **Given** the same configuration is used locally and in CI, **When** a contributor reproduces the CI result locally, **Then** the local run reaches the same pass/fail verdict without extra flags.

---

### User Story 3 - Tooling change reviewed separately from the bulk reformat (Priority: P2)

A reviewer opens the change set and sees two distinct commits: one that introduces the configuration,
targets, editor rules, CI enforcement and documentation, and one that applies the new standard to the
existing codebase. Reviewing the first commit shows intent; reviewing the second shows mechanical
consequences only.

**Why this priority**: A single commit that both changes rules and rewrites every file is unreviewable —
reviewers cannot distinguish an intentional rule change from an accidental behavior change. Separation
is what preserves the "no behavior change" guarantee as something a reviewer can verify.

**Independent Test**: Inspect the change history and confirm the tooling commit touches only
configuration, build targets, editor/attribute files, CI configuration and documentation, while the
reformat commit touches only source files and contains no semantic edits.

**Acceptance Scenarios**:

1. **Given** the completed change, **When** the reviewer lists the commits, **Then** exactly one commit introduces the tooling and documentation and a separate commit contains only the reformatting.
2. **Given** the tooling commit alone, **When** the tests are run against it, **Then** they pass unchanged (the standard is defined but the tree has not yet been reformatted).
3. **Given** the reformat commit alone, **When** the tests are run, **Then** they pass unchanged and the test sources were not modified.

---

### User Story 4 - Consistent line endings and indentation across editors and operating systems (Priority: P2)

A contributor on Windows, or one whose editor is configured for different indentation, checks out the
repository and gets the same bytes as everyone else: LF line endings, tabs in Go sources, two spaces in
YAML, JSON and Markdown. Editors pick these rules up automatically.

**Why this priority**: Cross-platform contributors are part of the release matrix. Without declared
editor rules and line-ending attributes, the same file can arrive with CRLF endings or space-indented
Go, producing noisy diffs and spurious CI failures.

**Independent Test**: Check out the repository on a platform or editor with different defaults, open a
Go file, a YAML file and a Markdown file, and confirm the editor applies tabs, two spaces and LF
respectively; confirm a freshly added file is stored with LF endings.

**Acceptance Scenarios**:

1. **Given** a contributor's editor that honours the declared editor rules, **When** they open a Go source file, **Then** indentation is tabs.
2. **Given** the same editor, **When** they open a YAML, JSON or Markdown file, **Then** indentation is two spaces.
3. **Given** a file added with CRLF line endings, **When** it is committed, **Then** the stored content uses LF line endings.

---

### User Story 5 - Documentation states the standard (Priority: P3)

A new contributor reads the project documentation and learns which formatters are authoritative, how
to format and verify locally, and what CI enforces, without reading configuration files.

**Why this priority**: Documentation is how the standard survives maintainer turnover, but it is only
useful once the behavior exists; it follows the enforcement work.

**Independent Test**: Follow the documented commands on a clean checkout and confirm they match the
actual behavior; confirm no documentation claims a formatter, target or configuration section that does
not exist.

**Acceptance Scenarios**:

1. **Given** the contributor guide, **When** the contributor reads the development commands, **Then** the format and check targets are listed with accurate descriptions.
2. **Given** the linting guide, **When** the contributor reads it, **Then** it describes the enabled formatters, the import grouping rule and how CI reports formatting findings.
3. **Given** the project overview documentation, **When** the contributor reads it, **Then** it states that formatting is part of the required quality gates and names the authoritative configuration.

---

### Edge Cases

- A file is generated or vendored (for example build output or third-party code): it must be excluded from formatting and from the check so that the check does not fail on content the project does not own.
- A contributor runs the format target without the linter toolchain installed: the target must fail with a clear, actionable message rather than silently doing nothing.
- A file uses mixed indentation or CRLF endings before the standard is introduced: the one-time reformat must normalize it without changing code semantics.
- A documentation or configuration file edited by this change lacks a final newline or contains trailing whitespace: it is normalized in the same commit, while untouched files of the same type stay unchanged.
- A file is added after the standard exists and is formatted differently by the contributor's editor: the check must catch it even if the file compiles and tests pass.
- Import grouping differs only in ordering between standard-library, third-party and project-local groups: the check must treat that as a formatting failure.
- The reformat touches a file whose formatting is embedded in test expectations (for example golden strings): tests must still pass unchanged, confirming no observable behavior changed.
- A formatter configuration references a section or option unsupported by the pinned linter version: the configuration must be rejected at load time rather than ignored silently.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The authoritative lint configuration MUST enable the strict Go formatter and the import organizer as formatters, with the project's module path declared as the local import prefix so that project imports are grouped separately from third-party imports.
- **FR-002**: The authoritative lint configuration MUST keep the v2 schema, MUST keep the declared Go language version aligned with the project's module declaration, and MUST keep linting test files.
- **FR-003**: The project MUST provide a format target that applies the canonical formatting to the whole repository in place.
- **FR-004**: The project MUST provide a check target that verifies formatting only — it MUST NOT modify files and MUST NOT run the other configured linters — and it MUST exit non-zero when any in-scope file deviates from the standard.
- **FR-005**: The format target MUST produce no changes on a repository that already follows the standard.
- **FR-006**: The lint job in continuous integration MUST fail when any in-scope file is unformatted, using the same configuration that contributors run locally.
- **FR-007**: The repository MUST declare editor rules that set LF line endings for all text files, tab indentation for Go sources and Makefiles, and two-space indentation for YAML, JSON and Markdown.
- **FR-008**: The repository MUST declare version-control attributes that store all text files with LF line endings, independent of the contributor's platform.
- **FR-009**: Generated and vendored paths MUST be excluded from formatting checks.
- **FR-010**: The existing Go codebase MUST be brought into compliance with the standard in a single mechanical reformat that changes formatting only; non-Go text files MUST be normalized to the declared editor rules only where this change already edits them, and untouched non-Go files MUST NOT be modified.
- **FR-011**: The tooling and documentation changes MUST be committed separately from the bulk reformat, so each can be reviewed independently.
- **FR-012**: The test suite MUST pass unchanged after both the tooling change and the reformat; no test assertion, expectation or fixture may be modified to accommodate formatting.
- **FR-013**: The user-facing documentation MUST list the format and check commands with accurate descriptions and state which configuration is authoritative.
- **FR-014**: The contributor and agent guidance documents MUST describe the formatting standard, the import grouping rule and the CI enforcement behavior, and MUST NOT describe a configuration section or command that does not exist.
- **FR-015**: Documentation that contradicts the standard (for example a stale statement that no formatters are configured) MUST be corrected in the same change.
- **FR-016**: The change MUST NOT introduce new runtime or test dependencies and MUST NOT alter any command execution, configuration parsing or logging behavior.

### Key Entities

- **Formatting standard**: The set of rules the repository enforces — which formatters apply, how imports are grouped, and which indentation and line-ending conventions apply per file type.
- **In-scope paths**: The files the format and check targets operate on (project sources and configuration) and the generated or vendored paths they exclude.
- **Change set**: The two-commit unit of review — a tooling commit and a reformat commit.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: With one intentionally unformatted source file in the tree, both the formatting check target and the project's lint run exit non-zero and name that file; with the file removed or reformatted, both exit zero.
- **SC-002**: On a clean tree that follows the standard, running the format target leaves the working tree with zero modified files.
- **SC-003**: The full test suite passes with zero test-file modifications after both commits, demonstrating no behavior change.
- **SC-004**: The change set contains exactly two commits — one for tooling and documentation, one for the reformat — and the reformat commit touches no configuration, build or documentation files.
- **SC-005**: A file saved with CRLF endings and mixed indentation in an editor that honours the declared editor rules is stored and committed with LF endings and the file type's declared indentation.
- **SC-006**: The documentation review finds zero statements that contradict the actual configuration, targets or CI behavior (for example a claim that no formatters are configured).

## Assumptions

- The formatter set may include an additional import-grouping formatter alongside the two mandated
  formatters, provided the mandated ones stay enabled and the grouping is deterministic.
- Full linting remains the job of the existing lint target, so the formatting check stays fast enough to run before every commit.
- "In scope" means tracked project sources, tests and configuration; build output, vendored code and
  the temporary directories used by tests are out of scope.
- The one-time reformat is expected to be mostly whitespace, blank lines, composite-literal and
  import-order changes; any file that would require a semantic edit is a defect of the tooling change
  and must be reported rather than silently altered.
- The pinned linter version used by CI supports the v2 formatter section; if it does not, the version
  is raised as part of this change.
- Baseline note: the lint configuration, build targets, editor rules and version-control attributes
  described here already exist in the repository's history; this specification defines the complete
  standard, and the remaining work is documentation alignment plus verification of every acceptance
  criterion above.

## Out of Scope

- Changing the enabled linter set, thresholds or exclusions beyond what the formatter section requires.
- Reformatting generated code, vendored dependencies or binary artifacts.
- Adding pre-commit hooks or editor plugin bundles.
