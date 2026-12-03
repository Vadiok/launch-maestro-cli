package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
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
)

func main() {
	configPath := flag.String("config", "", "Path to YAML configuration file")
	showVersion := flag.Bool("version", false, "Show version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("launch-maestro-cli %s (commit: %s, built: %s)\n", version, commit, date)
		os.Exit(0)
	}

	args := flag.Args()
	if len(args) == 0 {
		if err := run(*configPath); err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			os.Exit(1)
		}
		return
	}

	switch args[0] {
	case "init":
		if err := initCmd(args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			os.Exit(1)
		}
	case "add":
		if err := addCmd(args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			os.Exit(1)
		}
	case "remove":
		if err := removeCmd(args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			os.Exit(1)
		}
	default:
		fmt.Fprintf(os.Stderr, "Error: unknown command %q\n", args[0])
		fmt.Fprintln(os.Stderr, "Available commands: init, add, remove")
		os.Exit(1)
	}
}

func run(configPath string) error {
	if configPath == "" {
		return errors.New("-config flag with path to YAML file is required")
	}

	log := logger.New()

	cfg, err := config.Load(configPath)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	l := launcher.New(log, cfg)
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
		return fmt.Errorf("config file %s already exists, use --force to overwrite", *configPath)
	}

	cfg := &config.Config{Commands: []config.Command{}}
	if err := cfg.Save(*configPath); err != nil {
		return err
	}

	fmt.Printf("created config file %s\n", *configPath)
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
		return errors.New("-config flag is required")
	}
	if *name == "" {
		return errors.New("-name flag is required")
	}
	if *cmdStr == "" {
		return errors.New("-cmd flag is required")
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

	fmt.Printf("command %q added to %s\n", *name, *configPath)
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

func parseStringList(s string) []string {
	if s == "" {
		return nil
	}
	if strings.Contains(s, ",") {
		parts := strings.Split(s, ",")
		result := make([]string, 0, len(parts))
		for _, p := range parts {
			if trimmed := strings.TrimSpace(p); trimmed != "" {
				result = append(result, trimmed)
			}
		}
		return result
	}
	return []string{s}
}

func parseEnv(s string) (map[string]string, error) {
	env := make(map[string]string)
	if s == "" {
		return env, nil
	}
	for _, pair := range strings.Split(s, ",") {
		kv := strings.SplitN(pair, "=", 2)
		if len(kv) != 2 || kv[0] == "" {
			return nil, fmt.Errorf("invalid environment variable %q, expected KEY=VAL", pair)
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
		return errors.New("-config flag is required")
	}
	if *name == "" {
		return errors.New("-name flag is required")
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

	fmt.Printf("command %q removed from %s\n", *name, *configPath)
	return nil
}
