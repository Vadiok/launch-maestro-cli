# Quickstart: validating the fix for the null tracking file

**Feature**: `001-fix-pid-null-panic` | **Spec**: `specs/001-fix-pid-null-panic/spec.md`
**Date**: 2026-12-15

This guide validates the feature end to end with the built binary. Every
scenario is runnable as it is written. The expected outcomes refer to the
contract in `contracts/cli-commands.md` and `contracts/pid-file-format.md`.

## Prerequisites

- Go 1.27.5 or newer on the `PATH`
- A POSIX shell (`bash`), the `sleep` command, and `mktemp`

## Setup

```bash
make build
BIN=./bin/launch-maestro-cli
WORK=$(mktemp -d)

cat > "$WORK/config.yaml" <<'YAML'
commands:
  - name: "sleeper"
    cmd: "sleep"
    args: ["100"]
    detach: true
YAML
```

The tracking file of a configuration is `<config-path>.pids.json`, so this
configuration uses `$WORK/config.yaml.pids.json`.

## Scenario 1 — an unusable tracking file does not block the launch

```bash
printf 'null' > "$WORK/config.yaml.pids.json"
"$BIN" -config "$WORK/config.yaml"; echo "exit=$?"
cat "$WORK/config.yaml.pids.json"
```

Expected:

- The exit status is `0` and the command starts.
- Standard error carries a warning that names the tracking file and states
  that the previous tracking data was not usable.
- The tracking file now holds a JSON object with the entry for `sleeper`, and
  no longer holds `null`.

## Scenario 2 — reading does not modify the file

```bash
printf 'null' > "$WORK/config.yaml.pids.json"
"$BIN" status -config "$WORK/config.yaml"; echo "exit=$?"
cat "$WORK/config.yaml.pids.json"
```

Expected:

- The exit status is `0`.
- Standard output holds `no running processes`.
- Standard error carries the warning that names the file.
- The tracking file still holds `null`: it is repaired on the next write, not
  on the next read.

## Scenario 3 — an entry with a `null` value is dropped

```bash
printf '{"api": null}' > "$WORK/config.yaml.pids.json"
"$BIN" status -config "$WORK/config.yaml"; echo "exit=$?"
```

Expected:

- The exit status is `0`.
- Standard output holds `no running processes`: the entry without a process
  identity is dropped.
- Standard error carries the warning that names the file.

## Scenario 4 — a broken tracking file is still refused

```bash
printf 'not json' > "$WORK/config.yaml.pids.json"
"$BIN" -config "$WORK/config.yaml"; echo "exit=$?"
cat "$WORK/config.yaml.pids.json"
```

Expected:

- The exit status is `1`.
- The error names the file and the reason, and the launch is refused.
- The tracking file still holds `not json`: it is left untouched, so that the
  processes it tracks are not orphaned.

## Scenario 5 — stopping an untracked command warns and succeeds

```bash
rm -f "$WORK/config.yaml.pids.json"
"$BIN" stop -config "$WORK/config.yaml" -name "sleeper"; echo "exit=$?"
```

Expected:

- The exit status is `0`.
- Standard error carries a warning that the command is not tracked.
- Standard output holds no `command "sleeper" stopped` line, because nothing
  was stopped.

## Scenario 6 — stopping everything with nothing tracked reports it

```bash
rm -f "$WORK/config.yaml.pids.json"
"$BIN" stop-all -config "$WORK/config.yaml"; echo "exit=$?"
```

Expected:

- The exit status is `0`.
- Standard error carries the report that there is nothing to stop.
- Standard output holds no `all commands stopped` line.

## Cleanup

The sleeper of scenario 1 keeps running until it is stopped:

```bash
"$BIN" stop-all -config "$WORK/config.yaml"
rm -rf "$WORK"
```

## Automated checks

```bash
make fmt && make vet && make test && make lint
```

The targeted regression tests of the feature:

```bash
go test -race -run 'TestPIDStore' ./internal/launcher/
go test -race -run 'TestLauncher_LaunchAll_NullPIDStore' ./internal/launcher/
go test -race -run 'TestStop' ./cmd/launch-maestro-cli/
```

The coverage floors of the constitution are `config` at least 90%, `launcher`
at least 80%, `logger` at least 70%, and the project overall at least 80%:

```bash
make coverage
```
