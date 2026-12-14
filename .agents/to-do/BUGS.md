# Bug Report — launch-maestro-cli

CI is currently green and the
Windows build is fixed; the issues below are latent correctness, safety and
robustness defects that the current test suite does not catch.

Severity: **Critical** (safety / data loss / races) · **High** (broken behavior)
· **Medium** (degraded UX / robustness) · **Low** (polish / docs).

---

## Medium

### B14. Validation errors omit the offending name
**File:** `internal/config/config.go`
Sentinels such as `errDuplicateCommandName`, `errCommandMissingDependency`,
`errCommandCannotBeRemoved` are returned bare — the user cannot tell *which*
command/dependency/dependent is at fault. (`RemoveCommand` even collects
`dependents` but never includes them.)
**Fix:** wrap with context, e.g. `fmt.Errorf("%w: %q", errDuplicateCommandName, name)`.

### B15. Release target does not verify the commit or push the branch
**File:** `Makefile` (`release`)
No `test`/`lint` run before tagging (CI does not run tests on tags), and only the
tag is pushed — local unpushed commits leave `origin/main` behind the released tag.
**Fix:** run checks before tagging; `git push origin HEAD <tag>`.

### B16. `make cross-build` matrix and ldflags diverge from the release workflow
**File:** `Makefile`
`PLATFORMS` lacks `darwin/arm64` and `windows/arm64` (release.yml builds all six)
and omits the version `-ldflags`, so locally cross-built binaries report `dev`.
**Fix:** align the platform list and inject version/commit/date.

### B17. Docker image reports version `dev`
**File:** `Dockerfile`
No `-ldflags "-X main.version=…"`; the container binary always prints `dev`.
**Fix:** pass build args / ldflags. Also document that detached children die when
the ENTRYPOINT exits (see F22).

### B18. Multi-document YAML is silently truncated
**File:** `internal/config/config.go` (`unmarshalConfig`)
`decoder.Decode` reads only the first document; anything after a `---` separator
is ignored without error.
**Fix:** reject trailing documents or decode them explicitly.

### B19. Env expansion is process-only and silent on missing vars
**File:** `internal/config/config.go` (`resolveEnvVars`)
`os.ExpandEnv` resolves against the CLI environment only: cross-references inside
the command's own `env` map (`B: "$A"`) do not resolve, and unset variables become
empty strings with no warning.
**Fix:** layered expansion + optional `${VAR:?}` / warnings (see F10).

### B20. `govulncheck` is unpinned and only runs on push
**File:** `.github/workflows/ci.yml`
`@latest` makes the scan non-reproducible, and new advisories are only discovered
on the next commit rather than proactively.
**Fix:** pin a version (Dependabot-managed) and add a `schedule:` trigger.

### B21. Dependabot does not cover GitHub Actions
**File:** `.github/dependabot.yml`
Only `gomod` is configured; the recently bumped action majors will drift.
**Fix:** add a `github-actions` ecosystem entry.

### B22. Release workflow hardening gaps
**File:** `.github/workflows/release.yml`
No top-level `permissions: contents: read` (build job inherits the default token);
`prerelease: false` is hardcoded so `-rc` tags publish as stable; no smoke test of
the built binary before publishing.
**Fix:** least-privilege permissions, `prerelease: ${{ contains(github.ref_name, '-') }}`,
and a native-arch smoke step.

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
1. B14–B22 (robustness / CI / release).
2. B23–B26 (docs / polish).