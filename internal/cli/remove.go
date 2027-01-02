package cli

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strconv"

	"github.com/vadiok/launch-maestro-cli/internal/config"
)

// RemoveCmd removes a command from the configuration file.
func RemoveCmd(_ context.Context, args []string, globalConfigPath string) error {
	removeFlags := flag.NewFlagSet("remove", flag.ContinueOnError)
	configPath := configFlag(removeFlags, globalConfigPath, "Path to YAML configuration file")
	name := removeFlags.String("name", "", "Command name to remove")
	cascade := removeFlags.Bool("cascade", false, "Also remove commands that depend on the removed command")
	helpRequested, err := parseSubcommandFlags(removeFlags, args)
	if helpRequested || err != nil {
		return err
	}
	if *configPath == "" {
		*configPath = defaultConfigPath
	}

	if *name == "" {
		return NewUsageError(ErrNameFlagRequired)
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
