# Quickstart: validating the fix for out-of-range duration values

**Feature**: `002-fix-seconds-overflow` | **Spec**: `specs/002-fix-seconds-overflow/spec.md`
**Date**: 2026-12-16

This guide validates the feature end to end with the built binary. Every
scenario is runnable as it is written. The expected outcomes refer to the
contract in `contracts/duration-validation.md` and `contracts/cli-commands.md`.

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

## Scenario 1 — an out-of-range delay is refused

```bash
cat > "$WORK/too-large.yaml" <<'YAML'
commands:
  - name: "sleeper"
    cmd: "sleep"
    args: ["100"]
    delay: 1e10
YAML
"$BIN" validate -config "$WORK/too-large.yaml"; echo "exit=$?"
```

Expected:

- The exit status is `1`.
- The error names the `delay` setting, the value `1e10` and the command
  `sleeper`, and it states the accepted range.
- No command is started.

## Scenario 2 — every refused value of the file is reported at once

```bash
cat > "$WORK/several.yaml" <<'YAML'
commands:
  - name: "first"
    cmd: "sleep"
    args: ["100"]
    delay: 1e10
  - name: "second"
    cmd: "sleep"
    args: ["100"]
    timeout: 1e10
YAML
"$BIN" validate -config "$WORK/several.yaml"; echo "exit=$?"
```

Expected:

- The exit status is `1`.
- The single error names both settings, both values and both commands.

## Scenario 3 — a value below one nanosecond is refused

```bash
cat > "$WORK/too-small.yaml" <<'YAML'
commands:
  - name: "sleeper"
    cmd: "sleep"
    args: ["100"]
    delay: 0.0000000005
YAML
"$BIN" validate -config "$WORK/too-small.yaml"; echo "exit=$?"
```

Expected:

- The exit status is `1`.
- The error names the `delay` setting, the value and the command.

## Scenario 4 — the health-check values are covered as well

```bash
cat > "$WORK/health.yaml" <<'YAML'
commands:
  - name: "sleeper"
    cmd: "sleep"
    args: ["100"]
    health_check:
      command: "true"
      interval: 1e10
YAML
"$BIN" validate -config "$WORK/health.yaml"; echo "exit=$?"
```

Expected:

- The exit status is `1`.
- The error names the `health_check.interval` setting, the value and the
  command.

## Scenario 5 — a refused command-line value leaves the file unchanged

```bash
cp "$WORK/config.yaml" "$WORK/before.yaml"
"$BIN" add -config "$WORK/config.yaml" -name "other" -cmd "sleep" --args "100" --delay 1e10; echo "exit=$?"
diff "$WORK/config.yaml" "$WORK/before.yaml" && echo "file unchanged"
```

Expected:

- The exit status is `1`.
- The error names the `--delay` option and the value `1e10`.
- The configuration file on disk is byte-for-byte identical: the diff prints
  `file unchanged`.

## Scenario 6 — valid values keep working

```bash
cat > "$WORK/valid.yaml" <<'YAML'
commands:
  - name: "sleeper"
    cmd: "sleep"
    args: ["100"]
    delay: 0.5
    timeout: 30
    detach: false
YAML
"$BIN" validate -config "$WORK/valid.yaml"; echo "exit=$?"
```

Expected:

- The exit status is `0`.
- The delay and the timeout are accepted exactly as before.

## Scenario 7 — stopping still works with a refused configuration

```bash
cat > "$WORK/stop.yaml" <<'YAML'
commands:
  - name: "sleeper"
    cmd: "sleep"
    args: ["100"]
    detach: true
YAML
"$BIN" -config "$WORK/stop.yaml"
cat > "$WORK/stop.yaml" <<'YAML'
commands:
  - name: "sleeper"
    cmd: "sleep"
    args: ["100"]
    detach: true
    delay: 1e10
YAML
"$BIN" stop-all -config "$WORK/stop.yaml"; echo "exit=$?"
```

Expected:

- The exit status is `0`.
- The tracked process is stopped even though the configuration is refused.
- Standard error carries a warning that names the refused value.

## Cleanup

The sleeper of scenario 7 keeps running until it is stopped:

```bash
"$BIN" stop-all -config "$WORK/stop.yaml"
rm -rf "$WORK"
```

## Automated checks

```bash
make fmt && make vet && make test && make lint
```

The targeted regression tests of the feature:

```bash
go test -race -run 'TestParseDurationSeconds|TestDurationRangeError' ./internal/config/
go test -race -run 'TestLoad_RejectsOutOfRange|TestLoad_AcceptsValidDurations' ./internal/config/
go test -race -run 'TestBuildCommand|TestAddCmd|TestStopAllCmd' ./cmd/launch-maestro-cli/
go test -race -run 'TestLoadConfig' ./api/
```

The coverage floors of the constitution are `config` at least 90%, `launcher`
at least 80%, `logger` at least 70%, and the project overall at least 80%:

```bash
make coverage
```
