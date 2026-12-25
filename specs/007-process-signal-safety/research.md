# Research: Process-signal and launcher-runtime safety

**Feature**: `007-process-signal-safety`
**Branch**: `007-process-signal-safety`
**Date**: 2026-12-25

This document consolidates technical decisions for tracks A (pidstore safety) and B (launcher runtime safety). All six defects were confirmed as real against the code on `main`.

---

## Decision 1: Process instance pinning per platform

**Decision**: Use `golang.org/x/sys` process handles to pin a signal to one process instance on platforms that support it (Windows via `OpenProcess` + `DuplicateHandle`, Linux/macOS via start-time comparison with a fallback handle when available). On platforms where pinning is not available, fall back to PID + start-time comparison as the strongest available check.

**Rationale**: The spec (FR-001, FR-002) requires that a signal addressed by a bare process identifier must not reach an unrelated process that has reused the PID. A platform-level handle binds the signal to one instance, eliminating the residual window where start-time comparison alone could miss a reuse between check and signal. `golang.org/x/sys` is already an approved dependency and provides the necessary syscall access.

**Alternatives considered**:
- **PID-only signaling (current, rejected)**: Vulnerable to PID reuse — the defect being fixed. Rejected because it does not satisfy FR-001/FR-002.
- **PID + start-time comparison only (accepted as fallback)**: Strong check but has a residual window between the comparison and the signal. Used where platform pinning is unavailable; residual window documented per platform per FR-007.
- **Process file descriptors on Linux (`pidfd_open`)**: Evaluated but not adopted — `golang.org/x/sys` does not expose `pidfd_open` directly and it is Linux-only, adding platform divergence without benefit over start-time comparison + handle where available.

---

## Decision 2: Process group vs process tree for escalation

**Decision**: On Unix, signal the process group (already the behavior in `terminateCommand` and `terminateTracked`) so the whole command's children die. On Windows, use a process tree walk (via `golang.org/x/sys` process enumeration) to kill all descendants, since Windows does not have Unix-style process groups.

**Rationale**: FR-008 and FR-009 require that the whole process group (or process tree on Windows) be killed on timeout or interrupt, not only the process the tool started. The Unix path already signals the process group via `terminateProcess`; the Windows path needs equivalent coverage through process tree enumeration.

**Alternatives considered**:
- **Unix process group only, Windows single process (rejected)**: Leaves Windows children surviving — violates FR-008.
- **Process tree on all platforms (rejected)**: Unix process groups are simpler and already work; a tree walk on Unix is unnecessary complexity.
- **Job objects on Windows (rejected)**: Would require launching processes inside a job object, a larger refactor than enumerating and killing the tree at stop time.

---

## Decision 3: Log redaction of command arguments

**Decision**: At the default log level, log the command name, working directory, and detachment flag only — never argument values or the full command line. At verbose level, the full command line may be shown, optionally redacted. The `env` map values are never logged under any level.

**Rationale**: FR-012 requires zero argument values or full command lines in default-level output. The logger already outputs JSON on stderr via `internal/logger`; the launcher must avoid logging `cmd.Args` and the full command at default level. Constitution Principle VII prohibits writing `env` values to logs.

**Alternatives considered**:
- **Redact known secret-looking values only (rejected)**: Heuristic-based redaction is fragile and misses secrets that do not look secret. Full suppression at default level is safer and simpler.
- **Log full command at all levels with opt-in redaction (rejected)**: Violates FR-012 by default; secrets would appear in CI output and terminal scrollback.
- **Separate log level for command details (accepted as verbose level)**: Matches FR-012 scenario 2 — verbose level makes the full command line available for diagnosis.

---

## Decision 4: Error cause for interrupted runs

**Decision**: The launcher already reports `context.Canceled` for signal interruptions and `errCommandTimeout` for deadline expirations via `waitForCommand`. For skipped commands (dependency failure or interruption before launch), the `interruptionError` path reports the context error. No code change needed for FR-014 beyond verifying existing behavior in tests.

**Rationale**: The spec (FR-014) requires the error to report the actual cause in every branch, including the branch where commands were skipped. The existing `interruptionError` already wraps `context.Canceled`; `errCommandTimeout` is already distinct. Tests must cover both branches.

**Alternatives considered**:
- **New error type per cause (rejected)**: Existing `context.Canceled` and `errCommandTimeout` already distinguish the causes; adding new error types is unnecessary complexity.
- **String matching on error message (rejected)**: Fragile; violates Go error-handling best practices.

---

## Decision 5: Case-insensitive environment variable override on Windows

**Decision**: On Windows, when building the child environment (`buildEnv` in `launcher.go`), custom variables from `cmd.Env` must override inherited variables that differ only in letter case. On case-sensitive platforms (Linux, macOS), both are passed through as before. The custom variable must appear exactly once with the configured value.

**Rationale**: FR-015 requires that on case-insensitive platforms, a custom variable overrides an inherited variable differing only in letter case. The current `buildEnv` appends custom variables after inherited ones; on Windows, `cmd.exe` and `CreateProcess` may merge case-insensitively, leaving the effective value unpredictable. The fix deduplicates by case-insensitive key on Windows, keeping the custom value.

**Alternatives considered**:
- **Always deduplicate by case-insensitive key on all platforms (rejected)**: Would change behavior on Linux/macOS where `VAR` and `var` are distinct environment variables; violates FR-015 scenario 4.
- **Pass only custom variables, dropping inherited ones (rejected)**: Breaks commands that rely on inherited environment; too aggressive.
- **Deduplicate by case-insensitive key on Windows only (accepted)**: Minimal, platform-scoped change that matches FR-015.

---

## Research outcomes

All open technical questions resolved. No NEEDS CLARIFICATION items remain. The six defects map to concrete code changes:

| Defect | Track | File | Change |
|---|---|---|---|
| Unconditional removal (BUG-01) | A | `internal/launcher/pidstore.go` | Conditional removal (FR-004–FR-006) |
| Bare identifier escalation (BUG-02) | A | `internal/launcher/pidstore.go` | Identity re-verification before signal (FR-001–FR-003) |
| Leader-only kill (BUG-06) | B | `internal/launcher/launcher.go` | Process group/tree kill (FR-008–FR-011) |
| Argument logging (BUG-03) | B | `internal/launcher/launcher.go` | Redact at default level (FR-012–FR-013) |
| Hardcoded cause (BUG-07) | B | `internal/launcher/launcher.go` + tests | Deadline vs cancellation cause (FR-014) |
| Case-sensitive env filtering (BUG-09) | B | `internal/launcher/launcher.go` `buildEnv` | Windows case-insensitive dedup (FR-015) |
