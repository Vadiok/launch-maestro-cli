// Package main is the entry point of the launch-maestro-cli command line tool.
// It parses flags and subcommands (init, add, remove) and runs the commands
// from a YAML configuration file through the launcher.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/vadiok/launch-maestro-cli/internal/config"
	"github.com/vadiok/launch-maestro-cli/internal/launcher"
	"github.com/vadiok/launch-maestro-cli/internal/logger"
)

var (
	version = "dev"
	commit  = "none"
	date    = "unknown"

	errConfigPathRequired = errors.New("-config flag with path to YAML file is required")
	errConfigFlagRequired = errors.New("-config flag is required")
	errNameFlagRequired   = errors.New("-name flag is required")
	errCmdFlagRequired    = errors.New("-cmd flag is required")
	errConfigFileExists   = errors.New("config file already exists, use --force to overwrite")
	errInvalidEnvVar      = errors.New("invalid environment variable, expected KEY=VAL")
	errUnknownCommand     = errors.New("unknown command; available commands: init, add, remove, stop, stop-all")
)

func main() {
	configPath := flag.String("config", "", "Path to YAML configuration file")
	showVersion := flag.Bool("version", false, "Show version and exit")
	flag.Parse()

	if *showVersion {
		_, _ = fmt.Fprint(os.Stdout, "launch-maestro-cli ", version, " (commit: ", commit, ", built: ", date, ")\n")
		os.Exit(0)
	}

	if err := runCommand(flag.Args(), *configPath); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func runCommand(args []string, configPath string) error {
	if len(args) == 0 {
		return run(configPath)
	}

	return runSubcommand(args[0], args[1:])
}

func runSubcommand(command string, args []string) error {
	switch command {
	case "init":
		return initCmd(args)
	case "add":
		return addCmd(args)
	case "remove":
		return removeCmd(args)
	case "stop":
		return stopCmd(args)
	case "stop-all":
		return stopAllCmd(args)
	default:
		return errUnknownCommand
	}
}

func run(configPath string) error {
	if configPath == "" {
		return errConfigPathRequired
	}

	log := logger.New()

	cfg, err := config.Load(configPath)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	absPath, err := filepath.Abs(configPath)
	if err != nil {
		return err
	}
	pidFile := absPath + ".pids.json"

	l := launcher.New(log, cfg, launcher.WithPIDStore(pidFile))
	if err := l.LaunchAll(ctx); err != nil {
		return fmt.Errorf("error running commands: %w", err)
	}

	log.Info("all commands started, shutting down")

	return nil
}

func initCmd(args []string) error {
	initFlags := flag.NewFlagSet("init", flag.ExitOnError)
	configPath := initFlags.String("config", "launch-maestro.yaml", "Path to YAML configuration file to create")
	force := initFlags.Bool("force", false, "Overwrite existing config file")
	if err := initFlags.Parse(args); err != nil {
		return err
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

func addCmd(args []string) error {
	addFlags := flag.NewFlagSet("add", flag.ExitOnError)
	configPath := addFlags.String("config", "", "Path to YAML configuration file")
	name := addFlags.String("name", "", "Command name")
	cmdStr := addFlags.String("cmd", "", "Command executable")
	argsStr := addFlags.String("args", "", "Command arguments (single string or comma-separated list)")
	delayStr := addFlags.String("delay", "", "Launch delay in seconds")
	timeoutStr := addFlags.String("timeout", "", "Execution timeout in seconds")
	detach := addFlags.Bool("detach", true, "Run in background")
	shell := addFlags.Bool("shell", false, "Run via shell")
	envStr := addFlags.String("env", "", "Environment variables as KEY=VAL, comma-separated")
	cwd := addFlags.String("cwd", "", "Working directory")
	dependsOnStr := addFlags.String("depends_on", "", "Dependency names, comma-separated")
	if err := addFlags.Parse(args); err != nil {
		return err
	}

	if *configPath == "" {
		return errConfigFlagRequired
	}
	if *name == "" {
		return errNameFlagRequired
	}
	if *cmdStr == "" {
		return errCmdFlagRequired
	}

	cmd, err := buildCommand(*name, *cmdStr, *argsStr, *delayStr, *timeoutStr, *detach, *shell, *envStr, *cwd, *dependsOnStr)
	if err != nil {
		return err
	}

	cfg, err := config.LoadRaw(*configPath)
	if err != nil {
		return err
	}

	if err := cfg.AddCommand(*cmd); err != nil {
		return err
	}

	if err := cfg.Save(*configPath); err != nil {
		return err
	}

	_, _ = fmt.Fprint(os.Stdout, "command ", strconv.Quote(*name), " added to ", *configPath, "\n")

	return nil
}

func buildCommand(name, cmdStr, argsStr, delayStr, timeoutStr string, detach, shell bool, envStr, cwd, dependsOnStr string) (*config.Command, error) {
	var delay time.Duration
	if delayStr != "" {
		seconds, err := strconv.ParseFloat(delayStr, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid delay %q: %w", delayStr, err)
		}
		delay = time.Duration(int64(seconds*1000)) * time.Millisecond
	}

	var timeout time.Duration
	if timeoutStr != "" {
		seconds, err := strconv.ParseFloat(timeoutStr, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid timeout %q: %w", timeoutStr, err)
		}
		timeout = time.Duration(int64(seconds*1000)) * time.Millisecond
	}

	env, err := parseEnv(envStr)
	if err != nil {
		return nil, err
	}

	return &config.Command{
		Name:      name,
		Cmd:       cmdStr,
		Args:      parseStringList(argsStr),
		Env:       env,
		CWD:       cwd,
		Delay:     config.DelaySeconds{Duration: delay},
		Timeout:   config.TimeoutSeconds{Duration: timeout},
		DependsOn: parseStringList(dependsOnStr),
		Detach:    &detach,
		Shell:     shell,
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

func removeCmd(args []string) error {
	removeFlags := flag.NewFlagSet("remove", flag.ExitOnError)
	configPath := removeFlags.String("config", "", "Path to YAML configuration file")
	name := removeFlags.String("name", "", "Command name to remove")
	if err := removeFlags.Parse(args); err != nil {
		return err
	}

	if *configPath == "" {
		return errConfigFlagRequired
	}
	if *name == "" {
		return errNameFlagRequired
	}

	cfg, err := config.LoadRaw(*configPath)
	if err != nil {
		return err
	}

	if err := cfg.RemoveCommand(*name); err != nil {
		return err
	}

	if err := cfg.Save(*configPath); err != nil {
		return err
	}

	_, _ = fmt.Fprint(os.Stdout, "command ", strconv.Quote(*name), " removed from ", *configPath, "\n")

	return nil
}

func stopCmd(args []string) error {
	stopFlags := flag.NewFlagSet("stop", flag.ExitOnError)
	configPath := stopFlags.String("config", "", "Path to YAML configuration file")
	name := stopFlags.String("name", "", "Command name to stop")
	if err := stopFlags.Parse(args); err != nil {
		return err
	}

	if *configPath == "" {
		return errConfigFlagRequired
	}
	if *name == "" {
		return errNameFlagRequired
	}

	log := logger.New()

	if _, err := config.Load(*configPath); err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	absPath, err := filepath.Abs(*configPath)
	if err != nil {
		return err
	}

	store := launcher.NewPIDStore(absPath+".pids.json", log)
	if err := store.Load(); err != nil {
		return fmt.Errorf("failed to load pid store: %w", err)
	}

	if err := store.Stop(context.Background(), *name); err != nil {
		return err
	}

	_, _ = fmt.Fprintf(os.Stdout, "command %q stopped\n", *name)

	return nil
}

func stopAllCmd(args []string) error {
	stopAllFlags := flag.NewFlagSet("stop-all", flag.ExitOnError)
	configPath := stopAllFlags.String("config", "", "Path to YAML configuration file")
	if err := stopAllFlags.Parse(args); err != nil {
		return err
	}

	if *configPath == "" {
		return errConfigFlagRequired
	}

	log := logger.New()

	if _, err := config.Load(*configPath); err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	absPath, err := filepath.Abs(*configPath)
	if err != nil {
		return err
	}

	store := launcher.NewPIDStore(absPath+".pids.json", log)
	if err := store.Load(); err != nil {
		return fmt.Errorf("failed to load pid store: %w", err)
	}

	if err := store.StopAll(context.Background()); err != nil {
		return err
	}

	_, _ = fmt.Fprint(os.Stdout, "all commands stopped\n")

	return nil
}
