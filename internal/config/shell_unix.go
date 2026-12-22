//go:build !windows

package config

import (
	"strings"
)

// shellCommand returns the command line that runs the command through the
// given shell. When shellPath is empty, the documented default of the
// platform is used (/bin/sh on Unix-like systems). The shell of the login
// environment ($SHELL) is never consulted. The arguments are quoted, so that
// each of them stays a single word.
func shellCommand(cmd string, args []string, shellPath string) []string {
	if shellPath == "" {
		shellPath = "/bin/sh"
	}

	return []string{shellPath, "-c", joinShellArgs(cmd, args, quoteShellArg)}
}

// quoteShellArg quotes an argument for a POSIX shell, so that spaces and
// shell metacharacters inside it are not interpreted by the shell.
func quoteShellArg(arg string) string {
	return "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
}
