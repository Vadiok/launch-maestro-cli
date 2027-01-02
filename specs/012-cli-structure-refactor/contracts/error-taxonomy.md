# Contract: Error Taxonomy and Exit Codes

Date: 2027-01-02 | Status: Phase 1 design | Frozen mapping (behavior-preserving)

Single source of truth: `internal/cli/classify.go` (`Classify(err) int`), documented once in code (FR-003, FR-004). The README exit-code table MUST match this contract exactly (FR-004).

## Categories → exit codes

| Category | Meaning | Exit code | Detection |
|---|---|---|---|
| Success | no error | 0 | `err == nil` |
| Usage | bad invocation: flag parse failure (wrapped), unknown subcommand, invalid delay/timeout/env value, missing required input | 2 | `errors.As(err, *usageError)` — never message-text sniffing |
| Operational | everything else: config load/save/validate failure, unknown command name at runtime, launch/stop failure, PID store error, dependency cycle, interruption-induced failure | 1 | fallback |

- Interruption (SIGINT/SIGTERM) is delivered through context cancellation into the run path; it resolves to 0 on clean shutdown or 1 via the operational path, exactly as today. Classification contains no signal-specific case unless current behavior has one.
- Classification is flag-library independent: parse errors from `flag` are wrapped as `usageError` at one wrap site per subcommand (FR-006); swapping the library later changes only those wrap sites.

## Sentinel catalogue (FR-005)

The `classify.go` package doc lists every **exported** sentinel error from `internal/config` and `internal/launcher` with its category. Internal sentinels — including `usageError` and `errUnknownCommand` — remain unexported in `internal/cli`. (Exact exported-sentinel list is enumerated during implementation from `internal/config` / `internal/launcher` source; the catalogue lives in code, not here, to avoid a second drifting copy.)

## README table requirement

The README documents each exit code (0/1/2) and the conditions that produce it; tests must exercise each documented code (SC-005). Any mismatch between README and `Classify` is a defect fixed in the same change.
