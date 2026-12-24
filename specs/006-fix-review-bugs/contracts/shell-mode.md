# Contract: shell mode

**Feature**: `006-fix-review-bugs` | **Spec**: `specs/006-fix-review-bugs/spec.md`
**Date**: 2026-12-18

This contract covers the shell that runs a command in shell mode, how the
arguments reach the command on every platform, and the limitations that remain.

## The shell

| Platform | The shell that is used | The flags |
|---|---|---|
| Linux, macOS, the other Unix-like systems | `/bin/sh` | `-c` |
| Windows | `cmd.exe` | `/S /C` |

The environment variable `SHELL` is **not** used. The shell of the login
environment of the user may be `fish`, `nushell` or `csh`, whose `-c` and
quoting rules differ from POSIX, so a configuration would behave differently on
two machines.

The command line of the user can name the shell per command:

```yaml
commands:
  - name: "with-bash"
    cmd: "./my-app"
    shell: true
    shell_path: "/bin/bash"

  - name: "with-the-default"
    cmd: "./my-app"
    shell: true
```

| Situation | Result |
|---|---|
| `shell: false` (the default) | The command is started directly; `shell_path` has no effect and produces a warning |
| `shell: true` and no `shell_path` | The documented default of the platform is used |
| `shell: true` and a `shell_path` | The named shell is used |

Two commands of one configuration may name different shells; the choice is made
per command.

## The raw command and the arguments

The `cmd` field is passed to the shell as a **raw command string**. It is never
quoted, so the operators of a shell keep working:

```yaml
  - name: "pipeline"
    cmd: "echo hello | tr a-z A-Z"
    shell: true
```

The `args` are appended to the raw command string, and each of them must reach
the command exactly as it was configured.

## The arguments on Unix-like systems

Each argument is wrapped in single quotes, and a single quote inside the
argument is written as `'\''`. A single-quoted string suppresses every
expansion and every metacharacter, so the argument reaches the command byte for
byte.

```text
argument:  it's a "test" & more
encoded:   'it'\''s a "test" & more'
```

## The arguments on Windows

The argument is read by two parsers: the program reads the command line with
the rules of `CommandLineToArgvW`, and `cmd.exe` reads it first, to find the
command and to look for the metacharacters that would start a second command.
The two parsers disagree about the backslash, so the encoding serves both:

1. The argument is encoded with the rules of the C runtime: an argument that
   carries a space, a tab or a `"` is wrapped in double quotes, a literal `"`
   inside it becomes `\"`, and the backslashes in front of a `"` are doubled.
   This is the encoding that makes the program receive the argument byte for
   byte. An argument that carries no space, tab or `"` is passed unchanged: an
   unquoted `"` would be stripped by the C runtime parser and would move the
   quoted regions that `cmd.exe` counts.
2. Every character that `cmd.exe` treats as a metacharacter (`&`, `|`, `<`,
   `>`, `^` and the newline) and that lies outside a quoted region of the
   command line is escaped with `^`, the escape character of `cmd.exe`. The
   regions are counted the way `cmd.exe` counts them: every `"` toggles a
   region, and a backslash is not an escape for `cmd.exe`.
3. The payload that is handed to `cmd.exe` is the command line wrapped in one
   pair of double quotes, and `cmd.exe` is started with `/S /C`. The `/S`
   switch makes `cmd.exe` strip that one pair and process the rest as it is,
   which is what allows the raw command to be a quoted path such as
   `"C:\Program Files\app.exe"`.

The result for the argument `a " b & c` is:

```text
encoded:  "a \" b ^& c"
```

The `&` is escaped because it lies outside a quoted region of the command line
(the embedded `"` closes the region that the wrapping quote opened), and
`cmd.exe` removes the caret before it hands the line to the program. A `&` that
lies inside a quoted region needs no caret: the argument `it's a "test" & more`
becomes `"it's a \"test\" & more"`.

## The exception: the percent references

`cmd.exe` expands a percent reference to a variable that is set, and no
quoting prevents it. This is the one documented exception to the guarantee that
the arguments arrive unchanged.

| Argument contains | Result |
|---|---|
| `%VAR%` and `VAR` is set in the environment of the command | `cmd.exe` expands it; the tool warns before the command starts and names the argument |
| `%VAR%` and `VAR` is set to an empty value | `cmd.exe` expands it to the empty string; the tool warns as well |
| `%VAR%` and `VAR` is not set | The argument reaches the command unchanged; no warning |
| `!VAR!` | The argument reaches the command unchanged; the delayed expansion of `cmd.exe` is off by default; no warning |

The warning is written before the command starts. It names the command, the
position of the argument and the reference itself — never the text of the
argument, because an argument may carry a value of the `env` map:

```text
command "app": argument 1 contains the percent reference "%HOME%", which cmd.exe expands
```

The environment of the command is the `env` map of the command first and the
environment of the process second — the same environment the command is started
with.

## The limitations that remain

- The byte-for-byte guarantee of the arguments is scoped to `cmd.exe`. A
  `shell_path` that names another shell on Windows replaces it, and the
  arguments then follow the quoting rules of that shell.
- The percent reference above is the documented exception on Windows.
- The command line of the child is built from the raw command string, so the
  words of the raw command are arguments of the program as well. This is the
  behavior of every shell, and it does not change.
- The guarantee is verified on Windows by a test that runs a real child
  process through `cmd.exe` and compares the arguments it receives with the
  configured ones. The test is the arbiter: if it shows that the guarantee does
  not hold, the encoding is wrong and has to be corrected before the feature is
  complete; only the limitations that the test confirms are listed here. The
  CI of the project runs its tests on Ubuntu only; the recommendation R18 and
  the backlog item F17 track the restoration of a Windows runner.

## What the change does not do

- It does not change the way the raw command string is treated: it stays raw,
  and the operators of a shell keep working.
- It does not change the flags of the CLI, and it does not add a setting for
  the shell of a whole run: the shell is chosen per command.
- It does not expand `shell_path`: the value is used as it is written.
- It does not change the `list` table of the CLI: `shell_path` does not get a
  column.
- It does not change the default of `shell`: it stays `false`.
