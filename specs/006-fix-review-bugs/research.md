# Research: Fix Remaining Code-Review Bugs

**Feature**: `006-fix-review-bugs` | **Spec**: `specs/006-fix-review-bugs/spec.md`
**Date**: 2026-12-18

All NEEDS CLARIFICATION items from the Technical Context of `plan.md` are resolved
below. Each decision states what was chosen, why, and what was rejected.

## R-001 — The reference forms the expansion recognizes

**Decision**: The expansion recognizes exactly four forms and reports every other
form as unsupported:

| Form | Meaning |
|---|---|
| `$VAR` | The value of `VAR`, or an empty string with a warning when it is not set |
| `${VAR}` | The same, written with braces |
| `${VAR:-default}` | The value of `VAR` when it is set and not empty, otherwise `default` |
| `${VAR:?message}` | The value of `VAR`; the configuration fails when it is unset or empty |

Everything else — `${VAR:=x}`, `${VAR:+x}`, `${VAR-x}`, `${VAR?x}`, an empty
`${}`, a name that starts with a digit — is an unsupported form: it expands to an
empty string, produces a warning that names the form, and does not stop the run.

**Rationale**: The specification names `${VAR:-default}` (FR-010) and keeps the
existing `:?` form (FR-014), and it asks for an explicit warning for every other
form (FR-013). A closed list of four forms is the smallest set that satisfies the
three, and it is the set that a POSIX shell user expects. The operator of the
`:=`, `:+` and the bare `-`, `=`, `?`, `+` variants is usually looking for shell
behavior the tool does not implement; silently expanding them to an empty string
would hide the mistake, so they are named in a warning.

**Alternatives considered**:
- *Keep treating an unknown form as a variable name*: rejected. That is the
  defect itself: `${MISSING:-fallback}` is reported as the variable
  "MISSING:-fallback", which sends the operator looking for a variable that does
  not exist.
- *Implement the whole POSIX set (`:=`, `:+`, `-`, `=`, `+`)*: rejected. The
  specification asks for the default form only, and `:=` would write back into
  the environment of the child, which is a new capability, not a fix.
- *Fail the configuration on an unsupported form*: rejected. FR-013 requires the
  configuration to load and the run to continue.

## R-002 — The scanner replaces `os.Expand`

**Decision**: `internal/config/env.go` grows a scanner that walks the value and
recognizes the references itself. `os.Expand` is no longer used for the
expansion.

**Rationale**: `os.Expand` cannot express the required behavior. Its name
scanner stops at the first `}`, so `${VAR:-${OTHER}}` is captured as the name
`VAR:-${OTHER` — a nested reference in a default is impossible with it — and it
has no notion of a default, a required form or an unsupported form, which is why
the tool re-parses the captured name by hand today (`parseEnvReference`, a
handful of lines that split on the first `:?`). A scanner that owns the grammar
removes the re-parsing, supports nested defaults and reports the forms it does
not know.

The scanner keeps the rest of the pipeline unchanged: the values of the `env`
map are expanded first, then `cmd`, `args` and `cwd` are expanded against the
resolved map, and the map takes precedence over the environment of the process
(R-009 of the earlier decisions of this project, preserved here).

**Alternatives considered**:
- *Keep `os.Expand` and post-process the captured names*: rejected. It cannot
  express a nested default, because the closing brace of the inner reference is
  consumed by the outer one.
- *Write the expansion with a regular expression*: rejected. A regular
  expression cannot balance the braces of a nested default, and the grammar is
  small enough for a scanner.

## R-003 — When the default is used

**Decision**: The default of `${VAR:-default}` is used when `VAR` is unset **or**
when it is set to an empty string. The value of `VAR` is used when it is set to a
non-empty value.

**Rationale**: This is the behavior of a POSIX shell, and it is what FR-011
requires ("unset or empty uses the default"). The specification of the earlier
clarification of this project says the same. The empty case matters: an
environment variable that is set but empty is a common way to say "not
configured", and treating it as configured would silently produce an empty
argument.

**Alternatives considered**:
- *Use the default only when the variable is unset*: rejected. FR-011 names the
  empty case explicitly, and it is the shell behavior.

## R-004 — Nested references in a default, and when the default is evaluated

**Decision**: A default may contain further references. They are resolved with
the same expander, against the `env` map of the command first and the
environment of the process second — and they are resolved **only when the
default is actually used**. When the variable is set to a non-empty value, the
text of the default is never looked at: no reference inside it is resolved, no
warning is produced for it, and a broken reference inside it cannot fail the
configuration.

**Rationale**: FR-012 requires the nested reference to be resolved when the
default is used. Resolving the default eagerly would contradict the rule that a
default is only evaluated when it is actually used, and it would produce
warnings for text that never reaches the command.

**Alternatives considered**:
- *Resolve the default eagerly, at the time the reference is parsed*: rejected.
  It would report missing variables inside defaults that are never used, and it
  would make the result depend on the order of the references in the value.

## R-005 — The warning for an unsupported form

**Decision**: An unsupported form produces a warning that names the form
itself, for example:

```text
command "app": unsupported environment reference form "${VAR:=x}" is not supported
```

The reference expands to an empty string, the configuration loads, and the run
continues.

**Rationale**: FR-013 requires a warning that names the unsupported form. The
warning goes through the existing mechanism — a string in `Config.Warnings`,
which the CLI already prints through the logger on the run path and on the
`validate` path — so no new reporting channel is needed. Naming the form rather
than a variable name is what makes the warning actionable.

**Alternatives considered**:
- *Report the whole value instead of the form*: rejected. The operator has to
  find the offending reference in the value themselves.
- *Log the warning from the config package*: rejected. `internal/config` has no
  logger, by design: it is a pure package that returns warnings.

## R-006 — The required form keeps its behavior

**Decision**: `${VAR:?message}` keeps failing the configuration when `VAR` is
unset or empty. The message is used verbatim; when it is empty, the name of the
variable is used as the message. The failure is unchanged: the error wraps the
existing sentinel `errEnvVarRequired` and is reported with the command and the
field it belongs to.

**Rationale**: FR-014 requires the existing behavior to be preserved, and the
existing tests (`TestResolveEnvVars_RequiredVariable`) pin it. The new scanner
therefore recognizes the `:?` form and produces exactly the same error.

**Alternatives considered**: none — the form is not in question.

## R-007 — The "not set" warning is not raised when a default is used

**Decision**: A reference with a default that is used because the variable is
unset does **not** produce the "environment variable "X" is not set" warning. A
reference without a default keeps producing it.

**Rationale**: The user story is explicit: "the default is used and no
"variable is not set" warning is reported". The warning about a missing
variable exists because the operator probably made a mistake; when a default was
written on purpose, the missing variable is not a mistake.

**Alternatives considered**:
- *Report the warning anyway, as an information*: rejected. It would reintroduce
  exactly the noise that the defect complains about.

## R-008 — A dollar sign that cannot start a name

**Decision**: `$$` is a literal dollar sign. A `$` that is followed by a
character that cannot start a name (`$1`, `$-`, `$.`) is a literal dollar sign
as well. Neither produces a warning.

**Rationale**: The scanner must be total: every `$` has to mean something. The
old code sent `$$` to `os.Expand`, which looks up a variable literally named
`$`, finds nothing and reports "environment variable "$" is not set" — a
warning about a variable that cannot exist. Making `$$` the escape for a
literal dollar sign removes that warning and gives the operator a way to write a
dollar sign. The behavior is documented in the README together with the other
forms.

**Alternatives considered**:
- *Keep the old behavior of `$$`*: rejected. It would mean deliberately
  implementing a lookup of a variable named `$`.
- *Treat `$$` as an error*: rejected. It would break configurations that
  contain a dollar sign today without a corresponding defect report.

## R-009 — The environment of a command is resolved once, in one place

**Decision**: The scanner is used for every value that is expanded today: the
values of the `env` map, `cmd`, every entry of `args` and `cwd`. The values of
the `env` map are expanded first, so that the other fields are resolved against
the already resolved map. The map takes precedence over the environment of the
process, as it does today.

**Rationale**: This is the existing order and it is not in question. Keeping it
means the new form behaves exactly like the old ones in every field.

**Alternatives considered**: none.

## R-010 — The Windows command line is built for both parsers at once

**Decision**: In shell mode on Windows the payload that is handed to `cmd.exe`
is built as follows:

1. The **inner** text is the raw command string, followed by every argument
   encoded with the rules of the C runtime argument parser (`CommandLineToArgvW`):
   the argument is wrapped in double quotes, a literal `"` inside it becomes
   `\"`, and the backslashes in front of a `"` are doubled. This is the
   encoding that `syscall.EscapeArg` produces, and it is the encoding that
   makes the program receive the argument byte for byte.
2. Every character that `cmd.exe` treats as a metacharacter (`&`, `|`, `<`,
   `>`, `^` and the newline) and that lies **outside** a quoted region of the
   inner text is escaped with `^`, the escape character of `cmd.exe`. The
   regions are computed the way `cmd.exe` computes them: every `"` toggles the
   region, and a backslash is not an escape for `cmd.exe`.
3. The payload is the inner text wrapped in one pair of double quotes, and
   `cmd.exe` is started with `/S /C`. The `/S` switch makes `cmd.exe` strip
   that one pair and process the rest as it is, which is what lets the raw
   command be a quoted path such as `"C:\Program Files\app.exe"`.

**Rationale**: The argument is read by two parsers. The program reads it with
the rules of `CommandLineToArgvW`; `cmd.exe` reads it first, to find the
command and to look for metacharacters that would start a second command. The
two parsers disagree about the backslash: `cmd.exe` has no backslash escape, so
the `\"` of the C runtime rules ends the quoted region for `cmd.exe` and a
following `&` would start a second command — the injection the tracker
describes. Escaping the metacharacters that fall outside a region with `^`
fixes that: `cmd.exe` treats the escaped character as literal and removes the
caret before it hands the line to the program, so the program still receives the
character unchanged and the C runtime rules still decode the argument exactly.

The rule "a metacharacter outside a region is escaped" is also what makes the
encoding robust against a literal `"` in an argument: the literal quote ends the
region for `cmd.exe`, and the metacharacters that follow it are then outside a
region and are escaped, so no second command can start.

The encoder itself does not depend on the platform and is therefore unit-tested
on every platform; only the choice of the shell binary and its flags stay in
the build-tagged files.

**Alternatives considered**:
- *Keep the current quoting (`"` plus `\"`)*: rejected. That is the defect:
  `cmd.exe` does not know the backslash escape, so the quoted region ends at
  the wrong place.
- *Do not use `cmd.exe` at all for the arguments*: rejected. The raw command
  string must keep its operators (FR-017), and `cmd.exe` stays the shell of the
  Windows shell mode according to the assumptions of the specification.
- *Use PowerShell with single-quote doubling*: rejected. The assumptions of the
  specification fix `cmd.exe` as the shell.
- *Escape every metacharacter, also inside a region*: rejected. Inside a quoted
  region `cmd.exe` treats `^` as an ordinary character, so the caret would
  reach the program and change the argument.

## R-011 — The residual limitation of the Windows quoting, and how it is checked

**Decision**: The encoding rests on one behavior of `cmd.exe`: a caret that
escapes a metacharacter outside a quoted region is removed before `cmd.exe`
hands the command line to the program, while a caret inside a quoted region is
an ordinary character. The behavior is verified by an automated check on
Windows, and the check is the arbiter: if it shows that the guarantee does not
hold, the encoding is wrong and is corrected before the feature is complete
(FR-007), rather than the guarantee being softened:

1. A unit test on every platform pins the encoded command line for a table of
   arguments (spaces, an embedded quote, `%VAR%`, `!VAR!`, `&`, `|`, `<`, `>`,
   `^`, an empty argument, an argument with a newline).
2. A Windows-only test decodes the encoded command line with
   `windows.DecomposeCommandLine`, which is the real `CommandLineToArgvW`, and
   compares the result with the configured arguments.
3. A Windows-only test starts a real child process through `cmd.exe` and
   compares the arguments the child receives with the configured ones.

If the end-to-end test shows that `cmd.exe` passes the caret through, the
encoder has to escape the metacharacters differently and the contract in
`contracts/shell-mode.md` has to name the limitation that remains. The
contract therefore keeps a section for the limitations that remain, as FR-009
requires.

**Rationale**: The rules of the two parsers are not documented in one place,
and the exact behavior of `cmd.exe` is only observable on Windows. Pinning the
behavior with a test that runs the real interpreter is the only way to make the
guarantee of FR-007 and FR-008 an evidence rather than an assumption.

**Alternatives considered**:
- *Rely on the reasoning alone*: rejected. The guarantee is about the bytes the
  program receives, so it has to be measured.

## R-012 — The warning about the percent references

**Decision**: Before a shell-mode command starts on Windows, every argument
that contains a percent reference to a variable that is **set** in the
environment of the command produces a warning that names the argument:

```text
command "app": argument 1 contains the percent reference "%HOME%", which cmd.exe expands
```

The reference to a variable that is not set is not reported: `cmd.exe` leaves it
alone, so the argument reaches the command unchanged. An exclamation reference
(`!VAR!`) is not reported either, because the delayed expansion of `cmd.exe` is
off by default.

The check looks at the environment of the command — the `env` map of the command
first, the environment of the process second — which is the same environment the
command is started with.

**Rationale**: FR-007 accepts exactly one exception to the guarantee that the
arguments arrive unchanged: `cmd.exe` expands a percent reference to a variable
that is set, and no quoting prevents it. FR-025 requires the tool to warn
before the command starts and to name the argument, and to let the run
continue. The check is a pure function over the argument text and the
environment, so it is unit-tested on every platform.

**Alternatives considered**:
- *Report every percent reference*: rejected. A reference to a variable that is
  not set reaches the command unchanged, so there is nothing to warn about.
- *Report the exclamation references too*: rejected. The delayed expansion is
  off by default, so the argument arrives unchanged.

## R-013 — The shell is an explicit, per-command choice

**Decision**: The configuration gains a `shell_path` field next to `shell`. When
it is empty, the documented default is used: `/bin/sh` on Unix-like systems and
`cmd.exe` on Windows. When it is set, it names the shell to run.

The environment variable `SHELL` is no longer consulted on Unix-like systems.

**Rationale**: FR-015 requires a deterministic shell that does not depend on the
login shell of the user: `$SHELL` is often `fish`, `nushell` or `csh`, whose
`-c` and quoting rules differ from POSIX, so the same configuration behaves
differently on two machines. FR-016 requires the choice to be made per command,
and the clarification of the specification confirms that there is no
whole-run setting. `/bin/sh` is the shell the README has always promised, and
`cmd.exe` stays the shell on Windows, as the assumptions of the specification
require.

**Alternatives considered**:
- *Keep `$SHELL` as the default and only add `shell_path`*: rejected. The
  defect is the dependence on the login shell; keeping it as the default would
  leave the defect in place.
- *Add a whole-run setting in addition to the per-command field*: rejected. The
  clarification of the specification fixes the per-command field.

## R-014 — `shell_path` is not expanded and does not change the `list` table

**Decision**: The value of `shell_path` is not expanded: it is used as it is
written. A `shell_path` on a command whose `shell` is `false` produces a
warning, as a setting that has no effect must. The table of the `list`
subcommand keeps its columns; `shell_path` is not added to it.

**Rationale**: The specification lists the places where environment references
are expanded today — `cmd`, `args`, `cwd` and the values of the `env` map — and
the scope boundary keeps new capabilities out. The constitution requires that a
setting without an effect produces a warning, so a `shell_path` without
`shell: true` is reported. The output of the `list` subcommand is a user-facing
contract, and the specification does not ask for a new column.

**Alternatives considered**:
- *Expand `shell_path` like `cwd`*: rejected. It would add a fifth place where
  references are expanded, which the specification does not ask for.
- *Add a `SHELL_PATH` column to the `list` table*: rejected. It would change
  the output of a command that the specification does not mention.

## R-015 — The tracking file is protected by a lock on a separate file

**Decision**: The read-modify-write of the tracking file is serialized by an
advisory lock on a separate file, `<config>.pids.json.lock`, next to the
tracking file. The lock file is created with the permissions `0600` and stays
on disk; it is not removed, because removing it would race with the processes
that hold it.

Every write follows the same sequence:

1. take the lock;
2. read the tracking file from disk again;
3. apply the change to the entries read in step 2;
4. write the result atomically (a temporary file in the same directory, then a
   rename);
5. release the lock.

**Rationale**: The mutex of the store protects one process; two invocations of
the tool have two stores and lose each other's entries (FR-001). The lock has
to cover the whole read-modify-write, and it cannot be the tracking file
itself, because the tracking file is replaced by a rename and the lock would
belong to the old file. A separate lock file is the standard answer and it works
with the atomic write that is already in place.

Re-reading the file under the lock (step 2) is what makes the entries of the
other invocations survive: the store merges the entries it already knows with
the ones it just read, exactly as it does today for a file that cannot be used.

**Alternatives considered**:
- *A lock directory instead of a lock file*: rejected. The file lock of
  `golang.org/x/sys` is enough and does not need the extra file system
  operations of a directory.
- *Lock the tracking file itself*: rejected. The rename replaces the file, so
  the lock would be held on a file that is no longer the tracking file.
- *Write the whole file without merging*: rejected. That is the lost update the
  defect is about.

## R-016 — A file system that cannot lock

**Decision**: When the lock cannot be taken — the file system does not support
the lock, or the lock file cannot be created — the tool warns that the file
cannot be locked and that concurrent invocations may lose entries, and it
continues without the lock. The command is recorded anyway, and the tracking
file stays readable and undamaged.

**Rationale**: FR-028 requires exactly this. The guarantee that concurrent
invocations never lose an entry then holds only on the file systems that
support the lock, which the specification accepts, and the run is not blocked
by a file system limitation.

**Alternatives considered**:
- *Fail the run when the lock cannot be taken*: rejected. The run would be
  blocked by a limitation of the file system that has nothing to do with the
  command.

## R-017 — The format of the tracking file stays the same

**Decision**: The tracking file keeps its JSON format: an object whose keys are
the command names and whose values are `{"pid": …, "startTime": …}`. A file
written by an older version of the tool — whose values are a bare number — is
still read, and such an entry is treated as an entry whose identity cannot be
verified.

**Rationale**: The tracking file is shared state between the invocations of the
tool, and the file of a running installation must stay readable by the version
that wrote it. FR-006 requires every entry the tool writes to carry the
information that identifies the process, which the current format already does;
the fix is about how the entry is used, not about how it is stored.

**Alternatives considered**:
- *Add a field to the entry that marks it as verifiable*: rejected. The absence
  of the start time already marks it.

## R-018 — The identity states and what happens to each of them

**Decision**: The identity check keeps its four states, and the policy for each
of them becomes:

| State | Meaning | What the stop path does |
|---|---|---|
| tracked | The process is still the one that was launched | The process is signaled and the entry is removed |
| gone | The process is not running anymore | The entry is removed, nothing is signaled |
| reused | The PID belongs to an unrelated process | The entry is removed, nothing is signaled, the operator is warned |
| unverifiable | The process exists, but the identity cannot be confirmed | Nothing is signaled, the operator is warned, and the entry **stays** in the tracking file |

The change that matters is the last one. Today an entry without a start time
passes the check whenever the PID is merely alive, so a PID that was taken over
by an unrelated process is signaled. From now on such an entry is
unverifiable: the tool refuses to signal it, warns, and reports the command as
not stopped. The entry stays in the tracking file, because the process may
still be the one that was launched, and the user can stop it on purpose with
the override of R-020.

**Rationale**: FR-005 and the documented policy of the tool ("never signal what
cannot be verified") demand it. Keeping the entry is what makes the override
useful; removing it would make an old entry impossible to stop at all.

**Alternatives considered**:
- *Remove the entry, as the code does today*: rejected. The process may still
  be running, and the operator would lose the only handle to it.
- *Keep signaling it, as the code does today*: rejected. That is the defect.

## R-019 — The process is pinned before it is signaled

**Decision**: The stop path opens a handle that pins the process instance
before it signals it, and the identity is checked through that handle:

- On Linux, a `pidfd` (`pidfd_open`) is opened for the tracked PID and the
  signal is sent through it (`pidfd_send_signal`). A `pidfd` refers to one
  process instance, so a PID that is recycled after the handle was opened can
  never receive the signal.
- On Windows, a process handle (`OpenProcess`) is opened and the process is
  terminated through it. A handle refers to one process object, so it has the
  same property.
- On the remaining platforms, the start time is compared again immediately
  before the signal, which is the strongest check that is available there, and
  the residual risk is documented.

**Rationale**: FR-003 requires the identity to be confirmed at the moment of
signaling, and FR-004 requires the platform mechanism that addresses a process
without the risk of a recycled identifier where one exists. A `pidfd` is
exactly that mechanism on Linux, and a process handle is exactly that mechanism
on Windows. `golang.org/x/sys` provides all of it and is already a dependency.

The order is: open the handle, read the start time of the process the handle
points to, compare it with the recorded one, and only then signal. Because the
handle pins the instance, a process that exits between the check and the signal
cannot make the signal reach a different process.

**Alternatives considered**:
- *Only compare the start time again before the signal*: rejected. That is the
  current check, and the window between the comparison and the signal is
  exactly the defect (BUG-7).
- *Use `pidfd` only on Linux and do nothing on the other platforms*: rejected.
  Windows has the same guarantee through a process handle, and the other
  platforms get the strongest check that is available plus a documented risk.

## R-020 — The override that stops an unverifiable process

**Decision**: The override is available in two places:

- On the command line: `stop -name <command> --force-unverified`. It applies to
  the one named command; `stop-all` has no such option.
- In the public package: the new method `api.Runner.StopUnverified(ctx, name)`.

Before the process is signaled, the tool writes a loud warning that names the
command and states that the identity could not be verified. The process is
signaled anyway.

**Rationale**: FR-027 asks for an explicit option, for a single named command,
for a loud warning before the signal, and for it on the command line and in the
public package. The method `api.Runner.Stop(ctx, name)` keeps its signature:
the project is at `v1.2.3`, and the constitution reserves a MAJOR version bump
for a change of an exported signature, so the override is added as a new
method instead of as a parameter.

**Alternatives considered**:
- *Add a parameter to `api.Runner.Stop`*: rejected. It changes an exported
  signature of a released library.
- *Add the option to `stop-all` as well*: rejected. The specification fixes the
  override to a single named command; a blanket override would be a much larger
  footgun.

## R-021 — The signal reaches the children as well

**Decision**: The stop path keeps signaling the process **group** of the
tracked process, so that the children are stopped as well, and it signals the
tracked process itself through the pinned handle of R-019.

**Rationale**: The group of a tracked process is identified by the PID of its
leader, and the launcher makes the child the leader of a new group. The
identity of the leader is confirmed through the pinned handle at that moment,
so the group that is signaled belongs to the tracked process. Signaling only the
leader would leave the children running, which is the behavior the tool has
today and the one the README documents.

**Alternatives considered**:
- *Signal only the pinned process*: rejected. The children would survive.
- *Enumerate the children and pin each of them*: rejected. The complexity is
  not justified: the children are stopped with the group, and the tracked
  process itself is protected by the handle.

## R-022 — An interrupted run reports what was not started

**Decision**: When the context of a run is canceled:

- the command that waits for a dependency is no longer dropped silently: the
  launcher records that it was skipped because the run was interrupted, writes
  a structured log entry for it, and does not start it;
- no command is started after the interruption, including the detached ones: the
  context is checked before the process is started;
- `LaunchAll` returns an error that wraps `context.Canceled` and names every
  command that was not started;
- the CLI prints that error on standard error and exits with a non-zero status.

The text of the error names the commands:

```text
run interrupted: 2 commands were not started: api, worker
```

**Rationale**: FR-018 requires every command that was not launched to be
reported, on standard error and in the structured log, and FR-020 requires a
non-zero exit status that is distinguishable from success. Today the run ends
with the message "all commands started, shutting down" and the status 0, which
tells the operator that everything started when it did not. The error wraps
`context.Canceled`, so the existing test
(`TestLauncher_LaunchAll_ContextCancelled`) keeps working and a caller can
recognize the condition with `errors.Is`.

**Alternatives considered**:
- *Only log the skipped commands*: rejected. The exit status would still say
  that the run succeeded.
- *Exit with a dedicated status, for example 130*: rejected. The constitution
  does not ask for it, and the specification only asks for a non-zero status
  that differs from success. The status 1 is what every other failure of the
  tool uses.

## R-023 — The dependency that failed keeps its own report

**Decision**: A command that is skipped because a dependency failed keeps its
current behavior: it is marked as failed, a warning names it, and its own
dependents are skipped as well. Only the skip caused by the interruption is
reported as an interruption.

**Rationale**: The two cases have different meanings for the operator: a failed
dependency is a property of the configuration, an interruption is a property of
the session. The specification asks only for the interruption to be reported.

**Alternatives considered**: none.

## R-024 — The tracker and the delivery form

**Decision**: The bug tracker `.agents/to-do/BUGS.md` marks BUG-4 … BUG-10 as
resolved and ticks the five checkboxes of the regression-test list that belong
to them. Every other entry stays exactly as it is: BUG-1, BUG-2, BUG-3, the
recommendations R1–R21 and the backlog F1–F30 in `.agents/to-do/FEATURES.md`.
No commit is created; the result stays in the working tree.

**Rationale**: FR-023 asks for the resolved defects to be marked and for
everything else to stay untouched, and FR-024 asks for uncommitted changes.
The recommendations and the backlog items are separate work with their own
priorities; the recommendations R18 (a Windows test runner in CI) and the
backlog item F17 are in particular **not** part of this feature.

**Alternatives considered**:
- *Delete the resolved sections from the tracker*: rejected. The tracker is a
  review record; the resolved defects stay visible with their status.

## R-025 — What is verified where

**Decision**: The verification is layered, so that every defect has an
automated check that runs somewhere:

| Defect | Check | Where it runs |
|---|---|---|
| BUG-4 | Table-driven test of the scanner: every form, the defaults, the nested defaults, the warnings, the preserved `:?` behavior | every platform |
| BUG-5 | Table-driven test of the encoded command line, plus the test against `windows.DecomposeCommandLine`, plus the end-to-end test with a real child process | the first on every platform, the other two on Windows |
| BUG-6 | Test with several store instances that write the same file at the same time, plus a test with several processes | every platform (the process test on Windows uses the Windows lock) |
| BUG-7 | Test that the identity is refused when the PID was taken over, and a test of the pinned handle on the platform that has it | Linux and Windows for the handle, every platform for the policy |
| BUG-8 | Test per identity state, including the entry without a start time | every platform |
| BUG-9 | Test of the default shell and of `shell_path` | every platform |
| BUG-10 | Test of the interruption while a dependency is waited for and while a delay is waited for, with the exit status and the report | every platform |

**Rationale**: FR-021 asks for an automated check for every defect that fails
without the fix and passes with it. The Windows-only parts of the feature
cannot be executed by the current CI, whose test job runs on Ubuntu only; the
recommendation R18 and the backlog item F17 track the restoration of a Windows
runner. The platform-independent parts of the Windows work — the encoder, the
percent-reference check — are therefore written as platform-independent code
with their own tests, so that the bulk of the new behavior is verified on every
platform and only the last step needs a Windows host.

**Alternatives considered**:
- *Add a Windows runner to the CI workflow*: rejected. That is the
  recommendation R18 and the backlog item F17, which the scope boundary of the
  specification keeps out of this feature.
- *Write the whole Windows path as Windows-only code*: rejected. The encoder
  would then have no test on the platform that the CI runs.
