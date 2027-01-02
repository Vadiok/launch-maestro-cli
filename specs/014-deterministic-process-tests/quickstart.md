# Quickstart: Validating REF-13 (deterministic, hermetic process tests)

Run from the repository root on Linux. Every command must exit 0.

## Prerequisites

- Go toolchain matching `go.mod` (1.27.5), `golangci-lint` v2.15.x.
- No other instances of the test helper patterns running (not required — that is the
  point of hermeticity, but a shared CI runner is a great environment to prove it).

## 1. Full gate loop

```sh
make fmt vet test lint
```

Expected: all pass; `golangci-lint` clean including test files (`run.tests: true`).

## 2. Race + coverage floors

```sh
go test -race -cover ./...
```

Expected: green; coverage floors hold (config ≥90%, launcher ≥80%, overall ≥80%).

## 3. Hermeticity scan (SC-002)

```sh
# No pattern-based process matching in tests:
! grep -rn 'pkill\|pgrep' --include='*_test.go' internal/ cmd/
# No fixed sleeps used for synchronization:
! grep -rn 'time.Sleep' --include='*_test.go' internal/ cmd/ | grep -v '_ = time.Sleep' # review any hits
```

Expected: the pattern-kill search returns nothing; any remaining `time.Sleep` hits
are poll-loop intervals with an observable exit condition, not startup sync
(review each hit).

## 4. Helper deduplication (SC-003)

```sh
golangci-lint run --disable-all --enable dupl --timeout 5m ./internal/...
```

Expected: no duplicated helper bodies reported in test code.

## 5. Determinism bar (SC-001)

```sh
go test -race -count=10 -run 'Signal|Term|Interrupt|Group|Lock' ./internal/launcher/ ./internal/cli/ ./cmd/launch-maestro-cli/
```

Expected: 10 consecutive repetitions, zero flaky outcomes; paste the summary into
the PR (developer/agent verification; CI keeps a single race run).

## 6. Seam-driven failure paths (SC-005)

```sh
go test -race -run 'TerminationMatrix|LockAcquisition|Escalation' ./internal/launcher/
```

Expected: escalation and lock-failure rows pass using injected seams only — no
timing tricks, no real stubborn processes.

## 7. Cross-platform compile (SC-004)

```sh
make cross-build   # or: go build ./... for GOOS in linux/darwin/windows × amd64/arm64
```

Expected: builds succeed; platform-skip convention visible in
`.agents/testing-standards.md` (FR-007/FR-008).

## 8. Documentation check

`.agents/testing-standards.md` documents: ready-file synchronization, PID-scoped
assertions, the two seams (see [contracts/launcher-seams.md](contracts/launcher-seams.md)),
and the platform-skip convention.
