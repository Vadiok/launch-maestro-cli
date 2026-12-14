# Feature Backlog — launch-maestro-cli

Priority: **P1** (high value / unblocks others) · **P2** (useful) · **P3** (nice to have).

---

## Process management

### F1. Reverse-topological, parallel `stop-all` — P1
Stop dependents before their dependencies, concurrently with a bounded grace
period. (Also fixes B12.) Requires the config's dependency graph at stop time.

### F2. PID identity & richer store metadata — P1
Persist start time / cmdline / config hash alongside each PID (versioned JSON
schema). Enables safe PID-reuse checks (B2) and a much more informative `status`.

### F3. Double-launch protection & `restart` — P1
Detect already-running commands on `run` (B5); add `restart` (stop + run) and
`--force`/`--restart` flags.

### F4. Process supervision / restart policy — P2
Per-command `restart: on-failure|always|no` with `max_retries` and backoff,
turning the launcher into a lightweight supervisor for non-detached commands.

### F5. Per-command log capture — P2
Detached processes currently get `/dev/null` stdio. Add optional `log_file` per
command and a `logs` subcommand to tail them.

### F6. Health-check enhancements — P2
Per-probe timeout (B1), `initial_delay`, exponential backoff, and built-in probe
types (`tcp: host:port`, `http: url`) in addition to command probes.

### F7. Global fail-fast mode — P2
`--fail-fast` cancels sibling launches on the first failure (today only the failed
command's dependents are skipped).

---

## CLI / UX

### F8. `--log-level` and `--log-format` flags — P1
The logger already supports level/format/fields; expose them on the CLI for
debugging (`--log-level debug --log-format text`).

### F9. Machine-readable output — P2
`status --json`, `list --json`, and `validate --json` for scripting and GUIs.

### F10. `--dry-run` execution plan — P2
Print the resolved topological order, delays and health checks without launching.

### F11. `add` support for health checks & better `--env` parsing — P2
`--health-check`, `--health-interval`, `--health-timeout` flags; shell-like parsing
for `--env` so values may contain commas.

### F12. Config ergonomics — P3
`edit` subcommand, `--cascade` preview, and `init` templates (e.g. a sample
database→migrations→api stack).

---

## Public API (`api/`)

### F13. Complete the API surface for GUI consumers — P1
- `HealthCheck` type alias (B7) and `LoadConfigRaw` edit-mode loader (B8).
- `Status()` / `IsRunning(name)` backed by the PID store.
- `Validate` returning warnings, `Order` preview (exists) plus a `Plan` struct.
- Runner lifecycle (`Close`), and start/stop/health event callbacks (partly present).

### F14. Config immutability & concurrency guarantees — P2
Document/ensure the runner's deep copy (present) and make `PIDStore` safe for
concurrent use (B10) so a GUI can edit and run simultaneously.

---

## Platform

### F15. Windows process-tree management — P1
Job Objects to kill a whole process tree on stop/timeout (B3 on Windows), and
`GenerateConsoleCtrlEvent(CTRL_BREAK_EVENT)` for graceful shutdown where possible.

### F16. Windows shell mode — P2
`cmd /C` / `powershell -Command` selection and proper arg quoting (B6).

### F17. Restore macOS / Windows test coverage — P1
macOS tests were removed from CI; the darwin runtime path is now compile-only.
Re-add macOS (and ideally Windows) test runners, non-blocking or scheduled, so
signal/session semantics are actually exercised.

---

## Config

### F18. Smarter environment expansion — P2
`${VAR:-default}`, `${VAR:?error}`, cross-references within a command's `env`,
and warnings for unset variables (B19).

### F19. Comment-preserving YAML edits — P3
`add`/`remove` currently drop comments and formatting (yaml.v3 marshal). Round-trip
via `yaml.Node` to preserve user comments.

### F20. Config composition — P3
`include:` / profiles / overlays for sharing common command definitions across
environments.

---

## Observability & integrations

### F21. Metrics and events — P3
Optional Prometheus metrics (launch counts, failures, durations) and a structured
event stream for GUIs.

### F22. Docker usage guidance / supervisor mode — P2
Document that detached children die when the ENTRYPOINT exits; provide a
`--foreground`/supervisor mode that keeps the container alive while children run,
and inject version ldflags into the image (B17).

### F23. TUI / Wails GUI — P3
An interactive terminal UI or a Wails desktop app built on the `api` package
(progress, start/stop buttons, live status).

---

## CI / CD & release

### F24. Proactive, reproducible security scanning — P1
Pin `govulncheck`, add a daily `schedule:` run, and add Dependabot for
`github-actions` (B20, B21).

### F25. Release hardening — P2
Top-level least-privilege permissions, auto `prerelease` for `-rc` tags, a
native-arch smoke test (`-version`, `validate config.example.yaml`), SHA-pinned
third-party actions, and optional build provenance attestations (B22).

### F26. Fix and extend the Makefile release flow — P1
Repair the `VERSION=`/`read -p` bugs (B13), run checks before tagging, push
`HEAD` + tag, align `cross-build` with the release matrix and inject version
ldflags (B15, B16).

---

## Docs / project

### F27. Documentation accuracy pass — P1
Fix `config.example.yaml`, `.agents/quick-reference.md` and
`.agents/testing-standards.md` (B23); translate stray Russian comments (B24);
document the PID file location/lifecycle and Windows stop semantics.

### F28. Licensing strategy for the public API — P2
GPL-3.0 forces any GUI linking `api/` to be GPL. If a proprietary/commercial
frontend is planned, consider MIT/Apache-2.0 for the project or LGPL for `api/`.

### F29. Lower the minimum Go version for library consumers — P3
`go.mod` requires `go 1.27.5`; the code only needs ~1.21–1.22 (slog, errors.Join,
exec.Cancel/WaitDelay). Lowering the floor broadens `api/` adoption.

### F30. Testing depth — P2
Add tests for SIGTERM-ignoring escalation, group-kill of shell children,
double-launch guard, corrupt PID store, concurrent `Put`/`Stop` under `-race`,
plus fuzzing of the YAML parser and benchmarks for large configs.

---

## Suggested roadmap
- **P1:** F1, F2, F3, F8, F13, F15, F17, F24, F26, F27.
- **P2:** F4, F5, F6, F7, F9, F10, F11, F14, F16, F18, F22, F25, F28, F30.
- **P3:** F12, F19, F20, F21, F23, F29.