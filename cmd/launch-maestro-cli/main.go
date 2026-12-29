// Package main is the entry point of the launch-maestro-cli command line tool.
// It parses flags and subcommands (init, add, remove, stop, stop-all, list,
// status, validate, version) and runs the commands from a YAML configuration
// file through the launcher.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/mattn/go-shellwords"

	"github.com/vadiok/launch-maestro-cli/internal/config"
	"github.com/vadiok/launch-maestro-cli/internal/launcher"
	"github.com/vadiok/launch-maestro-cli/internal/logger"
)

var (
	version = "dev"
	commit  = "none"
	date    = "unknown"

	// defaultConfigPath is the configuration file path used when -config is
	// not provided, matching the init command default.
	defaultConfigPath = "launch-maestro.yaml"

	errNameFlagRequired = errors.New("-name flag is required")
	errCmdFlagRequired  = errors.New("-cmd flag is required")
	errConfigFileExists = errors.New("config file already exists, use --force to overwrite")
	errInvalidEnvVar    = errors.New("invalid environment variable, expected KEY=VAL")
	errUnknownCommand   = errors.New("unknown command; available commands: init, add, remove, stop, stop-all, list, status, validate, version")

	// errConfigAlreadyRunning is returned when the processes of the config
	// are still running, so launching it again would orphan them.
	errConfigAlreadyRunning = errors.New("configuration is already running")

	// errRestartWithSubcommand is returned when -restart is used with a subcommand.
	errRestartWithSubcommand = errors.New("-restart can only be used with the main command, not with subcommands")
)

// isUsageError reports whether err is a usage error: a misuse of the command
// line, such as an unknown subcommand, -restart used with a subcommand, or a
// flag parsing error. Usage errors use exit code 2; all other errors use
// exit code 1.
func isUsageError(err error) bool {
	if err == nil {
		return false
	}

	return errors.Is(err, errRestartWithSubcommand) ||
		errors.Is(err, errUnknownCommand) ||
		isFlagParseError(err)
}

// isFlagParseError reports whether err is an error produced by a FlagSet
// parse. The standard flag package does not export its error type, so every
// message it produces through failf is recognized explicitly: unknown flags,
// missing arguments, invalid boolean values, invalid values of other flags,
// bad flag syntax and help requests.
func isFlagParseError(err error) bool {
	if errors.Is(err, flag.ErrHelp) {
		return true
	}

	msg := err.Error()

	return strings.HasPrefix(msg, "flag provided but not defined: ") ||
		strings.HasPrefix(msg, "flag needs an argument: ") ||
		strings.HasPrefix(msg, "flag: help requested") ||
		strings.HasPrefix(msg, "invalid boolean value ") ||
		strings.HasPrefix(msg, "invalid boolean flag ") ||
		strings.HasPrefix(msg, "invalid value ") ||
		strings.HasPrefix(msg, "bad flag syntax: ")
}

func main() {
	configPath := flag.String("config", "", "Path to YAML configuration file")
	showVersion := flag.Bool("version", false, "Show version and exit")
	restart := flag.Bool("restart", false, "Stop the processes that are already running for the config before launching it")
	flag.Parse()

	if *showVersion {
		printVersion()
		os.Exit(0)
	}

	// The context carries the interruption of the tool to the run of a
	// configuration, which reports the commands it did not start.
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	err := runCommand(ctx, flag.Args(), *configPath, *restart)
	cancel()

	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		if isUsageError(err) {
			// Usage errors (misuse of the command line) use exit code 2.
			os.Exit(2)
		}
		// Operational errors, including interruption, use exit code 1.
		os.Exit(1)
	}
}

// runCommand dispatches the sub-command given on the command line. The
// context carries the interruption of the process: it is canceled when the
// user interrupts the tool, and the run of a configuration reports the
// interruption through it.
func runCommand(ctx context.Context, args []string, globalConfigPath string, restart bool) error {
	if len(args) == 0 {
		return run(ctx, configPathOrDefault(globalConfigPath), restart)
	}

	// -restart is only valid for the main command, not subcommands
	if restart {
		return errRestartWithSubcommand
	}

	return runSubcommand(ctx, args[0], args[1:], globalConfigPath)
}

// subcommands maps subcommand names to their handlers. All handlers share
// the same signature; version is wrapped because it does not use the config
// path or its arguments.
var subcommands = map[string]func(context.Context, []string, string) error{
	"init":     initCmd,
	"add":      addCmd,
	"remove":   removeCmd,
	"stop":     stopCmd,
	"stop-all": stopAllCmd,
	"list":     listCmd,
	"status":   statusCmd,
	"validate": validateCmd,
	"version":  func(_ context.Context, _ []string, _ string) error { return versionCmd() },
}

func runSubcommand(ctx context.Context, command string, args []string, globalConfigPath string) error {
	fn, ok := subcommands[command]
	if !ok {
		return errUnknownCommand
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

// run launches the commands of the configuration. The context carries the
// interruption of the tool: an interrupted run reports the commands it did not
// start and ends with an error, even when the interruption arrived after the
// last command was started.
func run(ctx context.Context, configPath string, restart bool) error {
	log := logger.New()

	cfg, err := config.Load(configPath)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}
	for _, warning := range cfg.Warnings {
		log.Warn(warning)
	}

	absPath, err := filepath.Abs(configPath)
	if err != nil {
		return err
	}
	pidFile := absPath + ".pids.json"

	runner := launcher.New(log, cfg, launcher.WithPIDStore(pidFile))

	// Acquire an inter-process launch lock so the check-then-launch below is
	// atomic across concurrent invocations of the tool (BUG-05). The lock is
	// held while checking for running processes and launching, so a second
	// invocation cannot sneak in between the check and the launch.
	store := runner.PIDStore()
	if store != nil {
		if err := store.Lock(); err != nil {
			return fmt.Errorf("failed to acquire launch lock: %w", err)
		}
		defer func() { _ = store.Unlock() }()

		// Reload the store under the lock so the running-check below
		// observes entries written by another invocation while this one
		// was waiting for the lock (BUG-05).
		if err := store.Load(); err != nil {
			return fmt.Errorf("failed to reload pid store: %w", err)
		}
	}

	// Launching a config whose processes are still running would overwrite
	// the PID store and orphan those processes, so the launch is refused
	// unless the running processes are stopped first.
	running := runner.RunningProcesses()
	if err := stopRunningProcessesIfRestart(ctx, log, runner, restart, configPath, running); err != nil {
		return fmt.Errorf("failed to stop running processes: %w", err)
	}

	if err := runner.LaunchAll(ctx); err != nil {
		if errors.Is(err, launcher.ErrPIDStoreLoad) {
			return fmt.Errorf("refusing to launch: %w", err)
		}

		return fmt.Errorf("error running commands: %w", err)
	}

	log.Info("all commands started, shutting down")

	return nil
}

// stopRunningProcessesIfRestart stops already-running processes when restart
// is enabled. It returns an error if a running config is not restarted or if
// stopping fails.
func stopRunningProcessesIfRestart(ctx context.Context, log *slog.Logger, runner *launcher.Launcher, restart bool, configPath string, running []string) error {
	if len(running) == 0 {
		return nil
	}

	if !restart {
		return fmt.Errorf("%w: %s; stop them with %q or relaunch with -restart",
			errConfigAlreadyRunning,
			strings.Join(running, ", "),
			"launch-maestro-cli stop-all -config "+configPath)
	}

	log.Info("stopping the processes that are already running", "commands", running)
	_, err := runner.StopAll(ctx, launcher.StopOptions{})

	return err
}

func initCmd(_ context.Context, args []string, globalConfigPath string) error {
	initFlags := flag.NewFlagSet("init", flag.ContinueOnError)
	configPath := initFlags.String("config", globalConfigPath, "Path to YAML configuration file to create")
	force := initFlags.Bool("force", false, "Overwrite existing config file")
	if err := initFlags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}

		return err
	}
	if *configPath == "" {
		*configPath = defaultConfigPath
	}

	if _, err := os.Stat(*configPath); err == nil && !*force {
		return errConfigFileExists
	}

	cfg := &config.Config{Commands: []config.Command{}}
	if err := cfg.Save(*configPath); err != nil {
		return err
	}

	_, _ = fmt.Fprint(os.Stdout, "created config file ", *configPath, "\n")

	return nil
}

func addCmd(_ context.Context, args []string, globalConfigPath string) error {
	flags, configPath, name, cmdStr, err := parseAddFlags(args, globalConfigPath)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}

		return err
	}

	if name == "" {
		return errNameFlagRequired
	}
	if cmdStr == "" {
		return errCmdFlagRequired
	}

	cmd, err := buildCommand(name, cmdStr, flags.args, flags.delay, flags.timeout, flags.detach, flags.shell, flags.shellPath, flags.env, flags.cwd, flags.dependsOn)
	if err != nil {
		return err
	}

	cfg, err := config.LoadRaw(configPath)
	if err != nil {
		return err
	}

	if err := cfg.AddCommand(*cmd); err != nil {
		return err
	}

	// A command may carry a setting that has no effect, such as a shell path
	// without the shell. The warning is shown so that the setting is not
	// added silently.
	warnings := cfg.Warnings

	if err := cfg.Save(configPath); err != nil {
		return err
	}

	for _, warning := range warnings {
		_, _ = fmt.Fprintf(os.Stdout, "warning: %s\n", warning)
	}

	_, _ = fmt.Fprint(os.Stdout, "command ", strconv.Quote(name), " added to ", configPath, "\n")

	return nil
}

type addFlags struct {
	configPath string
	name       string
	cmd        string
	args       string
	delay      string
	timeout    string
	detach     bool
	shell      bool
	shellPath  string
	env        string
	cwd        string
	dependsOn  string
}

func parseAddFlags(args []string, globalConfigPath string) (addFlags, string, string, string, error) {
	addFlagsSet := flag.NewFlagSet("add", flag.ContinueOnError)
	configPath := addFlagsSet.String("config", globalConfigPath, "Path to YAML configuration file")
	name := addFlagsSet.String("name", "", "Command name")
	cmdStr := addFlagsSet.String("cmd", "", "Command executable")
	argsStr := addFlagsSet.String("args", "", "Command arguments (shell-like parsing; use quotes for spaces)")
	delayStr := addFlagsSet.String("delay", "", "Launch delay in seconds")
	timeoutStr := addFlagsSet.String("timeout", "", "Execution timeout in seconds")
	detach := addFlagsSet.Bool("detach", true, "Run in background")
	shell := addFlagsSet.Bool("shell", false, "Run via shell")
	shellPath := addFlagsSet.String("shell_path", "", "Shell to run the command through (only with --shell)")
	envStr := addFlagsSet.String("env", "", "Environment variables as KEY=VAL, comma-separated")
	cwd := addFlagsSet.String("cwd", "", "Working directory")
	dependsOnStr := addFlagsSet.String("depends_on", "", "Dependency names, comma-separated")

	if err := addFlagsSet.Parse(args); err != nil {
		return addFlags{}, "", "", "", err
	}

	if *configPath == "" {
		*configPath = defaultConfigPath
	}

	return addFlags{
		configPath: *configPath,
		name:       *name,
		cmd:        *cmdStr,
		args:       *argsStr,
		delay:      *delayStr,
		timeout:    *timeoutStr,
		detach:     *detach,
		shell:      *shell,
		shellPath:  *shellPath,
		env:        *envStr,
		cwd:        *cwd,
		dependsOn:  *dependsOnStr,
	}, *configPath, *name, *cmdStr, nil
}

func buildCommand(name, cmdStr, argsStr, delayStr, timeoutStr string, detach, shell bool, shellPath, envStr, cwd, dependsOnStr string) (*config.Command, error) {
	var delay time.Duration
	if delayStr != "" {
		duration, err := config.ParseDurationSeconds(delayStr)
		if err != nil {
			return nil, fmt.Errorf("invalid delay %q: %w", delayStr, err)
		}
		delay = duration
	}

	var timeout time.Duration
	if timeoutStr != "" {
		duration, err := config.ParseDurationSeconds(timeoutStr)
		if err != nil {
			return nil, fmt.Errorf("invalid timeout %q: %w", timeoutStr, err)
		}
		timeout = duration
	}

	args, err := shellwords.Parse(argsStr)
	if err != nil {
		return nil, fmt.Errorf("invalid --args %q: %w", argsStr, err)
	}

	env, err := parseEnv(envStr)
	if err != nil {
		return nil, err
	}

	return &config.Command{
		Name:      name,
		Cmd:       cmdStr,
		Args:      args,
		Env:       env,
		CWD:       cwd,
		Delay:     config.DelaySeconds{Duration: delay},
		Timeout:   config.TimeoutSeconds{Duration: timeout},
		DependsOn: parseStringList(dependsOnStr),
		Detach:    &detach,
		Shell:     shell,
		ShellPath: shellPath,
	}, nil
}

func parseStringList(input string) []string {
	if input == "" {
		return nil
	}
	if strings.Contains(input, ",") {
		parts := strings.Split(input, ",")
		result := make([]string, 0, len(parts))
		for _, p := range parts {
			if trimmed := strings.TrimSpace(p); trimmed != "" {
				result = append(result, trimmed)
			}
		}

		return result
	}

	return []string{input}
}

func parseEnv(s string) (map[string]string, error) {
	env := make(map[string]string)
	if s == "" {
		return env, nil
	}
	for _, pair := range strings.Split(s, ",") {
		kv := strings.SplitN(pair, "=", 2)
		if len(kv) != 2 || kv[0] == "" {
			return nil, errInvalidEnvVar
		}
		env[kv[0]] = kv[1]
	}

	return env, nil
}

func removeCmd(_ context.Context, args []string, globalConfigPath string) error {
	removeFlags := flag.NewFlagSet("remove", flag.ContinueOnError)
	configPath := removeFlags.String("config", globalConfigPath, "Path to YAML configuration file")
	name := removeFlags.String("name", "", "Command name to remove")
	cascade := removeFlags.Bool("cascade", false, "Also remove commands that depend on the removed command")
	if err := removeFlags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}

		return err
	}
	if *configPath == "" {
		*configPath = defaultConfigPath
	}

	if *name == "" {
		return errNameFlagRequired
	}

	cfg, err := config.LoadRaw(*configPath)
	if err != nil {
		return err
	}

	if err := cfg.RemoveCommand(*name, *cascade); err != nil {
		return err
	}

	if err := cfg.Save(*configPath); err != nil {
		return err
	}

	_, _ = fmt.Fprint(os.Stdout, "command ", strconv.Quote(*name), " removed from ", *configPath, "\n")

	return nil
}

func stopCmd(ctx context.Context, args []string, globalConfigPath string) error {
	stopFlags := flag.NewFlagSet("stop", flag.ContinueOnError)
	configPath := stopFlags.String("config", globalConfigPath, "Path to YAML configuration file")
	name := stopFlags.String("name", "", "Command name to stop")
	forceUnverified := stopFlags.Bool("force-unverified", false,
		"Stop the process even when its identity cannot be verified")
	if err := stopFlags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}

		return err
	}
	if *configPath == "" {
		*configPath = defaultConfigPath
	}

	if *name == "" {
		return errNameFlagRequired
	}

	log := logger.New()

	absPath, err := filepath.Abs(*configPath)
	if err != nil {
		return err
	}

	store := launcher.NewPIDStore(absPath+".pids.json", log)
	if loadErr := store.Load(); loadErr != nil {
		return fmt.Errorf("failed to load pid store: %w", loadErr)
	}

	stopOptions := launcher.StopOptions{AllowUnverified: *forceUnverified}
	result, err := store.Stop(ctx, *name, stopOptions)
	if err != nil {
		// A command that is not tracked is a routine situation, not an
		// operator error: it is reported as a warning and the invocation
		// ends successfully.
		if errors.Is(err, launcher.ErrCommandNotTracked) {
			log.Warn("command is not tracked", "name", *name)

			return nil
		}

		return err
	}

	// Only a process that was actually signaled and stopped is reported on
	// standard output: a process left untouched already warned and stays
	// tracked, while an already-gone process was logged as already stopped.
	if result != launcher.StopResultStopped {
		return nil
	}

	_, _ = fmt.Fprintf(os.Stdout, "command %q stopped\n", *name)

	return nil
}

func stopAllCmd(ctx context.Context, args []string, globalConfigPath string) error {
	configPath, err := parseStopAllFlags(args, globalConfigPath)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}

		return err
	}

	log := logger.New()
	absPath, err := filepath.Abs(configPath)
	if err != nil {
		return err
	}
	pidFile := absPath + ".pids.json"

	report, err := stopAllProcesses(ctx, log, configPath, pidFile)
	if err != nil {
		return err
	}

	return stopAllOutput(log, report)
}

func parseStopAllFlags(args []string, globalConfigPath string) (string, error) {
	stopAllFlags := flag.NewFlagSet("stop-all", flag.ContinueOnError)
	configPath := stopAllFlags.String("config", globalConfigPath, "Path to YAML configuration file")
	if err := stopAllFlags.Parse(args); err != nil {
		return "", err
	}

	if *configPath == "" {
		*configPath = defaultConfigPath
	}

	return *configPath, nil
}

func stopAllProcesses(ctx context.Context, log *slog.Logger, configPath, pidFile string) (launcher.StopAllReport, error) {
	cfg, cfgErr := config.Load(configPath)
	if cfgErr != nil {
		log.Warn("failed to load config, stopping the tracked processes without dependency order", "error", cfgErr)

		return stopWithoutConfig(ctx, log, pidFile)
	}

	return stopWithConfig(ctx, log, cfg, pidFile)
}

func stopWithoutConfig(ctx context.Context, log *slog.Logger, pidFile string) (launcher.StopAllReport, error) {
	store := launcher.NewPIDStore(pidFile, log)
	if err := store.Load(); err != nil {
		return launcher.StopAllReport{}, fmt.Errorf("failed to load pid store: %w", err)
	}
	report, err := store.StopAll(ctx, launcher.StopOptions{})
	if err != nil {
		return launcher.StopAllReport{}, err
	}

	return report, nil
}

func stopWithConfig(ctx context.Context, log *slog.Logger, cfg *config.Config, pidFile string) (launcher.StopAllReport, error) {
	runner := launcher.New(log, cfg, launcher.WithPIDStore(pidFile))
	report, err := runner.StopAll(ctx, launcher.StopOptions{})
	if err != nil {
		return launcher.StopAllReport{}, err
	}

	return report, nil
}

func stopAllOutput(log *slog.Logger, report launcher.StopAllReport) error {
	tracked := report.Total()
	// Nothing was tracked, so there is nothing to stop: the result line is
	// not printed, because it would claim a success that did not happen.
	if tracked == 0 {
		log.Info("no tracked processes, nothing to stop")

		return nil
	}

	// Processes left untouched (identity unverified) are reported together
	// with any stopped/gone counts so the full picture is visible.
	if report.LeftUntouched > 0 {
		return stopAllOutputWithUntouched(report, tracked)
	}

	// Report accurately: distinguish between processes that were just
	// stopped and processes that were already gone.
	switch {
	case report.Stopped > 0 && report.Gone > 0:
		_, _ = fmt.Fprintf(os.Stdout, "%d commands stopped, %d were already stopped\n", report.Stopped, report.Gone)
	case report.Stopped > 0:
		_, _ = fmt.Fprint(os.Stdout, "all commands stopped\n")
	case report.Gone > 0:
		_, _ = fmt.Fprint(os.Stdout, "nothing to stop, all tracked processes already exited\n")
	}

	return nil
}

// stopAllOutputWithUntouched reports all three counts (Stopped, Gone,
// LeftUntouched) together when some processes were left untouched because
// their identity could not be verified (T060, BUG-08).
func stopAllOutputWithUntouched(report launcher.StopAllReport, tracked int) error {
	var parts []string
	if report.Stopped > 0 {
		parts = append(parts, fmt.Sprintf("%d commands stopped", report.Stopped))
	}
	if report.Gone > 0 {
		parts = append(parts, fmt.Sprintf("%d were already stopped", report.Gone))
	}
	parts = append(parts, fmt.Sprintf("%d of %d commands were not stopped", report.LeftUntouched, tracked))

	_, _ = fmt.Fprint(os.Stdout, strings.Join(parts, ", "), "\n")

	return nil
}

// commandRow is a preformatted row for the `list` command table.
type commandRow struct {
	name      string
	cmd       string
	args      string
	delay     string
	timeout   string
	dependsOn string
	detach    string
	shell     string
	health    string
}

func listCmd(_ context.Context, args []string, globalConfigPath string) error {
	listFlags := flag.NewFlagSet("list", flag.ContinueOnError)
	configPath := listFlags.String("config", globalConfigPath, "Path to YAML configuration file")
	if err := listFlags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}

		return err
	}
	if *configPath == "" {
		*configPath = defaultConfigPath
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	if len(cfg.Commands) == 0 {
		_, _ = fmt.Fprint(os.Stdout, "no commands\n")

		return nil
	}

	rows := make([]commandRow, 0, len(cfg.Commands))
	for _, cmd := range cfg.Commands {
		detach := "true"
		if cmd.Detach != nil && !*cmd.Detach {
			detach = "false"
		}
		health := "-"
		if cmd.HealthCheck != nil {
			health = strings.Join([]string(cmd.HealthCheck.Command), " ")
		}
		rows = append(rows, commandRow{
			name:      cmd.Name,
			cmd:       cmd.Cmd,
			args:      strings.Join([]string(cmd.Args), " "),
			delay:     formatSeconds(cmd.Delay.Duration),
			timeout:   formatSeconds(cmd.Timeout.Duration),
			dependsOn: strings.Join(cmd.DependsOn, ","),
			detach:    detach,
			shell:     formatBool(cmd.Shell),
			health:    health,
		})
	}

	printCommandTable(os.Stdout, rows)

	return nil
}

func statusCmd(_ context.Context, args []string, globalConfigPath string) error {
	statusFlags := flag.NewFlagSet("status", flag.ContinueOnError)
	configPath := statusFlags.String("config", globalConfigPath, "Path to YAML configuration file")
	if err := statusFlags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}

		return err
	}
	if *configPath == "" {
		*configPath = defaultConfigPath
	}

	log := logger.New()

	absPath, err := filepath.Abs(*configPath)
	if err != nil {
		return err
	}

	store := launcher.NewPIDStore(absPath+".pids.json", log)
	if err := store.Load(); err != nil {
		return fmt.Errorf("failed to load pid store: %w", err)
	}

	all := store.All()
	if len(all) == 0 {
		_, _ = fmt.Fprint(os.Stdout, "no running processes\n")

		return nil
	}

	statuses := make([]procStatus, 0, len(all))
	for name, pid := range all {
		statuses = append(statuses, procStatus{name: name, pid: pid, running: store.IsRunning(name)})
	}
	sort.Slice(statuses, func(i, j int) bool {
		return statuses[i].name < statuses[j].name
	})

	pruneStopped(store, statuses)
	printStatusTable(os.Stdout, statuses)

	return nil
}

// procStatus is the liveness state of a tracked process.
type procStatus struct {
	name    string
	pid     int
	running bool
}

// pruneStopped deletes entries for processes that are no longer running, so
// stale PIDs do not pile up in the store.
func pruneStopped(store *launcher.PIDStore, statuses []procStatus) {
	for _, s := range statuses {
		if !s.running {
			store.Delete(s.name)
		}
	}
}

// printStatusTable renders the status table for tracked processes.
func printStatusTable(out io.Writer, statuses []procStatus) {
	rows := make([][]string, 0, len(statuses)+1)
	rows = append(rows, []string{"NAME", "PID", "STATUS"})
	for _, s := range statuses {
		status := "running"
		if !s.running {
			status = "stopped"
		}
		rows = append(rows, []string{s.name, strconv.Itoa(s.pid), status})
	}

	printTable(out, rows)
}

func validateCmd(_ context.Context, args []string, globalConfigPath string) error {
	validateFlags := flag.NewFlagSet("validate", flag.ContinueOnError)
	configPath := validateFlags.String("config", globalConfigPath, "Path to YAML configuration file")
	if err := validateFlags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}

		return err
	}
	if *configPath == "" {
		*configPath = defaultConfigPath
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}

	for _, warning := range cfg.Warnings {
		_, _ = fmt.Fprintf(os.Stdout, "warning: %s\n", warning)
	}

	_, _ = fmt.Fprintln(os.Stdout, "configuration is valid")

	return nil
}

func versionCmd() error {
	printVersion()

	return nil
}

func printVersion() {
	_, _ = fmt.Fprint(os.Stdout, "launch-maestro-cli ", version, " (commit: ", commit, ", built: ", date, ")\n")
}

// formatSeconds formats a duration as seconds, or "-" when it is zero.
func formatSeconds(d time.Duration) string {
	if d == 0 {
		return "-"
	}

	return strconv.FormatFloat(d.Seconds(), 'f', -1, 64)
}

func formatBool(b bool) string {
	if b {
		return "true"
	}

	return "false"
}

// columnWidths returns the widest cell width for each column.
func columnWidths(rows [][]string) []int {
	widths := make([]int, len(rows[0]))
	for _, row := range rows {
		for i, cell := range row {
			if utf8.RuneCountInString(cell) > widths[i] {
				widths[i] = utf8.RuneCountInString(cell)
			}
		}
	}

	return widths
}

// printTableSeparator prints a row of dashes matching the column widths.
func printTableSeparator(out io.Writer, widths []int) {
	for j, width := range widths {
		if j > 0 {
			_, _ = fmt.Fprint(out, "  ")
		}
		_, _ = fmt.Fprint(out, strings.Repeat("-", width))
	}
	_, _ = fmt.Fprint(out, "\n")
}

// printTable prints a text table with the given rows, where the first row is
// the header. Columns are padded with two spaces.
func printTable(out io.Writer, rows [][]string) {
	if len(rows) == 0 {
		return
	}

	widths := columnWidths(rows)
	for idx, row := range rows {
		for j, cell := range row {
			if j > 0 {
				_, _ = fmt.Fprint(out, "  ")
			}
			_, _ = fmt.Fprint(out, cell)
			if pad := widths[j] - utf8.RuneCountInString(cell); pad > 0 {
				_, _ = fmt.Fprint(out, strings.Repeat(" ", pad))
			}
		}
		_, _ = fmt.Fprint(out, "\n")
		if idx == 0 {
			printTableSeparator(out, widths)
		}
	}
}

func printCommandTable(out io.Writer, rows []commandRow) {
	header := []string{"NAME", "CMD", "ARGS", "DELAY", "TIMEOUT", "DEPENDS_ON", "DETACH", "SHELL", "HEALTH_CHECK"}
	table := make([][]string, 0, len(rows)+1)
	table = append(table, header)
	for _, row := range rows {
		table = append(table, []string{
			row.name,
			row.cmd,
			row.args,
			row.delay,
			row.timeout,
			row.dependsOn,
			row.detach,
			row.shell,
			row.health,
		})
	}

	printTable(out, table)
}
