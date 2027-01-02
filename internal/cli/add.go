package cli

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/mattn/go-shellwords"

	"github.com/vadiok/launch-maestro-cli/internal/config"
)

// AddCmd adds a command described by its flags to the configuration file.
func AddCmd(_ context.Context, args []string, globalConfigPath string) error {
	helpRequested, spec, configPath, err := parseAddFlags(args, globalConfigPath)
	if helpRequested || err != nil {
		return err
	}

	if spec.Name == "" {
		return NewUsageError(ErrNameFlagRequired)
	}
	if spec.Cmd == "" {
		return NewUsageError(ErrCmdFlagRequired)
	}

	cmd, err := BuildCommand(spec)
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

	_, _ = fmt.Fprint(os.Stdout, "command ", strconv.Quote(spec.Name), " added to ", configPath, "\n")

	return nil
}

// CommandSpec groups the raw flag values the add subcommand builds a
// configuration command from (FR-001, data-model.md §commandSpec). The
// named fields make a positional misordering at the construction site
// impossible: adding a field touches only this struct, the flag
// registration in parseAddFlags and BuildCommand (SC-004).
type CommandSpec struct {
	Name      string
	Cmd       string
	Args      string
	Delay     string
	Timeout   string
	Detach    bool
	Shell     bool
	ShellPath string
	Env       string
	CWD       string
	DependsOn string
}

// durations parses the Delay and Timeout fields through the shared
// seconds parser. A parse failure keeps today's exact message; the value
// came from the command line, so the failure resolves to the operational
// exit code 1, exactly as the current implementation does (research.md
// R3: current behavior is pinned, not invented).
func (spec CommandSpec) durations() (time.Duration, time.Duration, error) {
	var delay time.Duration
	if spec.Delay != "" {
		duration, err := parseDurationSeconds(spec.Delay)
		if err != nil {
			return 0, 0, fmt.Errorf("invalid delay %q: %w", spec.Delay, err)
		}
		delay = duration
	}

	var timeout time.Duration
	if spec.Timeout != "" {
		duration, err := parseDurationSeconds(spec.Timeout)
		if err != nil {
			return 0, 0, fmt.Errorf("invalid timeout %q: %w", spec.Timeout, err)
		}
		timeout = duration
	}

	return delay, timeout, nil
}

// environment parses the Env field through the shared KEY=VAL parser. A
// malformed item yields the usage error wrapping ErrInvalidEnvVar, so the
// CLI exits with status 2, exactly as today.
func (spec CommandSpec) environment() (map[string]string, error) {
	return ParseEnv(spec.Env)
}

// BuildCommand builds the configuration command from the given spec
// (FR-001): a single descriptive parameter instead of eleven positional
// ones.
func BuildCommand(spec CommandSpec) (*config.Command, error) {
	delay, timeout, err := spec.durations()
	if err != nil {
		return nil, err
	}

	args, err := shellwords.Parse(spec.Args)
	if err != nil {
		return nil, fmt.Errorf("invalid --args %q: %w", spec.Args, err)
	}

	env, err := spec.environment()
	if err != nil {
		return nil, err
	}

	return &config.Command{
		Name:      spec.Name,
		Cmd:       spec.Cmd,
		Args:      args,
		Env:       env,
		CWD:       spec.CWD,
		Delay:     config.DelaySeconds{Duration: delay},
		Timeout:   config.TimeoutSeconds{Duration: timeout},
		DependsOn: ParseStringList(spec.DependsOn),
		Detach:    &spec.Detach,
		Shell:     spec.Shell,
		ShellPath: spec.ShellPath,
	}, nil
}

// parseAddFlags registers the add flags next to the subcommand and parses
// them into a CommandSpec. The flag names, defaults and help strings are
// part of the frozen command schema and must not change.
func parseAddFlags(args []string, globalConfigPath string) (bool, CommandSpec, string, error) {
	addFlags := flag.NewFlagSet("add", flag.ContinueOnError)
	configPath := configFlag(addFlags, globalConfigPath, "Path to YAML configuration file")
	name := addFlags.String("name", "", "Command name")
	cmdStr := addFlags.String("cmd", "", "Command executable")
	argsStr := addFlags.String("args", "", "Command arguments (shell-like parsing; use quotes for spaces)")
	delayStr := addFlags.String("delay", "", "Launch delay in seconds")
	timeoutStr := addFlags.String("timeout", "", "Execution timeout in seconds")
	detach := addFlags.Bool("detach", true, "Run in background")
	shell := addFlags.Bool("shell", false, "Run via shell")
	shellPath := addFlags.String("shell_path", "", "Shell to run the command through (only with --shell)")
	envStr := addFlags.String("env", "", "Environment variables as KEY=VAL, comma-separated")
	cwd := addFlags.String("cwd", "", "Working directory")
	dependsOnStr := addFlags.String("depends_on", "", "Dependency names, comma-separated")

	helpRequested, err := parseSubcommandFlags(addFlags, args)
	if helpRequested || err != nil {
		return helpRequested, CommandSpec{}, "", err
	}

	if *configPath == "" {
		*configPath = defaultConfigPath
	}

	spec := CommandSpec{
		Name:      *name,
		Cmd:       *cmdStr,
		Args:      *argsStr,
		Delay:     *delayStr,
		Timeout:   *timeoutStr,
		Detach:    *detach,
		Shell:     *shell,
		ShellPath: *shellPath,
		Env:       *envStr,
		CWD:       *cwd,
		DependsOn: *dependsOnStr,
	}

	return false, spec, *configPath, nil
}
