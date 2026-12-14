//go:build windows

package config

import (
	"os"
	"strings"
)

// shellCommand returns the command line that runs the command through the
// Windows command interpreter. The /S switch makes cmd.exe strip the outer
// quotes of the command string, so that the command is executed as written.
// The arguments are quoted, so that each of them stays a single word.
func shellCommand(cmd string, args []string) []string {
	shell := os.Getenv("COMSPEC")
	if shell == "" {
		shell = "cmd.exe"
	}

	return []string{shell, "/S", "/C", joinShellArgs(cmd, args, quoteShellArg)}
}

// quoteShellArg quotes an argument for cmd.exe.
func quoteShellArg(arg string) string {
	return `"` + strings.ReplaceAll(arg, `"`, `\"`) + `"`
}
