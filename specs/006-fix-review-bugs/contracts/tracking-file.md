# Contract: the tracking file

**Feature**: `006-fix-review-bugs` | **Spec**: `specs/006-fix-review-bugs/spec.md`
**Date**: 2026-12-18

This contract covers the file that records the launched processes, the way the
invocations of the tool share it, and what a reader sees while another
invocation writes it.

## The files

| File | Description |
|---|---|
| `<config>.pids.json` | The tracking file: the launched processes of the configuration |
| `<config>.pids.json.lock` | The lock file that carries the advisory lock between the invocations |

The lock file is created with the permissions `0600` and stays on disk. It is
not removed at the end of a run, because removing it would race with the
invocations that hold it.

## The format

The tracking file is a JSON object whose keys are the command names and whose
values are the tracked process records:

```json
{
  "api": { "pid": 4711, "startTime": 987654321 },
  "worker": { "pid": 4712, "startTime": 987654400 }
}
```

The format does not change. A file written by an older version of the tool,
whose values are a bare number, is still read:

```json
{ "api": 4711 }
```

Such an entry has no start time, and the tool cannot verify the identity of the
process behind it — see `contracts/process-stopping.md`.

| Content of the file | Result |
|---|---|
| A JSON object | The entries are loaded |
| The JSON value `null` | The file is unusable: the entries the store already knows are kept, a warning names the file, and the file is repaired at the next write |
| An entry whose value is `null` | The entry is dropped, the other entries are loaded, a warning names the file and the dropped entries |
| A file that is not valid JSON, or not a JSON object | An explicit error; the file is left untouched, so that the processes it tracks are not orphaned |

## The writes

Every write follows the same sequence:

1. take the lock;
2. read the tracking file from disk again;
3. apply the change to the entries that were just read;
4. write the result atomically — a temporary file in the same directory, then
   a rename — with the permissions `0600`;
5. release the lock.

Because the file is read again under the lock, the entries that another
invocation wrote in the meantime are part of the result: two invocations that
record a command at the same time both end up in the file.

The mutex of the store keeps its role: it protects the entries of the store
inside one process.

## The readers

A reader never sees a partially written file, because the file is replaced by a
rename and never written in place. The rename is atomic on the file systems
that the tool supports, so a reader either sees the old file or the new one.

The lock is not needed for that: the lock serializes the writers, the rename
protects the readers.

## When the file cannot be locked

A file system may not support the advisory lock, and the lock file may not be
creatable.

| Situation | Result |
|---|---|
| The lock cannot be taken | The tool warns that the file cannot be locked and that concurrent invocations may lose entries, and it continues without the lock |
| The lock cannot be taken and a command is recorded | The command is recorded anyway |
| The lock cannot be taken | The tracking file stays readable and undamaged |

The warning is written through the logger, which names the tracking file in the
`path` attribute of the entry:

```json
{"time":"…","level":"WARN","msg":"cannot lock the pid store, concurrent invocations may lose entries","path":"<config>.pids.json"}
```

The guarantee that concurrent invocations never lose an entry therefore holds
on the file systems that support the lock. On the others the run continues and
the operator is told about the limitation.

## What the change does not do

- It does not change the format of the tracking file, so that the file of a
  running installation stays readable by the version that wrote it.
- It does not change the name or the place of the tracking file.
- It does not remove the lock file.
- It does not make a run fail because the file cannot be locked.
