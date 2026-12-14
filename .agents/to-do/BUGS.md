# Bug Report — launch-maestro-cli

CI is currently green and the
Windows build is fixed; the issues below are latent correctness, safety and
robustness defects that the current test suite does not catch.

Severity: **Critical** (safety / data loss / races) · **High** (broken behavior)
· **Medium** (degraded UX / robustness) · **Low** (polish / docs).

---

## Low / polish

### B23. Documentation inaccuracies
- `config.example.yaml`: `detach: false # … (default false if timeout is set)` —
  the default is always `true`; `timeout` does not change it.
- `.agents/quick-reference.md`: shows `Detach bool` and `HealthCheck HealthCheck`
  (both are pointers in code), references a non-existent `./bin/launch-maestro`
  binary, and a manual `git tag` release flow now superseded by `make release`.
- `.agents/testing-standards.md`: examples use `testify` (project uses stdlib),
  a non-existent `Duration` type, `timeout: "50ms"` (rejected by `parseSeconds`,
  which expects numeric seconds), and `assert.Equal(context.Canceled, err)` on a
  wrapped error.

### B24. Non-English comments / grammar in an English codebase
`internal/launcher/sysproc_otherunix.go` has a Russian comment;
`sysproc_windows.go` says "Windows doesn't has POSIX signals". AGENTS.md mandates
English.

### B25. Minor redundancies
- `launcher.go` `collectLaunchErrors`: `fmt.Errorf("%w", errors.Join(...))` is a
  no-op wrapper.
- `config.go`: `hasCycle` (DFS) duplicates cycle detection already done by
  `TopologicalOrder` (Kahn); `DelaySeconds`/`TimeoutSeconds` are identical types.
- `pidstore.go`: `Delete` (swallows save error) vs `remove` (returns it) duplicate.

### B26. Zombie handling on non-Linux Unix
`sysproc_otherunix.go` `isZombie` always returns `false`, so a zombie is treated as
running until reaped; `waitUntilExit` may burn the full grace period before
SIGKILLing an already-dead process.

---

## Suggested fix order
1. B23–B26 (docs / polish).