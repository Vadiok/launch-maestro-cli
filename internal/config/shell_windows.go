//go:build windows

package config

import (
	"strings"
)

// shellCommand returns the command line that runs the command through the
// given shell. When shellPath is empty, the documented default of the
// platform is used (cmd.exe on Windows). The shellCommand wraps the command
// and arguments in one pair of double quotes and starts cmd.exe with /S /C,
// so that a raw command that is a quoted path stays intact.
// The arguments are quoted with the rules of the C runtime argument parser,
// and every cmd.exe metacharacter outside a quoted region is escaped with a
// caret, so that each argument reaches the command byte for byte.
func shellCommand(cmd string, args []string, shellPath string) []string {
	if shellPath == "" {
		shellPath = "cmd.exe"
	}

	return []string{shellPath, "/S", "/C", joinShellArgs(cmd, args, quoteShellArg)}
}

// quoteShellArg quotes an argument for cmd.exe.
func quoteShellArg(arg string) string {
	return `"` + strings.ReplaceAll(arg, `"`, `\"`) + `"`
}
