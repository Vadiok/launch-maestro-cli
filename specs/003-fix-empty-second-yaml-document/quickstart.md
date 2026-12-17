# Quickstart: Reject Any Second YAML Document

**Feature**: BUG-3
**Date**: 2026-12-16

## Prerequisites

- Go toolchain 1.27+
- Repository checked out at `/mnt/store/Projects/go/launch-maestro-cli`

## Setup

None beyond building the project:

```sh
go build ./...
```

## Validation scenarios

Run each scenario against a temp YAML file created in `$(mktemp -d)`.

### 1. Empty second document is rejected

Create `config.yaml`:

```yaml
commands:
  - name: "app"
    cmd: "bin"
---
commands: []
```

Run:

```sh
go run ./cmd/launch-maestro-cli validate config.yaml
```

Expected: exit non-zero; error states multiple YAML documents are not supported; no command started.

### 2. Whitespace-only second document is rejected

Same as above, but the second document contains only spaces/newlines after `---`.

Expected: exit non-zero with multiple-documents error.

### 3. Trailing separator accepted

Create `config.yaml`:

```yaml
commands:
  - name: "app"
    cmd: "bin"
---
```

Expected: exit zero; the single command is loaded/started (existing test `TestLoad_AcceptsTrailingDocumentSeparator` covers this).

### 4. Two command-carrying documents rejected

Create `config.yaml`:

```yaml
commands:
  - name: "app"
    cmd: "bin"
---
commands:
  - name: "other"
    cmd: "bin2"
```

Expected: exit non-zero with multiple-documents error (pre-existing behavior preserved).

### 5. Single valid document unaffected

Create `config.yaml` with one `commands:` document only.

Expected: exit zero; commands loaded/started exactly as before the fix.

## Full test suite

```sh
go test -race ./internal/config/...
```

The new regression test for an empty second document (`commands: []`) must fail before the fix and pass after it; all existing config tests must continue to pass.

## References

- Spec: `spec.md`
- Plan: `plan.md`
- Research: `research.md`
- Data model: `data-model.md`
- Implementation target: `internal/config/config.go` (`unmarshalConfig`), `internal/config/config_test.go`
