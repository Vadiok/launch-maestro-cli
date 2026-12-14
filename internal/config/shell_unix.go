//go:build !windows

package config

import (
	"os"
	"strings"
)

// shellCommand returns the command line that runs the command through the
// shell of the user. The arguments are quoted, so that each of them stays a
// single word.
func shellCommand(cmd string, args []string) []string {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
	}

	return []string{shell, "-c", joinShellArgs(cmd, args, quoteShellArg)}
}

// quoteShellArg quotes an argument for a POSIX shell, so that spaces and
// shell metacharacters inside it are not interpreted by the shell.
func quoteShellArg(arg string) string {
	return "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
}
