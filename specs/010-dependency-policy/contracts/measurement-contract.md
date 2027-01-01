# Contract: `make size` measurement command

Phase 1 output. The only externally observable interface this feature adds is the `make size` Makefile target; the CLI flag set, Go API, and YAML schema are unchanged (constitution principle VIII).

## Command

```text
make size
```

## Behavior contract

1. Builds the production binary for linux/amd64 and windows/amd64 with `CGO_ENABLED=0` and the documented production flags (`-trimpath`, `-ldflags "-s -w"` plus version stamping with a pinned date for determinism).
2. Writes binaries to the existing build directory following the existing cross-build naming convention.
3. Reports, on stdout, one line per platform: platform identifier and uncompressed byte count.

## Output format

```text
linux/amd64    <N> bytes
windows/amd64  <N> bytes
```

(Exact layout may be adjusted in tasks/implementation; the contract is: per-platform platform-name + byte count, machine-parseable, no extra chatter.)

## Guarantees

- **Reproducibility (SC-002)**: two runs on an unchanged tree and toolchain produce identical byte counts.
- **No side effects** beyond the build directory; no network access; no new dependencies.
- **Stability**: flag or naming changes to this target invalidate the recorded baseline and require re-recording (spec Edge Case 5).

## Consumers

- Maintainers measuring a size delta for a dependency-touching change (FR-007).
- The recorded baseline in `.agents/dependency-policy.md` (FR-006).
- Reviewers comparing delta vs. the 200 KB budget (FR-008, SC-004) — manual enforcement this phase.
