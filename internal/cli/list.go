package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/vadiok/launch-maestro-cli/internal/config"
)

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

// ListCmd prints the commands of the configuration file as a table.
func ListCmd(_ context.Context, args []string, globalConfigPath string) error {
	listFlags := flag.NewFlagSet("list", flag.ContinueOnError)
	configPath := configFlag(listFlags, globalConfigPath, "Path to YAML configuration file")
	helpRequested, err := parseSubcommandFlags(listFlags, args)
	if helpRequested || err != nil {
		return err
	}
	if *configPath == "" {
		*configPath = defaultConfigPath
	}

	// list shows the configuration as written: it loads with LoadRaw,
	// so ${VAR} placeholders are preserved and resolved values are
	// never printed (BUG-18).
	cfg, err := config.LoadRaw(*configPath)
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
			delay:     FormatSeconds(cmd.Delay.Duration),
			timeout:   FormatSeconds(cmd.Timeout.Duration),
			dependsOn: strings.Join(cmd.DependsOn, ","),
			detach:    detach,
			shell:     FormatBool(cmd.Shell),
			health:    health,
		})
	}

	printCommandTable(os.Stdout, rows)

	return nil
}

func printCommandTable(out io.Writer, rows []commandRow) {
	header := []string{"NAME", "CMD", "ARGS", "DELAY", "TIMEOUT", "DEPENDS_ON", "DETACH", "SHELL", "HEALTH_CHECK"}
	table := make([][]string, 0, len(rows)+1)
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

	renderTable(out, header, table)
}
