package cli

import (
	"errors"
	"flag"
)

// configFlag registers the inherited -config flag on a subcommand flag set:
// the subcommand inherits the global config path as its default. The flag
// name, its default and its help string are part of the frozen command
// schema (contracts/cli-command-schema.md) and must not change.
func configFlag(fs *flag.FlagSet, globalConfigPath, usage string) *string {
	return fs.String("config", globalConfigPath, usage)
}

// parseSubcommandFlags parses the flags of a subcommand flag set. A help
// request (flag.ErrHelp) is reported as helpRequested without an error, so
// the subcommand returns cleanly without touching any file, and any other
// parse failure is wrapped as a usage error (exit code 2) at this single
// wrap site, so the classification stays flag-library independent.
func parseSubcommandFlags(fs *flag.FlagSet, args []string) (bool, error) {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return true, nil
		}

		return false, NewUsageError(err)
	}

	return false, nil
}
