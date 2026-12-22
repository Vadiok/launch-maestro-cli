# Contract: environment expansion

**Feature**: `006-fix-review-bugs` | **Spec**: `specs/006-fix-review-bugs/spec.md`
**Date**: 2026-12-18

This contract covers the forms of the environment references that the tool
recognizes, the result of each of them, and the diagnostics that the user sees.
The configuration schema, the flags and the rest of the public `api` package are
unchanged by this contract.

## The places where a reference is expanded

| Place | Expanded |
|---|---|
| `cmd` | yes |
| `args` (every entry) | yes |
| `cwd` | yes, when it is not empty |
| the values of the `env` map | yes |
| `name`, `delay`, `timeout`, `depends_on`, `health_check`, `detach`, `shell`, `shell_path` | no |

The values of the `env` map are expanded first, so that the other places are
resolved against the resolved map. The map takes precedence over the
environment of the process.

## The forms

| Form | Result |
|---|---|
| `$VAR` | The value of `VAR` |
| `${VAR}` | The value of `VAR` |
| `${VAR:-default}` | The value of `VAR` when it is set and not empty, otherwise `default` |
| `${VAR:?message}` | The value of `VAR`; the configuration fails when `VAR` is unset or empty |
| `$$` | A literal dollar sign |
| `$` followed by a character that cannot start a name | A literal dollar sign |
| every other form | An empty string, plus a warning that names the form |

A name is the longest run of `[A-Za-z_][A-Za-z0-9_]*`. A reference whose name
is empty, or that carries an operator the tool does not know (`:=`, `:+`, and
the forms without a colon), is an unsupported form.

## The default

- The default is used when the variable is **unset** and when it is set to an
  **empty** value.
- The value of the variable is used when it is set to a non-empty value.
- A default may contain further references. They are resolved against the
  environment of the command, with the same rules.
- The default is evaluated **only when it is used**. When the variable has a
  non-empty value, the text of the default is never looked at: no reference
  inside it is resolved and no warning is produced for it.

```yaml
commands:
  - name: "app"
    cmd: "./my-app"
    args:
      - "--port", "${APP_PORT:-8080}"      # 8080 when APP_PORT is unset or empty
      - "--host", "${APP_HOST:-${HOST:-localhost}}"   # nested default
      - "--token", "${APP_TOKEN:?the token is required}"
    env:
      HOST: "example.com"
```

## The diagnostics

| Situation | Diagnostic | Effect on the run |
|---|---|---|
| A reference without a default names a variable that is not set | A warning: `command "app": environment variable "APP_HOST" is not set` | The reference expands to an empty string; the run continues |
| A reference with a default names a variable that is not set | No warning | The default is used |
| An unsupported form | A warning: `command "app": unsupported environment reference form "${VAR:=x}" is not supported` | The reference expands to an empty string; the configuration loads and the run continues |
| `${VAR:?message}` names a variable that is unset or empty | An error: `invalid config: command "app": argument 0: required environment variable is not set: the token is required` | The configuration is refused; no command is started |
| The values of the `env` map refer to each other in a cycle | An error: `invalid config: command "app": environment variables refer to each other in a cycle: "A"` | The configuration is refused; no command is started |

The warnings are collected in the warnings of the configuration. The `run` path
prints them through the logger on standard error, and the `validate` path prints
them on standard output as `warning: …`.

When the message of the required form is empty, the name of the variable is
used as the message.

## What the change does not do

- It does not change the places that are expanded: `shell_path` is used as it
  is written, like the other fields that are not expanded.
- It does not change the precedence of the `env` map over the environment of
  the process, and it does not change the cycle detection of the map.
- It does not change the behavior of the required form: a variable that is set
  but empty still fails the configuration.
- It does not write anything back into the environment of the child: the
  `:=` form is an unsupported form, not an assignment.
- It does not make an unsupported form fail the configuration: the run
  continues with an empty string in its place.
