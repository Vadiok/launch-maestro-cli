# Dependency Policy and Binary-Size Budget

This document is the authoritative record for dependency adoption decisions and the
binary-size budget of Launch Maestro. New dependencies are permitted only when they
satisfy the acceptance criteria below, and every dependency-touching change must
report a measured size delta against the recorded baseline.

Related work: `.agents/to-do/REFACTORING.md` REF-18 (this policy), REF-15/16/17
(planned migrations whose combined size delta the budget covers), FEA-20 (`pflag`
evaluation), REF-12 (`renameio` Windows limitation).

## Acceptance criteria

A candidate library may be added to the project only when **every** criterion below
is checked, and the reviewer reaches an explicit accept/reject decision for each.
Any single failing criterion is a rejection; the failing criteria must be named in
the rejected-set entry.

1. **Actively maintained** — the upstream repository shows recent, meaningful
   activity (commits, issue triage, releases). Answer yes/no with the last-release
   date as evidence. Unmaintained software is rejected even if functionally suitable.
2. **GPL-3.0-compatible license** — the project is GPL-3.0; the candidate's license
   must be compatible (MIT, BSD, Apache-2.0, ISC and similar). Answer yes/no with
   the SPDX identifier of the candidate's license. Incompatible or unclear licensing
   is a rejection.
3. **No native (C/cgo) code** — the module and its transitive dependencies must be
   pure Go, so `CGO_ENABLED=0` cross-builds keep working on every supported platform.
   Answer yes/no; a cgo requirement is a rejection.
4. **Minimal transitive dependencies** — the candidate must not pull in a large or
   fast-moving transitive graph. Answer with the number of new direct + transitive
   modules (`go mod graph` before/after in a scratch branch). More than a handful of
   well-vetted modules requires written justification; a sprawling graph is a
   rejection.
5. **Replaces more project code than it adds** — count the lines the candidate would
   delete and compare with the glue code it would add. Answer with both numbers.
   A candidate that adds more than it removes is a rejection.
6. **No changes to documented user-facing contracts** — adopting the library must
   not alter anything documented in `README.md`, CLI flags, the Go API in `api/`, or
   the YAML schema (including the `${VAR:-default}`, `${VAR:?msg}`, `$$` expansion
   contract). Answer yes/no; any documented-contract change is a rejection.

## Accepted set

The three constitution-approved direct dependencies, pinned to the exact `go.mod`
versions recorded at baseline time. Entries are subject to re-evaluation and removal:
if any acceptance criterion stops holding (e.g., the module becomes unmaintained or a
license changes), the entry must be re-evaluated and, when rejected, removed on a
scheduled basis — removal schedules replacement work; it does not leave the project
without the functionality.

| Module path | Version | Role | Acceptance reason |
|---|---|---|---|
| `gopkg.in/yaml.v3` | `v3.0.1` | YAML configuration parsing (custom strict decoding, unknown-field rejection) | Maintained, MIT-compatible, pure Go, zero transitive deps; replaces a full YAML parser (tens of thousands of lines); no contract changes |
| `github.com/mattn/go-shellwords` | `v1.0.17` | Shell-like splitting of `cmd` strings into argv for detached execution | Maintained, MIT, pure Go, zero transitive deps; replaces ~40 lines of quoting logic with a battle-tested implementation; no contract changes |
| `golang.org/x/sys` | `v0.51.0` | Low-level platform syscalls (process control, signal handling) | Maintained by the Go team, BSD-style, pure Go (syscall tables only), minimal transitive surface; the functionality is impossible to replace with a comparable amount of stdlib code; no contract changes |

## Rejected set

Candidates evaluated during the dependency review (REF-18) and rejected. Each entry
names the failing criteria, gives a size estimate where one was measured or
estimated, and states the conditions under which the decision should be revisited.

| Candidate | Failing criteria | Size estimate | Revisit condition |
|---|---|---|---|
| `spf13/cobra` | Replaces more code than it adds (working dispatch already exists); size | ≈ +1.3–2 MB to the binary | Revisit only if shell completions become a project goal; `pflag` alone is evaluated in FEA-20 |
| `mvdan.cc/sh/v3` | Replaces more code than it adds — a full shell parser for ~40 lines of quoting; no documented-contract change guaranteed (Windows `cmd.exe` escaping would still be ours) | — (parser is large relative to need) | Revisit if the project ever executes real shell scripts instead of single commands |
| `shirou/gopsutil/v4` | Size; minimal transitive dependencies (pulls extra deps); replaces more code than it adds — provides neither pidfd pinning nor verify-before-signal, so it cannot replace the existing process-control code | ≈ +2–3 MB | Revisit if the project needs cross-platform process introspection beyond what `golang.org/x/sys` provides |
| `drone/envsubst` | Actively maintained (unmaintained since 2021); changes documented user-facing contracts (does not support the documented `${VAR:=}`, `${VAR:+}`, `$$` expansion) | — | Revisit only if upstream resumes maintenance and the documented expansion contract is supported verbatim |
| `olekukonko/tablewriter` | Replaces more code than it adds — the standard library `text/tabwriter` already covers the project's table needs | — (small, but unnecessary) | Revisit if output formatting needs exceed `text/tabwriter` |
| `google/renameio/v2` | No Windows exports (see REF-12) — breaks the cross-platform requirement implied by criterion 3 (cgo-adjacent platform limits) and cannot serve the documented platforms | — | Revisit if upstream ships Windows support (check REF-12) |

## Measurement instructions

`make size` is the single reproducible measurement command. It builds the production
binary for linux/amd64 and windows/amd64 with `CGO_ENABLED=0` and the exact
production flag set (`-trimpath -ldflags "-s -w"` plus `-X` version/commit stamping,
with the date stamp pinned inside the target for determinism), writes the binaries to
the build directory following the cross-build naming convention, and prints one
machine-parseable line per platform: platform identifier and the uncompressed byte
count (`wc -c`).

```text
make size
```

```text
linux/amd64  <N> bytes
windows/amd64  <N> bytes
```

Full contract: `specs/010-dependency-policy/contracts/measurement-contract.md`.
Two runs on an unchanged tree and toolchain must produce identical byte counts;
if they do not, the measurement path is broken and must be fixed before any
delta is recorded.

## Size baseline

Recorded from two consecutive `make size` runs on the unchanged tree (both runs
identical).

| Field | Value |
|---|---|
| Date recorded | 2027-01-01 |
| Go version | go1.27.5 (linux/amd64 toolchain) |
| Build flags | `CGO_ENABLED=0 -trimpath -ldflags "-s -w"` plus `-X` version/commit stamping; date stamp pinned to `2000-01-01T00:00:00Z` inside `make size` |
| linux/amd64 | 4,124,832 bytes (uncompressed) |
| windows/amd64 | 4,380,672 bytes (uncompressed) |
| Versions (`VERSION`/`COMMIT`) | git describe / short HEAD at record time |

Baseline lifecycle:

- **Re-record** at merge time of each accepted dependency: the new counts become the
  baseline for the next delta comparison.
- **Invalidate** when the measurement configuration changes (flags, platforms,
  naming, Go toolchain upgrade): a changed configuration makes old counts
  incomparable; the baseline must be re-measured and re-recorded before further
  deltas are reported.

## Size delta rule

Every dependency-touching change (adding, removing, or upgrading any dependency)
must report a **measured** size delta — `make size` before and after, per platform —
against the recorded baseline. Estimates are not acceptable; the numbers must come
from the measurement command above. There are zero exceptions to the reporting
requirement; skipping the delta report without a recorded justification blocks the
change (SC-003).

## Size budget

- **Budget**: 200 KB (0.2 MB) total, on the uncompressed byte basis reported by
  `make size`, for the accepted set of planned migrations (REF-15/16/17).
- **Enforcement**: manual review this phase — there is no CI gate; reviewers apply
  the rule during code review.
- **Precedence rule**: a candidate that passes every acceptance criterion is *not*
  automatically mergeable. If its measured delta exceeds the 200 KB budget, the
  size criterion must still be evaluated and a **recorded written justification**
  is required to merge. The budget check is a separate decision from the criteria
  check; passing one does not waive the other (SC-004).

## Per-package attribution

When a measured delta needs explanation (FR-011 trigger — any reported delta that
must be justified or investigated):

- **Primary tool**: `go tool nm -size <binary>` — ships with the Go toolchain, zero
  dependencies; per-package symbol sizes aggregated with `sort`/`awk`.
- **Optional external tool**: [`go-size-analyzer`](https://github.com/Zxilly/go-size-analyzer)
  — run via `go run` if desired; it is **not** a project dependency and must not be
  added to `go.mod`.

## Delta-reporting rule

Every dependency-touching change reports a measured size delta against the recorded
baseline in its change description (PR/commit message):

```text
size delta: linux/amd64 +12,345 bytes, windows/amd64 +12,801 bytes
(baseline 2027-01-01: 4,124,832 / 4,380,672)
```

Any exception (e.g., the tree is intentionally not measurable at review time)
requires a recorded justification in the same change; an unexplained missing or
estimated delta blocks the change.
