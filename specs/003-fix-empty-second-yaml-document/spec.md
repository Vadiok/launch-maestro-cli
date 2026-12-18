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

**Independent Test**: Load a configuration with one document followed by `---` and EOF, and verify the load succeeds and the command is present in the loaded configuration.

**Acceptance Scenarios**:

1. **Given** a configuration with one document holding commands followed by `---` and EOF, **When** the operator loads it, **Then** the load succeeds and the configured command is present in the loaded configuration.

---

### User Story 3 - Regression guard: multiple documents with commands remain rejected (covered by FR-001) (Priority: P3)

An operator writes a configuration with two documents each holding commands. Today this is rejected, and the operator expects it to remain rejected — nothing about this path changes.

**Why this priority**: Pins the pre-existing behavior so the fix does not regress the case that already works.

**Independent Test**: Load a configuration with two documents each holding commands, and verify the load fails with the multiple-documents error.

**Acceptance Scenarios**:

1. **Given** a configuration with two documents each holding commands, **When** the operator loads it, **Then** the load fails with an error that states multiple YAML documents are not supported, and no command is started.

---

### Edge Cases

The accept/reject split is decided by the file text, because a YAML parser reports a trailing `---` and a `---` followed by a second document with the same signal (a successful, empty second document). A line that consists of `---` at column 0 (optionally followed by spaces or tabs) is a document separator; a `---` line indented inside a block scalar is content, not a separator. A separator that opens the file starts the first document. Exactly one separator is tolerated: one that is the last line of the file, with only its line terminator after it.

- A file whose last line is exactly `---` (optionally followed by spaces or tabs) and which holds nothing after that line holds a single document and is accepted.
- A file that holds a `---` separator anywhere after the first document holds more than one document and is rejected, even when the second document is empty, holds only whitespace, holds only comments, or holds `commands: []`.
- A second document that holds an unrelated mapping (not `commands`) is still a second document and is rejected.
- A file that begins with `---` before the first document is accepted as a single document.
- A file that holds `---` followed by a further `---` holds more than one document and is rejected.
- A `---` line indented inside a block scalar is content, not a document separator, and does not make the file multi-document.
- A `---` separator followed by a blank line or by a comment-only line starts a second, empty document and is rejected.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The tool MUST reject any YAML file that holds more than one YAML document, regardless of whether the second document holds commands.
- **FR-002**: The rejection MUST be an explicit error that states that multiple YAML documents are not supported.
- **FR-003**: The tool MUST NOT start any command while the configuration contains more than one document.
- **FR-004**: A file whose final line is exactly `---` (optionally followed by spaces or tabs), with only its line terminator after it, MUST still be accepted as one document.
- **FR-005**: A second document that is empty, holds only whitespace, holds only comments, or holds `commands: []` MUST be rejected. The tolerated trailing separator of FR-004 is not a second document.
- **FR-006**: The existing rejection of two documents that each hold commands MUST be preserved as a regression guard; FR-001 generalizes it.
- **FR-007**: The fix MUST be covered by an automated regression test that reproduces a second document with empty commands and verifies the load fails, plus tests for the trailing-separator and empty-second-document cases.
- **FR-008**: The fix MUST NOT introduce a new runtime dependency.
- **FR-009**: The fix MUST NOT change the YAML configuration schema, the set of command-line flags, or the exported API of the public library package.
- **FR-010**: The fix MUST NOT alter how a single valid document is parsed, validated, or started.
- **FR-011**: The multiple-documents error MUST name the configuration file with its absolute path, and both `Load` and `LoadRaw` MUST report it that way.

### Key Entities *(include if feature involves data)*

- **Configuration file**: the YAML file the tool reads to learn which commands to launch and how to launch them.
- **YAML document**: a single YAML document block within the file; documents are separated by `---` markers.
- **Second document**: any YAML document after the first one in the file. The tolerated trailing separator of FR-004 is not a second document — it is a `---` line that is the last line of the file, with only its line terminator after it.
- **Multiple-documents error**: the operator-visible error returned when the file contains more than one YAML document, naming the absolute path of the loaded file and stating that multiple documents are not supported.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Every file whose second document holds `commands: []` is rejected with the multiple-documents error, as asserted by the cases of `TestLoad_RejectsSecondDocument`.
- **SC-002**: Every file whose second document is empty or holds only whitespace/comments is rejected with the multiple-documents error, as asserted by the cases of `TestLoad_RejectsSecondDocument`.
- **SC-003**: Every file whose second document holds commands is rejected with the multiple-documents error, as asserted by `TestLoad_RejectsMultipleDocuments` (pre-existing behavior preserved).
- **SC-004**: Every single-document file loads and starts exactly as before — zero of the existing automated verification checks regress, as asserted by the module-wide suite run in T011.
- **SC-005**: Every single-document file followed by a final `---` line and nothing after it is accepted as one document, as asserted by `TestLoad_AcceptsTrailingDocumentSeparator`.
- **SC-006**: In every rejection observed by the end-to-end check of T009, the CLI exits non-zero and no command is started.
- **SC-007**: The new automated checks for empty second documents fail before the fix and pass after it, as asserted by the red-then-green run of `TestLoad_RejectsSecondDocument`.

## Assumptions

- The recommended fix in the bug tracker — "reject any second document (except a bare `---` separator / EOF)" — is adopted, so the code is brought into alignment with the README rather than aligning the README with the code.
- A trailing `---` separator that is the final line of the file and is followed by nothing is not a second document and remains accepted, matching the existing test `TestLoad_AcceptsTrailingDocumentSeparator`.
- Because a YAML parser reports a trailing `---` and a `---` followed by a second document with the same signal, the tolerated trailing separator is identified in the raw file text, and the remaining bytes are decoded.
- The rejection is a configuration error, so it is reported as an error and the run does not start.
- The change is confined to `internal/config` (`unmarshalConfig` and the error path in `Load`/`LoadRaw`); no other package, flag, schema, or public API is affected.
- The fix adds regression tests but does not change the public API, the command-line flags, or the YAML configuration schema.

## Out of Scope

- The other reported defects in the bug tracker (BUG-1, BUG-2, BUG-4 through BUG-10) and the hardening recommendations listed alongside them.
- Changes to the YAML configuration schema, the command-line flags, or the exported API of the public library package.
- Aligning the README with the current (lenient) behavior instead of fixing the code.
