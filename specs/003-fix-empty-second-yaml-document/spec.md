# Feature Specification: Reject Any Second YAML Document

**Feature Branch**: `003-fix-empty-second-yaml-document`

**Created**: 2026-12-16

**Status**: Draft

**Input**: User description: "study @.agents/to-do/BUGS.md & fix BUG-3."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - A second YAML document is rejected even when it holds no commands (Priority: P1)

An operator writes a configuration file that contains a first YAML document with commands, followed by `---` and a second document that holds no commands — for example `commands: []` or an empty document. The README states that "a file with several YAML documents is rejected", but today the tool silently accepts such a file because it only rejects a second document when it contains commands. The operator expects the tool to refuse any second YAML document outright, with an error that names the file and states that multiple documents are not supported, and to start nothing.

**Why this priority**: The accepted behavior contradicts the documented contract, and silently dropping the second document can hide configuration the operator intended to be read, leading to commands being missed or launched with surprising defaults.

**Independent Test**: Load a configuration whose first document holds one command and whose second document holds `commands: []`, then a second variant whose second document is empty, and verify each load fails with the "multiple YAML documents" error and no command is started.

**Acceptance Scenarios**:

1. **Given** a configuration with one document holding commands followed by `---` and a second document holding `commands: []`, **When** the operator loads it, **Then** the load fails with an error that states multiple YAML documents are not supported, and no command is started.
2. **Given** a configuration whose second document is empty (only whitespace or a bare `---` followed by nothing), **When** the operator loads it, **Then** the load fails with the same multiple-documents error, and no command is started.
3. **Given** a configuration with a single document only, **When** the operator loads it, **Then** the load succeeds and the commands are started.

---

### User Story 2 - A trailing document separator is still accepted (Priority: P2)

An operator writes a configuration whose single document is followed by a trailing `---` separator and nothing else. Today this is accepted as a single-document file, and the operator expects it to keep working — a trailing separator is not a second document.

**Why this priority**: This is an existing, documented edge case that the fix must preserve so as not to break configurations that already rely on a trailing separator.

**Independent Test**: Load a configuration with one document followed by `---` and EOF, and verify the load succeeds and the command is started.

**Acceptance Scenarios**:

1. **Given** a configuration with one document holding commands followed by `---` and EOF, **When** the operator loads it, **Then** the load succeeds and the configured command is started.

---

### User Story 3 - Multiple documents with commands remain rejected (Priority: P3)

An operator writes a configuration with two documents each holding commands. Today this is rejected, and the operator expects it to remain rejected — nothing about this path changes.

**Why this priority**: Pins the pre-existing behavior so the fix does not regress the case that already works.

**Independent Test**: Load a configuration with two documents each holding commands, and verify the load fails with the multiple-documents error.

**Acceptance Scenarios**:

1. **Given** a configuration with two documents each holding commands, **When** the operator loads it, **Then** the load fails with an error that states multiple YAML documents are not supported, and no command is started.

---

### Edge Cases

- A second document that contains only comments is still a second document and is rejected.
- A second document that contains an unrelated mapping (not `commands`) is still a second document and is rejected.
- The bare `---` separator followed by EOF is treated as no second document and is accepted.
- A file that begins with `---` before the first document is accepted as a single document.
- Multiple trailing separators (`---` followed by `---`) are treated as empty second documents and rejected.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The tool MUST reject any YAML file that contains a second document, regardless of whether that document holds commands.
- **FR-002**: The rejection MUST be an explicit error that names the file and states that multiple YAML documents are not supported.
- **FR-003**: The tool MUST NOT start any command while the configuration contains more than one document.
- **FR-004**: A single document followed by a trailing `---` separator and nothing else MUST still be accepted as one document.
- **FR-005**: A second document that is empty, holds only whitespace, holds only comments, or holds `commands: []` MUST be rejected.
- **FR-006**: The existing behavior of rejecting two documents that each hold commands MUST be preserved.
- **FR-007**: The fix MUST be covered by an automated regression test that reproduces a second document with empty commands and verifies the load fails, plus tests for the trailing-separator and empty-second-document cases.
- **FR-008**: The fix MUST NOT introduce a new runtime dependency.
- **FR-009**: The fix MUST NOT change the YAML configuration schema, the set of command-line flags, or the exported API of the public library package.
- **FR-010**: The fix MUST NOT alter how a single valid document is parsed, validated, or started.

### Key Entities *(include if feature involves data)*

- **Configuration file**: the YAML file the tool reads to learn which commands to launch and how to launch them.
- **YAML document**: a single YAML document block within the file; documents are separated by `---` markers.
- **Second document**: any YAML document after the first one in the file.
- **Multiple-documents error**: the operator-visible error returned when the file contains more than one YAML document, naming the file and stating that multiple documents are not supported.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: 100% of files whose second document holds `commands: []` are rejected with the multiple-documents error.
- **SC-002**: 100% of files whose second document is empty or holds only whitespace/comments are rejected with the multiple-documents error.
- **SC-003**: 100% of files whose second document holds commands are rejected with the multiple-documents error (pre-existing behavior preserved).
- **SC-004**: 100% of single-document files load and start exactly as before — zero of the existing automated verification checks regress.
- **SC-005**: 100% of single-document files followed by a trailing `---` separator and nothing else are accepted as one document.
- **SC-006**: In 100% of rejections, no command is started.
- **SC-007**: The new automated checks for empty second documents fail before the fix and pass after it.

## Assumptions

- The recommended fix in the bug tracker — "reject any second document (except a bare `---` separator / EOF)" — is adopted, so the code is brought into alignment with the README rather than aligning the README with the code.
- A trailing `---` separator followed by nothing is not a second document and remains accepted, matching the existing test `TestLoad_AcceptsTrailingDocumentSeparator`.
- The rejection is a configuration error, so it is reported as an error and the run does not start.
- The change is confined to `unmarshalConfig` in `internal/config/config.go`; no other package, flag, schema, or public API is affected.
- The fix adds regression tests but does not change the public API, the command-line flags, or the YAML configuration schema.

## Out of Scope

- The other reported defects in the bug tracker (BUG-1, BUG-2, BUG-4 through BUG-10) and the hardening recommendations listed alongside them.
- Changes to the YAML configuration schema, the command-line flags, or the exported API of the public library package.
- Aligning the README with the current (lenient) behavior instead of fixing the code.
