# Data Model: Reject Any Second YAML Document

**Feature**: BUG-3
**Date**: 2026-12-16

## Entities

### Configuration file
The YAML file the tool reads to learn which commands to launch and how to launch them. Must contain exactly one YAML document.

### YAML document
A single YAML document block within the file. Documents are separated by `---` markers.

### Second document
Any YAML document after the first one in the file. Empty, whitespace-only, comments-only, `commands: []`, and command-carrying second documents are all treated identically: the file is rejected. The tolerated trailing separator of FR-004 is not a second document — it is a `---` line that is the last line of the file, with only its line terminator after it.

### Multiple-documents error
The operator-visible error returned when the file contains more than one YAML document. Names the absolute path of the loaded file, added by the loader when it wraps `errMultipleYAMLDocuments`, and states that multiple YAML documents are not supported. Returned by `unmarshalConfig` as `errMultipleYAMLDocuments`.

## Validation rules (from requirements)

| Rule | Input | Expected |
|------|-------|----------|
| FR-001 / FR-005 | Second document: empty, whitespace-only, comments-only, `commands: []`, or command-carrying | Rejected with multiple-documents error |
| FR-004 | Final line is exactly `---` (optionally followed by spaces or tabs), only its line terminator after it | Accepted as one document |
| FR-006 | Two command-carrying documents | Rejected (pre-existing behavior preserved) |
| FR-010 | Single valid document | Parsed/started exactly as before |
| FR-002 | Any rejection | Error states that multiple YAML documents are not supported |
| FR-011 | Any rejection, through `Load` and through `LoadRaw` | Error names the absolute path of the loaded file |

## State transitions

None. `unmarshalConfig(data []byte) (*Config, error)` is a stateless validation function: identify document separators in the raw bytes (a `---` line at column 0; an indented `---` inside a block scalar is content; a separator that opens the file starts the first document), tolerate only a separator that is the last line of the file with nothing after it, then decode the first document and any further document; more than one document is an error, otherwise return the first.

## Relationships

- `unmarshalConfig` is called by `Load` and `LoadRaw` in `internal/config/config.go`; both inherit the stricter multi-document rejection automatically.
- `errMultipleYAMLDocuments` is a package-level sentinel error in `internal/config/config.go`; its message is already English and names the constraint (multiple YAML documents not supported).
