# Research: Reject Any Second YAML Document

**Feature**: BUG-3 — Second YAML document with empty `commands` silently accepted
**Date**: 2026-12-16

## Decision

Reject any second YAML document except a bare `---` separator followed by EOF, by treating any non-EOF result from the second `decoder.Decode` call in `unmarshalConfig` as `errMultipleYAMLDocuments`, regardless of whether the second document contains commands.

## Rationale

- Brings `internal/config/config.go` into alignment with README.md:237-238 ("A file with several YAML documents is rejected: the configuration must be a single document.") and with the bug tracker's recommended fix.
- Preserves the existing trailing-separator acceptance (`TestLoad_AcceptsTrailingDocumentSeparator`): a single document followed by `---` and EOF decodes the second document as `io.EOF`, which is not an error.
- Minimal, single-function change confined to `unmarshalConfig`; no new runtime dependency; no change to YAML schema, CLI flags, or public API.
- A regression test covers the empty second document (`commands: []`) while the existing trailing-separator test continues to pass.

## Alternatives considered

1. **Align the README with the lenient code** (document that empty second documents are accepted) — rejected. This weakens the documented contract and silently drops operator-intended configuration, leading to commands being missed or launched with surprising defaults.

2. **Reject only non-empty second documents** (keep current `len(extra.Commands) > 0` check) — rejected. This is the buggy behavior being fixed; `commands: []` and empty/whitespace/comments-only second documents would still be silently accepted.

3. **Introduce a second YAML parser or a pre-scan for `---`** — rejected. Would add a dependency and complexity; the existing `yaml.v3` decoder already detects multiple documents via repeated `Decode` calls.

## Supporting evidence

- Bug location: `internal/config/config.go`, `unmarshalConfig` (~L194-217), `errMultipleYAMLDocuments` sentinel (~L131).
- Existing tests: `TestLoad_RejectsMultipleDocuments` (two command-carrying docs → rejected), `TestLoad_AcceptsTrailingDocumentSeparator` (single doc + trailing `---` → accepted).
- Reproduction: a file with `commands: [...]` + `---` + `commands: []` is currently accepted (the second document silently dropped).
