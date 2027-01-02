// Package main is the entry point of the launch-maestro-cli command line
// tool. The behavior lives in internal/cli; this file is the thin wiring
// that injects the build information and exits with the status returned by
// Run. The declarations below the entry point are package-level re-exports
// (the REF-10 compatibility shim, research.md R1) of the internal/cli
// identifiers referenced by the unmodified behavioral oracle
// (main_test.go), which must keep passing byte-for-byte unchanged.
package main

import (
	"context"
	"io"
	"log/slog"
	"os"
	"time"

	"github.com/vadiok/launch-maestro-cli/internal/cli"
	"github.com/vadiok/launch-maestro-cli/internal/config"
	"github.com/vadiok/launch-maestro-cli/internal/launcher"
)

// Build information injected at build time via -ldflags (see the Makefile).
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], cli.BuildInfo{Version: version, Commit: commit, Date: date}))
}

// buildInfo returns the build information of the binary.
func buildInfo() cli.BuildInfo {
	return cli.BuildInfo{Version: version, Commit: commit, Date: date}
}

// usageError re-exports the internal usage error type (R1 shim).
type usageError = cli.UsageError

// The CLI sentinels re-exported for the oracle.
var (
	errNameFlagRequired      = cli.ErrNameFlagRequired
	errCmdFlagRequired       = cli.ErrCmdFlagRequired
	errConfigFileExists      = cli.ErrConfigFileExists
	errInvalidEnvVar         = cli.ErrInvalidEnvVar
	errUnknownCommand        = cli.ErrUnknownCommand
	errRestartWithSubcommand = cli.ErrRestartWithSubcommand
)

// isUsageError reports whether err is a usage error by delegating to the
// single classification function in internal/cli: a usage error is a
// misuse of the command line and exits with status 2.
func isUsageError(err error) bool {
	return cli.Classify(err) == cli.ExitUsage
}

// newUsageError re-exports the usage error constructor (R1 shim).
func newUsageError(err error) error {
	return cli.NewUsageError(err)
}

// run re-exports the run of a configuration (R1 shim).
func run(ctx context.Context, configPath string, restart bool) error {
	return cli.RunConfig(ctx, configPath, restart)
}

// runCommand re-exports the subcommand dispatch (R1 shim).
func runCommand(ctx context.Context, args []string, globalConfigPath string, restart bool) error {
	return cli.RunCommand(ctx, args, globalConfigPath, restart, buildInfo())
}

// The subcommand re-exports (R1 shim).
func initCmd(ctx context.Context, args []string, globalConfigPath string) error {
	return cli.InitCmd(ctx, args, globalConfigPath)
}

//nolint:unparam // Compatibility shim: the oracle invokes these with an empty global config path.
func addCmd(ctx context.Context, args []string, globalConfigPath string) error {
	return cli.AddCmd(ctx, args, globalConfigPath)
}

//nolint:unparam // Compatibility shim: the oracle invokes these with an empty global config path.
func removeCmd(ctx context.Context, args []string, globalConfigPath string) error {
	return cli.RemoveCmd(ctx, args, globalConfigPath)
}

//nolint:unparam // Compatibility shim: the oracle invokes these with an empty global config path.
func stopCmd(ctx context.Context, args []string, globalConfigPath string) error {
	return cli.StopCmd(ctx, args, globalConfigPath)
}

//nolint:unparam // Compatibility shim: the oracle invokes these with an empty global config path.
func stopAllCmd(ctx context.Context, args []string, globalConfigPath string) error {
	return cli.StopAllCmd(ctx, args, globalConfigPath)
}

//nolint:unparam // Compatibility shim: the oracle invokes these with an empty global config path.
func listCmd(ctx context.Context, args []string, globalConfigPath string) error {
	return cli.ListCmd(ctx, args, globalConfigPath)
}

//nolint:unparam // Compatibility shim: the oracle invokes these with an empty global config path.
func statusCmd(ctx context.Context, args []string, globalConfigPath string) error {
	return cli.StatusCmd(ctx, args, globalConfigPath)
}

func validateCmd(ctx context.Context, args []string, globalConfigPath string) error {
	return cli.ValidateCmd(ctx, args, globalConfigPath)
}

func versionCmd() error {
	return cli.VersionCmd(buildInfo())
}

func stopAllOutput(log *slog.Logger, report launcher.StopAllReport) error {
	return cli.StopAllOutput(log, report)
}

// buildCommand re-exports the struct-based construction with the legacy
// positional signature, so the unmodified oracle keeps passing (R1 shim).
func buildCommand(name, cmdStr, argsStr, delayStr, timeoutStr string, detach, shell bool, shellPath, envStr, cwd, dependsOnStr string) (*config.Command, error) {
	return cli.BuildCommand(cli.CommandSpec{
		Name:      name,
		Cmd:       cmdStr,
		Args:      argsStr,
		Delay:     delayStr,
		Timeout:   timeoutStr,
		Detach:    detach,
		Shell:     shell,
		ShellPath: shellPath,
		Env:       envStr,
		CWD:       cwd,
		DependsOn: dependsOnStr,
	})
}

// The shared helper re-exports (R1 shim).
func parseEnv(s string) (map[string]string, error) {
	return cli.ParseEnv(s)
}

func parseStringList(input string) []string {
	return cli.ParseStringList(input)
}

func printTable(out io.Writer, rows [][]string) {
	cli.PrintTable(out, rows)
}

func columnWidths(rows [][]string) []int {
	return cli.ColumnWidths(rows)
}

func formatSeconds(d time.Duration) string {
	return cli.FormatSeconds(d)
}

func formatBool(b bool) string {
	return cli.FormatBool(b)
}
