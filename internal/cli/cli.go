// Package cli implements the command line interface of launch-maestro-cli:
// the subcommand registry (init, add, remove, stop, stop-all, list, status,
// validate, version) and the run of a configuration. Each subcommand lives in
// its own file next to its flag registration, and the shared helpers are
// grouped in dedicated files: flag plumbing (flags.go), environment and
// duration parsing (env.go), the PID-store path (paths.go), table rendering
// (table.go) and the error-to-exit-code classification (classify.go).
//
// The cmd/launch-maestro-cli package is a thin entry point that delegates to
// Run and passes the build information injected through -ldflags.
package cli

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
)

// defaultConfigPath is the configuration file path used when -config is
// not provided, matching the init command default.
var defaultConfigPath = "launch-maestro.yaml"

// Run is the entry point of the command line tool: it parses the global
// flags, dispatches the subcommand and exits with the status required by
// the error classification (usage errors exit 2, operational errors exit
// 1). On success it returns the success status 0.
func Run(args []string, build BuildInfo) int {
	configPath, restart, showVersion, rest, err := parseGlobalFlags(args)
	if err != nil {
		reportError(err)
	}

	if showVersion {
		printVersion(build)

		os.Exit(ExitSuccess)
	}

	// The context carries the interruption of the tool to the run of a
	// configuration, which reports the commands it did not start.
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	runErr := RunCommand(ctx, rest, configPath, restart, build)
	cancel()

	if runErr != nil {
		reportError(runErr)
	}

	return ExitSuccess
}

// parseGlobalFlags parses the global flags with a FlagSet that reports
// parse errors instead of exiting, so that they are classified as usage
// errors (exit code 2) through the unified error path. The returned args
// are the non-flag arguments of the command line.
func parseGlobalFlags(args []string) (string, bool, bool, []string, error) {
	flags := flag.NewFlagSet("launch-maestro-cli", flag.ContinueOnError)
	configPathPtr := flags.String("config", "", "Path to YAML configuration file")
	showVersionPtr := flags.Bool("version", false, "Show version and exit")
	restartPtr := flags.Bool("restart", false, "Stop the processes that are already running for the config before launching it")
	if err := flags.Parse(args); err != nil {
		return "", false, false, nil, NewUsageError(err)
	}

	return *configPathPtr, *restartPtr, *showVersionPtr, flags.Args(), nil
}

// reportError prints the error to standard error and exits with the
// status required by the error classification: usage errors (errors
// wrapping UsageError) exit 2, all other errors exit 1.
func reportError(err error) {
	fmt.Fprintln(os.Stderr, "Error:", err)

	os.Exit(Classify(err))
}

// RunCommand dispatches the sub-command given on the command line. The
// context carries the interruption of the process: it is canceled when the
// user interrupts the tool, and the run of a configuration reports the
// interruption through it.
func RunCommand(ctx context.Context, args []string, globalConfigPath string, restart bool, build BuildInfo) error {
	if len(args) == 0 {
		return RunConfig(ctx, configPathOrDefault(globalConfigPath), restart)
	}

	// -restart is only valid for the main command, not subcommands
	if restart {
		return NewUsageError(ErrRestartWithSubcommand)
	}

	return runSubcommand(ctx, args[0], args[1:], globalConfigPath, build)
}

// subcommands maps subcommand names to their handlers. All handlers share
// the same signature; version is wrapped because it does not use the config
// path or its arguments. The map is built per invocation so the version
// handler can close over the build information without a package-level
// mutable global.
func subcommands(build BuildInfo) map[string]func(context.Context, []string, string) error {
	return map[string]func(context.Context, []string, string) error{
		"init":     InitCmd,
		"add":      AddCmd,
		"remove":   RemoveCmd,
		"stop":     StopCmd,
		"stop-all": StopAllCmd,
		"list":     ListCmd,
		"status":   StatusCmd,
		"validate": ValidateCmd,
		"version":  func(_ context.Context, _ []string, _ string) error { return VersionCmd(build) },
	}
}

func runSubcommand(ctx context.Context, command string, args []string, globalConfigPath string, build BuildInfo) error {
	fn, ok := subcommands(build)[command]
	if !ok {
		return NewUsageError(ErrUnknownCommand)
	}

	return fn(ctx, args, globalConfigPath)
}

// configPathOrDefault returns the given config path, or the default config
// path when none was provided.
func configPathOrDefault(configPath string) string {
	if configPath == "" {
		return defaultConfigPath
	}

	return configPath
}
