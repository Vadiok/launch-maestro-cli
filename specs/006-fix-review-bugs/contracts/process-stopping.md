# Contract: stopping a process

**Feature**: `006-fix-review-bugs` | **Spec**: `specs/006-fix-review-bugs/spec.md`
**Date**: 2026-12-18

This contract covers the policy that decides whether a tracked process may be
signaled, the way the identity is confirmed, and the explicit override that
lets the operator stop a process whose identity cannot be verified.

## The policy

> A process whose identity cannot be verified is never signaled — unless the
> operator asks for it explicitly, one named command at a time.

The identity of a tracked process is confirmed through a handle that pins the
process instance:

| Platform | The handle |
|---|---|
| Linux | A `pidfd` (`pidfd_open`), which refers to one process instance |
| Windows | A process handle (`OpenProcess`), which refers to one process object |
| The other platforms | The comparison of the start time, repeated immediately before the signal |

A handle that pins the instance is what makes the guarantee hold: between the
check and the signal the process may end and its identifier may be taken over,
but the signal still reaches the process that was launched — or nothing at all.

## The identity states

| State | The situation | What the stop path does |
|---|---|---|
| tracked | The process is still the one that was launched | The process is signaled, the entry is removed from the tracking file |
| gone | The process is not running anymore | The entry is removed, nothing is signaled |
| reused | The identifier belongs to an unrelated process | The entry is removed, nothing is signaled, the operator is warned |
| unverifiable | The process exists, but the identity cannot be confirmed | Nothing is signaled, the entry stays, the operator is warned, and the command is reported as not stopped |

An entry that has no start time — an entry written by an older version of the
tool — is **unverifiable** whenever the process is alive. It is never
confirmed by liveness alone, because a living process with a reused identifier
is exactly the case the policy exists for.

The entry of an unverifiable process stays in the tracking file: the process may
still be the one that was launched, and the override needs a handle to it.

## The stop sequence

1. The entry of the named command is looked up. A command that is not tracked
   is reported as a warning and the invocation ends successfully.
2. The identity of the process is checked. The states `gone`, `reused` and
   `unverifiable` end the sequence as described above.
3. The process group is signaled with `SIGTERM`, so that the children are
   stopped as well, and the tracked process itself is signaled through the
   pinned handle.
4. The tool waits for the process to end. When the grace period expires, the
   group is signaled with `SIGKILL` and the tool waits again.
5. The entry is removed from the tracking file and the success line is printed.

## The override

The operator can stop a process whose identity cannot be verified on purpose.

| Where | How |
|---|---|
| The command line | `launch-maestro-cli stop -config <config> -name <command> --force-unverified` |
| The public package | `api.Runner.StopUnverified(ctx, name)` |

The override applies to the one named command. `stop-all` has no such option.

Before the process is signaled, the tool writes a loud warning that names the
command and states that the identity could not be verified:

```json
{"time":"…","level":"WARN","msg":"the identity of command cannot be verified, stopping it anyway","name":"api","pid":4242}
```

The process is then signaled as described above, and the success line is
printed.

The method `api.Runner.Stop(ctx, name)` keeps its signature: the override is
added as a new method, because the exported surface of a released library is
not changed in place.

## The messages

| Situation | Message | The invocation |
|---|---|---|
| The command is not tracked | `warning: command is not tracked` | ends successfully, status 0 |
| The identifier was reused | `warning: pid reused by another process, leaving it untouched` | ends successfully, status 0 |
| The identity cannot be confirmed | `warning: cannot verify the process identity, leaving it untouched` | ends successfully, status 0, the command is reported as not stopped |
| The identity cannot be confirmed and the override is used | `warning: the identity of command cannot be verified, stopping it anyway` | stops the process, status 0 |
| The process was stopped | `command "api" stopped` on standard output | ends successfully, status 0 |

The warnings are written through the logger, which writes JSON on standard
error. The text of the table is the `msg` of the entry; the name of the command
is written as its `name` attribute and the process identifier as its `pid`
attribute, so that the fields can be read without parsing the message. The
success line is written on standard output, as it is today, and it names the
command in its text.

## The exit status

| Situation | Status |
|---|---|
| The process was stopped | 0 |
| The command was not tracked | 0 |
| The identity could not be confirmed and the override was not used | 0 |
| The identifier was reused | 0 |
| The tracking file could not be read | 1 |
| The process could not be signaled | 1 |

A refusal to signal a process is not a failure of the invocation: the tool did
what it was asked to do, which is to protect a process it cannot identify.

## What the change does not do

- It does not change the grace periods of the stop sequence: `SIGTERM` first,
  `SIGKILL` after the grace period.
- It does not stop the children of a command by enumerating them: the process
  group is signaled, as it is today.
- It does not change the name or the place of the tracking file.
- It does not add an override to `stop-all`.
