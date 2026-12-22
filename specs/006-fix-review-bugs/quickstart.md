# Quickstart: validating the fix for the remaining review bugs

**Feature**: `006-fix-review-bugs` | **Spec**: `specs/006-fix-review-bugs/spec.md`
**Date**: 2026-12-18

This guide validates the seven defects of the feature end to end. The behavior
that is expected is described in the contracts; this guide only says how to
observe it.

## Prerequisites

- Go 1.27.5 (`go version`), the version declared in `go.mod`
- A checkout of the repository
- For the Windows scenarios: a Windows host. The CI of the project runs its
  tests on Ubuntu only — the recommendation R18 and the backlog item F17 track
  the restoration of a Windows runner

## The build and the checks

```bash
make build
make fmt && make vet && make test && make lint
make cross-build
```

All of them must pass. The test target runs the suite with the race detector,
which the constitution requires for every changed behavior.

The automated checks of the seven defects, and where they run:

| Defect | Check | Runs on |
|---|---|---|
| BUG-4 — the default form | `go test -race -run 'TestResolveEnvVars' ./internal/config/` | every platform |
| BUG-5 — the quoting on Windows | `go test -race -run 'TestShell' ./internal/config/` | every platform |
| BUG-6 — the file lock | `go test -race -run 'TestPIDStore' ./internal/launcher/` | every platform |
| BUG-7 — the identity before the signal | `go test -race -run 'TestPIDStore_Stop|TestProcessHandle' ./internal/launcher/` | Linux and Windows for the handle |
| BUG-8 — the unverifiable entry | `go test -race -run 'TestPIDStore_Stop' ./internal/launcher/` | every platform |
| BUG-9 — the shell of the shell mode | `go test -race -run 'TestFullCommand' ./internal/config/` | every platform |
| BUG-10 — the interrupted run | `go test -race -run 'TestLauncher_LaunchAll' ./internal/launcher/` | every platform |

Each of these tests fails without the fix and passes with it.

## BUG-4 — the default form of an environment reference

```bash
cd "$(mktemp -d)"
cat > config.yaml <<'YAML'
commands:
  - name: "app"
    cmd: "echo"
    args: ["--port", "${APP_PORT:-8080}", "--host", "${APP_HOST:-${HOST:-localhost}}"]
    env:
      HOST: "example.com"
    detach: false
YAML
launch-maestro-cli validate -config config.yaml
```

Expected: the configuration is valid, and **no** warning about `APP_PORT` or
`APP_HOST` is printed — the defaults were used, so there is nothing missing.

Now the case that the defect is about:

```bash
cat > config.yaml <<'YAML'
commands:
  - name: "app"
    cmd: "echo"
    args: ["${MISSING:-fallback}"]
    detach: false
YAML
launch-maestro-cli validate -config config.yaml
```

Expected: the configuration is valid, and there is **no** warning about a
variable named `MISSING:-fallback`. Before the fix, the tool printed
`warning: command "app": environment variable "MISSING:-fallback" is not set`.

An unsupported form is reported by its form, not by a variable name:

```bash
cat > config.yaml <<'YAML'
commands:
  - name: "app"
    cmd: "echo"
    args: ["${MISSING:=fallback}"]
    detach: false
YAML
launch-maestro-cli validate -config config.yaml
```

Expected: the configuration is still valid, and the warning names the form:

```text
warning: command "app": unsupported environment reference form "${MISSING:=fallback}" is not supported
```

The required form keeps failing the configuration:

```bash
cat > config.yaml <<'YAML'
commands:
  - name: "app"
    cmd: "echo"
    args: ["${APP_TOKEN:?the token is required}"]
    detach: false
YAML
launch-maestro-cli validate -config config.yaml; echo "status: $?"
```

Expected: the configuration is refused, the message carries the text of the
requirement, and the status is 1.

The details are in `contracts/environment-expansion.md`.

## BUG-9 — the shell of the shell mode

```bash
cat > config.yaml <<'YAML'
commands:
  - name: "default-shell"
    cmd: "echo"
    args: ["hello"]
    shell: true
    detach: false
YAML
launch-maestro-cli -config config.yaml 2>&1 | grep -o '"msg":"[^"]*"' | head -3
```

Expected: the log names the full command, and it starts with `/bin/sh -c` —
not with the login shell of the user. To see the difference, run the same
command with a login shell that is not POSIX:

```bash
SHELL=/usr/bin/fish launch-maestro-cli -config config.yaml 2>&1 | grep -o '/[^"]*sh -c'
```

Expected: the same `/bin/sh -c`. Before the fix, the tool used `$SHELL` and
the two runs behaved differently.

A command that names its shell uses it, and the command next to it does not:

```bash
cat > config.yaml <<'YAML'
commands:
  - name: "with-bash"
    cmd: "echo"
    args: ["one"]
    shell: true
    shell_path: "/bin/bash"
    detach: false
  - name: "with-the-default"
    cmd: "echo"
    args: ["two"]
    shell: true
    detach: false
YAML
launch-maestro-cli -config config.yaml 2>&1 | grep -o '"full_cmd":"[^"]*"'
```

Expected: one command starts with `/bin/bash -c`, the other with `/bin/sh -c`.

A `shell_path` without `shell: true` produces the warning that a setting
without an effect produces:

```bash
cat > config.yaml <<'YAML'
commands:
  - name: "app"
    cmd: "echo"
    shell_path: "/bin/bash"
    detach: false
YAML
launch-maestro-cli validate -config config.yaml
```

Expected: `warning: command "app": shell_path has no effect unless shell is true`.

The details are in `contracts/shell-mode.md`.

## BUG-5 — the arguments on Windows

Run this section on a Windows host.

```powershell
cat > config.yaml <<'YAML'
commands:
  - name: "app"
    cmd: "cmd"
    args: ["/c", "echo", "it's a \"test\" & more", "100%", "%HOME%"]
    shell: true
    detach: false
YAML
launch-maestro-cli -config config.yaml
```

Expected: the argument `it's a "test" & more` arrives as one argument, with
its quote and its `&` unchanged, and no second command runs. The argument
`%HOME%` is expanded by `cmd.exe`, and the tool warns before the command
starts:

```text
warning: command "app": argument 3 contains the percent reference "%HOME%", which cmd.exe expands
```

The automated check of this defect decodes the encoded command line with the
real `CommandLineToArgvW` and starts a real child process through `cmd.exe`:

```powershell
go test -race -run 'TestShell' ./internal/config/
```

Expected: the test compares the arguments the child receives with the
configured ones, byte for byte.

The details are in `contracts/shell-mode.md`.

## BUG-6 — the tracking file under concurrent writers

```bash
cd "$(mktemp -d)"
cat > config.yaml <<'YAML'
commands:
  - name: "a"
    cmd: "sleep"
    args: ["30"]
  - name: "b"
    cmd: "sleep"
    args: ["30"]
  - name: "c"
    cmd: "sleep"
    args: ["30"]
YAML
for i in 1 2 3 4 5 6 7 8 9 10; do
  launch-maestro-cli -config config.yaml &
done
wait
cat config.yaml.pids.json | python3 -c 'import json,sys; print(len(json.load(sys.stdin)))'
```

Expected: the number is 10 — every invocation recorded its own command, and
none of them was lost. Before the fix, the invocations overwrote each other
and only a few entries survived.

The file stays readable while it is written, because it is replaced by a
rename and never written in place:

```bash
while launch-maestro-cli -config config.yaml >/dev/null 2>&1; do
  python3 -c 'import json; json.load(open("config.yaml.pids.json"))' || echo "BROKEN"
done
```

Expected: no `BROKEN` line.

The details are in `contracts/tracking-file.md`.

## BUG-7 and BUG-8 — the identity before the signal

A tracked entry whose identifier was taken over by an unrelated process must
never be signaled.

```bash
cd "$(mktemp -d)"
cat > config.yaml <<'YAML'
commands:
  - name: "app"
    cmd: "sleep"
    args: ["30"]
YAML
launch-maestro-cli -config config.yaml
sleep 1
PID=$(python3 -c 'import json; print(json.load(open("config.yaml.pids.json"))["app"]["pid"])')
kill -9 "$PID"                       # the tracked process ends, its identifier is free
sleep 1
# an unrelated process takes over the identifier
setsid sleep 300 &
NEW_PID=$!
# write the identifier of the unrelated process into the tracking file
python3 - "$NEW_PID" <<'PY'
import json, sys
path = "config.yaml.pids.json"
with open(path) as fh:
    store = json.load(fh)
store["app"]["pid"] = int(sys.argv[1])
with open(path, "w") as fh:
    json.dump(store, fh)
PY
launch-maestro-cli stop -config config.yaml -name "app"; echo "status: $?"
ps -p "$NEW_PID" >/dev/null && echo "STILL RUNNING (correct)" || echo "KILLED (wrong)"
```

Expected: the tool warns that the identifier was reused and leaves the process
alone, the status is 0, and the unrelated process is still running.

An entry that carries no start time — an entry written by an older version of
the tool — cannot be verified:

```bash
cd "$(mktemp -d)"
cat > config.yaml <<'YAML'
commands:
  - name: "app"
    cmd: "sleep"
    args: ["30"]
YAML
launch-maestro-cli -config config.yaml
sleep 1
PID=$(python3 -c 'import json; print(json.load(open("config.yaml.pids.json"))["app"]["pid"])')
kill -9 "$PID"; sleep 1
setsid sleep 300 &
NEW_PID=$!
python3 - "$NEW_PID" <<'PY'
import json, sys
path = "config.yaml.pids.json"
with open(path) as fh:
    store = json.load(fh)
store["app"] = int(sys.argv[1])       # the old format: a bare identifier
with open(path, "w") as fh:
    json.dump(store, fh)
PY
launch-maestro-cli stop -config config.yaml -name "app"; echo "status: $?"
ps -p "$NEW_PID" >/dev/null && echo "STILL RUNNING (correct)" || echo "KILLED (wrong)"
```

Expected: the tool warns that it cannot verify the identity, leaves the
process alone, and reports the command as not stopped.

The override stops it on purpose:

```bash
launch-maestro-cli stop -config config.yaml -name "app" --force-unverified; echo "status: $?"
sleep 1
ps -p "$NEW_PID" >/dev/null && echo "STILL RUNNING (wrong)" || echo "STOPPED (correct)"
```

Expected: the loud warning appears first, the process is stopped, and the
status is 0.

The details are in `contracts/process-stopping.md`.

## BUG-10 — an interrupted run

```bash
cd "$(mktemp -d)"
cat > config.yaml <<'YAML'
commands:
  - name: "first"
    cmd: "sleep"
    args: ["30"]
  - name: "second"
    cmd: "sleep"
    args: ["30"]
    depends_on: ["first"]
YAML
launch-maestro-cli -config config.yaml &
PID=$!
sleep 1
kill -INT "$PID"
wait "$PID"; echo "status: $?"
```

Expected: the status is 1 — not 0 — and the error on standard error names the
command that was not started:

```text
Error: error running commands: run interrupted: 1 command was not started: second
```

The structured log holds one entry per skipped command:

```bash
launch-maestro-cli -config config.yaml 2>run.log &
PID=$!
sleep 1
kill -INT "$PID"
wait "$PID"
grep -c 'command skipped' run.log
```

Expected: the count is the number of the commands that were not started.

A run that ends normally is not affected:

```bash
cat > config.yaml <<'YAML'
commands:
  - name: "quick"
    cmd: "echo"
    args: ["done"]
    detach: false
YAML
launch-maestro-cli -config config.yaml; echo "status: $?"
```

Expected: the status is 0 and the success message is printed.

The details are in `contracts/interrupted-runs.md`.

## The documentation and the tracker

```bash
grep -n 'shell_path' README.md
grep -n 'force-unverified' README.md
grep -n 'StopUnverified' .agents/api-package.md
grep -n 'Status:.*fixed' .agents/to-do/BUGS.md
```

Expected: the README describes the environment forms, the shell selection, the
quoting rules of every platform, the identity policy of the stop path and the
exit status of an interrupted run; the agent guide of the API lists the new
method; and the tracker marks BUG-4 … BUG-10 as resolved while every other
entry is unchanged.

## The delivery form

```bash
git status --short
git log --oneline -1
```

Expected: the modified files are in the working tree and no commit was
created — the feature is delivered uncommitted, so that it can be reviewed
before it is committed.
