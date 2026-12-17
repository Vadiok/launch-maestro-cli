# Contract: process tracking file format

**Feature**: `001-fix-pid-null-panic` | **Spec**: `specs/001-fix-pid-null-panic/spec.md`
**Date**: 2026-12-15

The tracking file is `<config-path>.pids.json`. This contract describes the
content the tool accepts, the content it rejects, and how it repairs a file
that it cannot use.

## Accepted content

### Current format

A JSON object that maps a command name to a process record:

```json
{
  "api": {"pid": 12345, "startTime": 987654321}
}
```

`startTime` is absent when the start time of the process could not be
determined.

### Older format

A JSON object that maps a command name to a process id:

```json
{
  "api": 12345
}
```

The older format keeps producing the same entries as before (FR-008).

### Empty content

| Content | Result |
|---|---|
| The file does not exist | Empty store, no error, no warning |
| The file is empty (zero bytes) | Empty store, no error, no warning |
| The file contains `{}` | Empty store, no error, no warning |

## Unusable content

| Content | Result |
|---|---|
| The file contains `null` | Treated as an empty store. A warning names the file and states that the previous tracking data was not usable. The launch is not blocked. |
| An entry has the value `null`, for example `{"api": null}` | The entry is dropped, the other entries are kept. A warning names the file and states that the previous tracking data was not usable. |

Whitespace around the content does not matter: `null`, ` null\n` and
`\nnull ` are the same content.

## Rejected content

| Content | Result |
|---|---|
| Text that is not valid JSON | An error that names the file and the reason. The file is left untouched, so that the processes it tracks are not orphaned. |
| A JSON value that is not an object, for example `[]` or `"x"` | The same error. |

The launch is refused in this case (FR-006).

## Repair rules

1. Reading the file never modifies it (FR-013).
2. The file is rewritten when the store is next written — by recording or
   removing a tracked process (FR-004).
3. The rewrite is atomic: a temporary file in the same directory, then a
   rename. The file keeps the restrictive permissions of the store.
4. A failed rewrite is a warning, not a failure: the run continues, and the
   file stays unusable until the next successful write.
5. After a rewrite, the file contains a valid JSON object with the tracked
   entries, and never `null` (FR-004, SC-002).

## Compatibility

The format itself does not change: no new fields are added, and no existing
field is removed or renamed. The file written by a fixed version can be read
by an older version, because the repaired content is the same object that the
older version writes today.
