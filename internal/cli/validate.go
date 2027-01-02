package cli

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/vadiok/launch-maestro-cli/internal/config"
)

// ValidateCmd checks that the configuration file is valid.
func ValidateCmd(_ context.Context, args []string, globalConfigPath string) error {
	validateFlags := flag.NewFlagSet("validate", flag.ContinueOnError)
	configPath := configFlag(validateFlags, globalConfigPath, "Path to YAML configuration file")
	helpRequested, err := parseSubcommandFlags(validateFlags, args)
	if helpRequested || err != nil {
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
