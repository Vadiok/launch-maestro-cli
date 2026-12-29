# Skill: Debug Process Issues

## When to use
User reports detached processes not stopping, zombie processes, or signal handling bugs.

## Steps
1. Check PID file: `cat config.yaml.pids.json`
2. Verify process exists: `ps -p <pid>`
3. Check process group: `ps -o pid,pgid,comm -p <pid>`
4. Test signal manually: `kill -TERM <pid>`
5. Review logs for signal handling errors
6. Check platform-specific code: `sysproc_linux.go` (Linux), `sysproc_darwin.go` (Darwin), or `sysproc_windows.go` (Windows)

## Common Issues
- Process not in PID file → check `launcher.go:launchCommand`
- SIGTERM ignored → check graceful shutdown timeout
- Zombie processes → check `waitUntilExit` in `pidstore.go`
