# Quickstart: Validate Unify Process-Tree Termination (REF-01)

Behavior-preserving refactor: validation = the existing regression suite
passes unchanged, plus focused checks that the unification actually happened.

## Prerequisites

- Go 1.27.5 toolchain, golangci-lint v2, make
- A Unix system for protocol tests (Windows validated by cross-build; test
  execution there waits on FEA-01)

## 1. Full quality gate

```bash
make fmt && make vet && make test && make lint
```

Expected: all green. `go test -race ./...` must pass (SC-003). Launcher
coverage must stay ≥80%.

## 2. Regression suite is unmodified and green (SC-001, SC-002, FR-009)

```bash
go test -race ./internal/launcher/ -run 'TestBUG|TestStop|TestTerminate|TestInterrupt|TestProcessGroup' -v
```

Verify with `git diff --stat`: **no** `*_test.go` file for the BUG-01…BUG-05 /
BUG-24 regressions was modified to accommodate the refactor. The new
`terminate_test.go` matrix (TERM-ignoring group, leader-exits-first, identity
mismatch on both paths, grace=0, group-already-gone at escalation,
unverified-platform fallback) must pass.

## 3. Single-implementation audit (SC-001, FR-005)

```bash
grep -rn "SIGTERM\|SIGKILL\|escalate" internal/launcher/*.go | grep -v _test.go | grep -v terminate.go
grep -rn "time.NewTimer\|time.NewTicker\|time.Sleep" internal/launcher/*.go | grep -v _test.go | grep -v terminate.go
```

Expected: grace/escalation logic appears only in `terminate.go`; `launcher.go`
and `pidstore.go` contain only calls to the shared entry point. Platform
files (`sysproc_*.go`) contain no sleeps, timers or retry loops (FR-003/004).

## 4. Cross-platform compilation (SC-003, constitution VI)

```bash
make cross-build   # or: GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./... (and darwin)
```

Expected: linux, darwin, windows × amd64/arm64 all compile.

## 5. End-to-end behavior spot checks (SC-004)

Using a config with a TERM-ignoring child and a short grace:

```bash
go build -o /tmp/lm ./cmd/launch-maestro-cli
/tmp/lm -c path/to/grace-config.yaml        # timeout path: one SIGTERM, one SIGKILL, then exit
/tmp/lm -c path/to/config.yaml              # launch, then in another shell:
/tmp/lm -c path/to/config.yaml stop <name>  # stop path: same messages/timings as before the refactor
```

Expected: exit codes, log messages and residual-window timing match the
pre-refactor binary; the README residual-window table stays accurate (FR-007).

## 6. Windows double-kill audit (FR-006 follow-through)

Inspect `sysproc_windows.go` kill path: confirm the unified layer issues
exactly one forced kill and the taskkill/watchdog path contains no redundant
second kill. Unix already shows a single verified SIGKILL (see research.md,
Finding 3).
