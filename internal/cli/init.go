package cli

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/vadiok/launch-maestro-cli/internal/config"
)

// InitCmd creates an empty configuration file.
func InitCmd(_ context.Context, args []string, globalConfigPath string) error {
	initFlags := flag.NewFlagSet("init", flag.ContinueOnError)
	configPath := configFlag(initFlags, globalConfigPath, "Path to YAML configuration file to create")
	force := initFlags.Bool("force", false, "Overwrite existing config file")
	helpRequested, err := parseSubcommandFlags(initFlags, args)
	if helpRequested || err != nil {
		return err
	}
	if *configPath == "" {
		*configPath = defaultConfigPath
	}

	if _, err := os.Stat(*configPath); err == nil && !*force {
		return ErrConfigFileExists
	}

	cfg := &config.Config{Commands: []config.Command{}}
	if err := cfg.Save(*configPath); err != nil {
		return err
	}

	_, _ = fmt.Fprint(os.Stdout, "created config file ", *configPath, "\n")

	return nil
}
