# Research: Reject Any Second YAML Document

**Feature**: BUG-3 — Second YAML document with empty `commands` silently accepted
**Date**: 2026-12-16

## Decision

Reject any second YAML document. Document separators are identified in the raw file text: a line that consists of `---` at column 0 (optionally followed by spaces or tabs) is a separator, an indented `---` inside a block scalar is content, and a separator that opens the file starts the first document. Exactly one separator is tolerated — one that is the last line of the file, with only its line terminator after it. Any separator followed by further content (a blank line, a comment-only line, or any other content) means a second document and is rejected. The file is decoded document by document, and any document after the first is decoded into `yaml.Node`, so that an unknown field in a second document cannot mask the multiple-documents error.

## Rationale

- Brings `internal/config/config.go` into alignment with README.md:274-275 ("A file with several YAML documents is rejected: the configuration must be a single document.") and with the bug tracker's recommended fix.
- Preserves the existing trailing-separator acceptance (`TestLoad_AcceptsTrailingDocumentSeparator`): a single document followed by a final `---` line and EOF stays accepted.
- The raw-text step is required, not optional: a YAML parser reports a trailing `---` and a `---` followed by a second document with the same signal — both decode as a successful second (null) document — so decoder results and document counting alone cannot distinguish the accepted case from the rejected ones.
- Minimal change confined to `internal/config` (`unmarshalConfig` and the error path in `Load`/`LoadRaw`); no new runtime dependency; no change to YAML schema, CLI flags, or public API.
- A regression test covers the empty second document (`commands: []`) while the existing trailing-separator test continues to pass.

## Alternatives considered

1. **Align the README with the lenient code** (document that empty second documents are accepted) — rejected. This weakens the documented contract and silently drops operator-intended configuration, leading to commands being missed or launched with surprising defaults.

2. **Reject only non-empty second documents** (keep current `len(extra.Commands) > 0` check) — rejected. This is the buggy behavior being fixed; `commands: []` and empty/whitespace/comments-only second documents would still be silently accepted.

3. **Introduce a second YAML parser** — rejected. It would add a dependency; the existing `yaml.v3` decoder already parses the documents.

4. **Pre-scan the raw file for `---` separators** — adopted. The scan is required because the decoder cannot distinguish a tolerated trailing separator from a second document: `yaml.v3` reports a trailing `---`, a `---` followed by a blank line, a `---` followed by a comment, and a `---` followed by a second document with the same signal (a successful, empty second document). The scan stays in `internal/config` and uses no new dependency.

## Supporting evidence

- Bug location: `internal/config/config.go`, `unmarshalConfig` (~L194-217), `errMultipleYAMLDocuments` sentinel (~L131).
- Existing tests: `TestLoad_RejectsMultipleDocuments` (two command-carrying docs → rejected), `TestLoad_AcceptsTrailingDocumentSeparator` (single doc + trailing `---` → accepted).
- Reproduction: a file with `commands: [...]` + `---` + `commands: []` is currently accepted (the second document silently dropped).
- Verified with `gopkg.in/yaml.v3` v3.0.1: the second `Decode` call returns a successful, empty document (no error) for `---` at EOF, `---` plus a blank line, `---` plus a comment, and `---` plus `commands: []`; a `---` line indented inside a block scalar and a leading `---` both yield no second document.
